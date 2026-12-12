#!/usr/bin/env bash
# notif-audit.sh — find macOS notification entries whose app or binary no longer exists.
#
# Sources checked:
#   1. com.apple.ncprefs (read live through cfprefsd with `defaults export`)
#   2. usernoted database: ~/Library/Group Containers/group.com.apple.usernoted/db2/db
#
# Usage:
#   ./notif-audit.sh                 report only (changes nothing)
#   ./notif-audit.sh --prune         report, then ask before each removal
#   ./notif-audit.sh --ncprefs FILE  read/write a plist file instead of the live domain
#   ./notif-audit.sh --db FILE       use another copy of the usernoted database
#
# Terminal needs Full Disk Access to read the usernoted database.
# Pruning makes a timestamped backup on your Desktop first.

set -euo pipefail

if ! command -v python3 >/dev/null 2>&1; then
  echo "python3 is required (xcode-select --install)." >&2
  exit 1
fi

PY_SRC=$(cat <<'PY'
import os, re, sys, glob, shutil, sqlite3, plistlib, subprocess, datetime

args = sys.argv[1:]
PRUNE = "--prune" in args
def opt(name):
    if name in args:
        i = args.index(name)
        if i + 1 < len(args):
            return os.path.expanduser(args[i + 1])
        sys.exit(f"{name} needs a value")
    return None
NC_FILE = opt("--ncprefs")
DB = opt("--db") or os.path.expanduser(
    "~/Library/Group Containers/group.com.apple.usernoted/db2/db")

LSREGISTER = ("/System/Library/Frameworks/CoreServices.framework/Frameworks/"
              "LaunchServices.framework/Support/lsregister")
TRANSIENT = ("/private/var/folders/", "/var/folders/")  # iOS-app wrappers, translocation

C = sys.stdout.isatty()
def c(code, s): return f"\033[{code}m{s}\033[0m" if C else s
OK, WARN, BAD, DIM = (lambda s: c("32", s)), (lambda s: c("33", s)), (lambda s: c("31", s)), (lambda s: c("2", s))

# ---------- where apps live, by bundle id ----------
def lsregister_index():
    idx = {}
    if not os.path.exists(LSREGISTER):
        return idx
    try:
        out = subprocess.run([LSREGISTER, "-dump"], capture_output=True, text=True,
                             errors="replace", timeout=180).stdout
    except Exception as e:
        print(WARN(f"lsregister dump failed: {e}"))
        return idx
    path = ident = None
    for line in out.splitlines():
        if line.startswith("-----"):
            if path and ident:
                idx.setdefault(ident.lower(), set()).add(path)
            path = ident = None
        elif line.startswith("path:"):
            m = re.match(r"path:\s+(.*?)(?:\s+\(0x[0-9a-fA-F]+\))?\s*$", line)
            path = m.group(1) if m else None
        elif line.startswith("identifier:"):
            ident = line.split(":", 1)[1].strip()
    if path and ident:
        idx.setdefault(ident.lower(), set()).add(path)
    return idx

LS = lsregister_index()
_mdfind_cache = {}
def find_bundle(bid):
    """Return existing paths for a bundle id (case-insensitive)."""
    key = bid.lower()
    hits = {p for p in LS.get(key, ()) if os.path.exists(p)}
    if hits:
        return hits
    if key not in _mdfind_cache:
        try:
            out = subprocess.run(["mdfind", f"kMDItemCFBundleIdentifier == '{bid}'c"],
                                 capture_output=True, text=True, timeout=30).stdout
            _mdfind_cache[key] = {p for p in out.splitlines() if p and os.path.exists(p)}
        except Exception:
            _mdfind_cache[key] = set()
    return _mdfind_cache[key]

def is_system_id(bid):
    return bid.startswith(("_SYSTEM_CENTER_:", "_WEB_CENTER_:", "_")) or bid.lower().startswith("com.apple.")

# ---------- 1. ncprefs ----------
def load_ncprefs():
    if NC_FILE:
        with open(NC_FILE, "rb") as f:
            return plistlib.load(f)
    out = subprocess.run(["defaults", "export", "com.apple.ncprefs", "-"],
                         capture_output=True, check=True).stdout
    return plistlib.loads(out)

def save_ncprefs(d, backup_dir):
    tmp = os.path.join(backup_dir, "ncprefs.new.plist")
    with open(tmp, "wb") as f:
        plistlib.dump(d, f, fmt=plistlib.FMT_BINARY)
    if NC_FILE:
        shutil.copy2(tmp, NC_FILE)
    else:
        # going through cfprefsd avoids its cache overwriting a direct file edit
        subprocess.run(["defaults", "import", "com.apple.ncprefs", tmp], check=True)

print(c("1", "== Notification preferences (com.apple.ncprefs) =="))
try:
    nc = load_ncprefs()
except Exception as e:
    nc = None
    print(BAD(f"Could not read ncprefs: {e}"))

nc_actions = []   # (description, kind, entry_index, src_index or None)
nc_ok_ids = set()
if nc:
    apps = nc.get("apps", [])
    skipped = 0
    for i, a in enumerate(apps):
        bid = a.get("bundle-id", "")
        path = a.get("path", "")
        # Apple/system entries with no path have nothing on disk to check
        if bid.startswith("_") or (bid.lower().startswith("com.apple.") and not path):
            skipped += 1
            continue
        label = bid or "<empty bundle id>"
        if not bid:
            print(BAD(f"  BROKEN   {label:45} {path}"))
            nc_actions.append((f"remove entry with empty bundle id ({path or 'no path'})", "entry", i, None))
            continue
        if path:
            if os.path.exists(path):
                status = OK("  OK     ")
                nc_ok_ids.add(bid.lower())
            else:
                elsewhere = find_bundle(bid)
                if elsewhere:
                    print(WARN(f"  MOVED    {label:45} {path}  ->  {sorted(elsewhere)[0]}"))
                    nc_ok_ids.add(bid.lower())
                    continue
                print(BAD(f"  MISSING  {label:45} {path}"))
                nc_actions.append((f"remove entry {label} ({path})", "entry", i, None))
                continue
        else:
            if find_bundle(bid):
                status = OK("  OK     ")
                nc_ok_ids.add(bid.lower())
            else:
                print(WARN(f"  NOTFOUND {label:45} (no path recorded; not pruned)"))
                continue
        stale_src = []
        for j, s in enumerate(a.get("src", []) or []):
            sp = s.get("path")
            if not sp or sp.startswith(TRANSIENT) or sp == path:
                continue
            if not os.path.exists(sp):
                stale_src.append((j, sp))
        if stale_src:
            print(WARN(f"  STALESRC {label:45} {path}"))
            for j, sp in stale_src:
                print(WARN(f"           └─ source gone: {sp}"))
                nc_actions.append((f"remove source {sp} from {label} (entry itself is kept)", "src", i, j))
        else:
            print(f"{status} {DIM(label)}")
    print(DIM(f"  ({skipped} Apple system/web entries skipped)"))

# ---------- 2. usernoted database ----------
print()
print(c("1", "== Notification database (usernoted) =="))
db_actions = []   # (identifier, app_id)
db_ok = True
if not os.path.exists(DB):
    db_ok = False
    print(WARN(f"  Not found: {DB}"))
else:
    try:
        con = sqlite3.connect(f"file:{DB}?mode=ro", uri=True)
        cols = [r[1] for r in con.execute("pragma table_info('app')")]
        if not cols or "identifier" not in cols:
            raise RuntimeError(f"unexpected schema for table app: {cols}")
        idcol = "app_id" if "app_id" in cols else cols[0]
        rows = con.execute(f"select {idcol}, identifier from app").fetchall()
        con.close()
    except Exception as e:
        db_ok = False
        print(BAD(f"  Could not read database: {e}"))
        print(DIM("  (Grant Terminal Full Disk Access in System Settings > Privacy & Security.)"))
        rows = []
    found = set(nc_ok_ids)
    pending = []
    skipped = 0
    for app_id, ident in rows:
        ident = ident or ""
        if not ident or is_system_id(ident):
            skipped += 1
            continue
        if ident.lower() in found or find_bundle(ident):
            found.add(ident.lower())
            print(OK("  OK     ") + " " + DIM(ident))
        else:
            pending.append((app_id, ident))
    for app_id, ident in pending:
        parent = next((f for f in found if ident.lower().startswith(f + ".")), None)
        if parent:
            print(OK("  HELPER ") + " " + DIM(f"{ident}  (part of {parent})"))
        else:
            print(BAD(f"  NOTFOUND {ident}  (app_id {app_id})"))
            db_actions.append((ident, app_id))
    print(DIM(f"  ({skipped} Apple system/web entries skipped)"))

# ---------- summary / prune ----------
print()
total = len(nc_actions) + len(db_actions)
if total == 0:
    print(OK("Nothing stale found."))
    sys.exit(0)
print(c("1", f"{total} candidate(s) for removal."))
if not PRUNE:
    print("Run again with --prune to review and remove them one by one.")
    print(DIM("NOTFOUND means neither Launch Services nor Spotlight knows the app; apps in folders"))
    print(DIM("Spotlight skips (hidden dirs, external drives) can show up here. Check before removing."))
    sys.exit(0)

def ask(q):
    while True:
        try:
            r = input(f"{q} [y/N/q] ").strip().lower()
        except EOFError:
            return "q"
        if r in ("", "n", "y", "q"):
            return r or "n"

stamp = datetime.datetime.now().strftime("%Y%m%d-%H%M%S")
backup = os.path.expanduser(f"~/Desktop/notif-audit-backup-{stamp}")
os.makedirs(backup, exist_ok=True)
if nc is not None:
    with open(os.path.join(backup, "com.apple.ncprefs.plist"), "wb") as f:
        plistlib.dump(nc, f, fmt=plistlib.FMT_BINARY)
if db_ok and os.path.exists(DB):
    for p in glob.glob(DB + "*"):
        shutil.copy2(p, backup)
print(f"Backup saved to {backup}\n")

quit_ = False
drop_entries, drop_src = set(), {}
for desc, kind, i, j in nc_actions:
    r = ask(f"ncprefs: {desc}?")
    if r == "q": quit_ = True; break
    if r == "y":
        if kind == "entry": drop_entries.add(i)
        else: drop_src.setdefault(i, set()).add(j)

drop_db = []
if not quit_:
    for ident, app_id in db_actions:
        r = ask(f"database: remove {ident} (app_id {app_id}) and its stored notifications?")
        if r == "q": break
        if r == "y": drop_db.append(app_id)

changed = False
if nc is not None and (drop_entries or drop_src):
    new_apps = []
    for i, a in enumerate(nc["apps"]):
        if i in drop_entries:
            continue
        if i in drop_src:
            src = [s for j, s in enumerate(a.get("src", [])) if j not in drop_src[i]]
            if src: a["src"] = src
            else: a.pop("src", None)
        new_apps.append(a)
    nc["apps"] = new_apps
    save_ncprefs(nc, backup)
    print(OK(f"ncprefs: removed {len(drop_entries)} entr(y/ies), cleaned sources in {len(drop_src)}."))
    changed = True

if drop_db:
    con = sqlite3.connect(DB)
    q = ",".join("?" * len(drop_db))
    for (t,) in con.execute("select name from sqlite_master where type='table'").fetchall():
        tcols = [r[1] for r in con.execute(f"pragma table_info('{t}')")]
        if t != "app" and "app_id" in tcols:
            n = con.execute(f"delete from '{t}' where app_id in ({q})", drop_db).rowcount
            if n: print(DIM(f"  {t}: {n} row(s)"))
    idcol = "app_id" if "app_id" in [r[1] for r in con.execute("pragma table_info('app')")] else "rowid"
    n = con.execute(f"delete from app where {idcol} in ({q})", drop_db).rowcount
    con.commit(); con.close()
    print(OK(f"database: removed {n} app row(s)."))
    changed = True

if changed:
    print("\nRestart the notification services so they pick up the change:")
    print("  killall usernoted NotificationCenter")
    print("Then run this script again to confirm. To undo, restore the files from the backup folder.")
else:
    print("Nothing changed.")
PY
)

python3 -c "$PY_SRC" "$@"
status=$?

if [[ " $* " == *" --prune "* && $status -eq 0 && "$(uname)" == "Darwin" && " $* " != *" --ncprefs "* ]]; then
  read -r -p "Restart usernoted and NotificationCenter now? [y/N] " r
  if [[ "$r" == [yY] ]]; then
    killall usernoted NotificationCenter 2>/dev/null || true
    echo "Done. Reopen System Settings > Notifications to check."
  fi
fi
