# CLAUDE.md — notif-audit

Working notes for Claude Code. People should start with `README.md` and `docs/`.

The owner's shared Go rules load from `~/dev/Golang/CLAUDE.md`, which is not in this repository. This repository
is **public**: findings about the owner's Mac go in `CLAUDE.local.md` (git-ignored), never here.

## Project

- **Purpose:** find macOS notification entries (System Settings → Notifications) whose app or binary
  no longer exists, and remove them safely.
- **Kind:** command-line tool first, then a Wails GUI on the same packages.
- **Go version:** 1.27.3 (see `go.mod`). Module path: `github.com/alain2sf/notif-audit`
- **Documentation:** `docs/usage.md`, `docs/how-it-works.md`, `docs/development.md`, `docs/prune-design.md`.
  Update them, and the README, in the same change as the behaviour they describe.

## Status

| Part | State |
|---|---|
| `internal/ncprefs` | load, layout check, removal, restore, write |
| `internal/usernoted` | list, schema check, backup, transactional delete and restore |
| `internal/locate` | path check; lookup in Launch Services, Spotlight and among iPhone apps |
| `internal/audit` | report with what each removal would delete |
| `internal/prune` | removal and undo. All live tests passed on 25G342, and a first real cleanup is done |
| `cmd/notif-audit` | report as text or `--json`, `--prune`, `--undo` |
| `gui/` | in progress, plan approved. Base proven: window style, bindings, signing, Full Disk Access |

## Commands

```sh
make check    # the done gate: tidy-check, fmt-check, vet, build, go test -race -count=1
make build    # bin/notif-audit; run it without options for the report (read-only)
make help     # every target
NOTIF_AUDIT_LIVE=1 go test -count=1 -run TestLive ./internal/...   # reads the live stores, never writes
                                       # internal/prune: changes copies of them in a temporary directory
go test ./internal/ncprefs -run '^$' -fuzz FuzzParse -fuzztime 60s
```

`make deps` (`go mod tidy`) is the only target that changes `go.mod` or `go.sum`.

## Fail closed (hard requirement)

If there is any doubt that Apple changed an undocumented format, change nothing. Reports are still allowed.

- **Build:** verified layouts are tied to `sw_vers -buildVersion`. Unseen build → read-only.
- **Preferences:** unknown key, missing required key or wrong type → read-only. A key is optional only
  if it was absent from a real element.
- **Database:** hash the normalised `CREATE` statements of `sqlite_master`, **triggers included**, and
  check `version` and `compatibleVersion` in `dbinfo`. Anything unverified → read-only.
- **Before writing:** back up, then re-read the live data and stop if it changed since the report.
- **Preferences write:** `defaults import`, read back, and require exactly the original minus the
  planned removals. Otherwise restore the backup automatically and say so.
- **Database write:** one transaction; check the affected rows in every table before committing.
- If any check fails, never open a file for writing.

Adding a macOS build means capturing its real layout, comparing it, and adding
`testdata/<version>-<build>/`. Never add a build to a list just to make a check pass.

## Architecture

```
cmd/notif-audit/     command-line tool: report, --json, --prune
internal/ncprefs/    preferences: load, layout check, removal, restore, write
internal/usernoted/  database: fingerprint, query, backup, delete and restore in a transaction
internal/locate/     bundle id → path, existence checks
internal/audit/      combine both stores into a report
internal/prune/      apply a selection to both stores, undo it, backups
internal/view/       the report in words, safe text and JSON types, for the command and the GUI
internal/atomicfile/ replace a file in one step
gui/                 Wails app calling internal/audit and internal/prune, as a nested module
testdata/<version>-<build>/
```

- **Fail closed through types:** removal is a method of `ncprefs.Verified`, and only `ncprefs.Verify`
  makes one. `usernoted` does the same, and its `Delete` also requires a `Backup` of the same database.
- **No cgo in our code:** the Makefile sets `CGO_ENABLED=0`. Wails needs cgo, hence the nested module.
- **Approved modules:** `howett.net/plist` and `modernc.org/sqlite` (with what they require). Any other
  needs approval.
- **`github.com/remyoudompheng/bigfft`:** its README says it is a proof of concept, not for production.
  It is in `go.mod` through `modernc.org/sqlite` → `libc` → `mathutil`, and **not linked** into
  `bin/notif-audit` (checked with `go tool nm`, sqlite v1.64.0, 2026-12-13). Kept as is. Check again
  after a SQLite upgrade.
- **Bundle id → path:** one `osascript -l JavaScript` call to
  `NSWorkspace.URLsForApplicationsWithBundleIdentifier` for all ids, JSON in and out. It ignores case
  and also finds helper bundles. `mdfind` is asked only for the ids it does not find. Do not parse
  `lsregister -dump`.
- **Missing needs proof:** `locate` answers Present, Missing or Unknown, and only Missing can lead to a
  removal. `mdfind` succeeds with no output for an invalid query or a disabled index, so every lookup
  also asks for Finder: if that fails, the answer is Unknown. A path on a disk that is not connected
  is Unknown too.
- **JSON output** has its own types in `internal/view/report.go`. Increase `FormatVersion` when a field is
  removed or changes its meaning.
- **Never open and close the live database file yourself** while SQLite may have it open in the same
  process: closing it drops SQLite's locks. See `explain` in `internal/usernoted/db.go`.

## Audit rules

`internal/audit/judge.go`, one item per bundle id for both stores together. In doubt: Unknown, and
nothing to remove.

- **Missing** needs all of: every recorded path gone, not in Launch Services, Spotlight or the iPhone
  apps, and no existing application whose id the item's id starts with (it could be its helper).
- **An entry without a usable path** is never Missing. The temporary iOS wrappers are not usable paths.
- **`com.apple.*`:** a preferences entry can be Missing only if it records a path. A database row is
  never removed, because nothing there proves that a part of macOS is gone. Decided by the owner.
- **`_…` ids** are never touched.
- **No bundle id:** a preferences entry is broken, and removable. A database row is never removed:
  `usernoted` creates an empty one again when it restarts.
- **Stale source:** its path is gone and its file name differs from the entry's own application. Names
  that match are older places of the same application.
- **iPhone apps:** macOS forwards their notifications and keeps placeholder bundles in
  `~/Library/Daemon Containers/<uuid>/Data/Library/Caches/Placeholders-v6.noindex/`. They are not
  installed on the Mac, and only this directory shows it. The place is undocumented: if Apple moves it,
  such apps look Missing again.
- **Known blind spot:** macOS does not return apps on a disk that is not connected. If only the database
  knows such an app, it looks Missing. The report says so, and the user confirms every removal.
- **`ReadOnly` applies to both stores:** if one is unreadable or unverified, nothing may be changed.
- `defaults`, `mdfind` and `killall` run through `os/exec`.

## Store 1: `com.apple.ncprefs`

Checked on 26.7.3 (25G342). The exact layout is `internal/ncprefs/layout.go`.

- Read with `defaults export com.apple.ncprefs -`: the file on disk can be older than what `cfprefsd`
  holds. Write with `defaults import`, so that its cache does not undo the change. Import merges: it
  replaces the top-level keys in the file and keeps all others, so write only `apps`.
- `bundle-id` prefixes `_SYSTEM_CENTER_:` and `_WEB_CENTER_:` (Safari web push) have no path.
- A tool without its own bundle is recorded in the `src` list of the app that launched it, often
  Finder or Terminal. Remove only that `src` item, never the parent entry.
- `src` paths under `/private/var/folders/` are temporary wrappers (iOS apps). Ignore them.
- Chromium apps have two entries, the app and `<id>.framework.AlertNotificationService`. Not duplicates.
- An entry with an empty `bundle-id` is broken and can be removed.
- System Settings showed none of the eight missing apps looked for (live test 3), although their entries
  were here. Removing such entries is housekeeping; do not expect the visible list to change.
- Chromium helpers live in a versioned folder, so after an update both their `path` and their `src` path
  are missing although the helper exists. Look the id up before calling either stale.
- The database lowercases ids and this store does not: match entries of the two stores ignoring case.

## Store 2: the usernoted database

`~/Library/Group Containers/group.com.apple.usernoted/db2/db` (SQLite, WAL mode). The terminal or the
app needs Full Disk Access. Schema: `testdata/macos-26.7.3-25G342/usernoted-schema.sql`.

- `app.app_id` is the primary key; `app.identifier` holds lowercased bundle ids.
- The trigger `app_deleted` deletes the app's rows from `record`, `requests`, `delivered`, `displayed`,
  `snoozed` and `categories`. Delete the `app` row, then check all seven tables. Rows removed by a
  trigger are not in the statement's affected-row count.
- `dbinfo` on 25G342: `version` 19, `compatibleVersion` 17. Its `build` differs from the running macOS
  build, so never use it as the build check.
- Back up through SQLite (`VACUUM INTO`), not by copying files: `usernoted` keeps the database open.
- Deleted apps did not return after a normal restart of `usernoted`, nor after the next login, also when
  they were in both stores (live tests 2 and 5).

## Test data

- `ncprefs-synthetic.plist`: invented entries with the real structure. Tests use this one.
- `com.apple.ncprefs.plist`: a real capture, personal, git-ignored. `TestRealCapture` skips without it.
- Never commit a real capture or a database with rows.

## Security model

- **Input:** the output of `defaults`, the usernoted database and, later, files named on the command
  line. All belong to the current user. Bundle ids and paths inside are chosen by other apps: treat
  them as untrusted text (no shell, parameterised SQL, escape control characters when printing).
- **Accepted limit:** a crafted binary plist with shared references can make the decoder very slow, and
  a duplicate dictionary key keeps its last value. The preferences service produces neither.
- **Privileges:** runs as the user, never with `sudo`. Full Disk Access is inherited from the terminal.
- **Never log or print:** push tokens, and notification contents (`record.data`). Layout errors name
  keys and types, not values.

## GUI (agreed direction)

- **Wails** calling the Go packages directly; Svelte with plain CSS variables, no component library.
  Check the state of v2 and v3 before choosing. The owner installs the Wails tooling.
- **Layout:** see-through title bar, three panes.
  - **Sidebar:** filters "Needs attention" (default), "All entries", "Helpers"; counts for Missing app,
    Stale source, Broken; a safety card: green "Formats verified · macOS <build>" or amber
    "Read-only: <reason>". In read-only mode an explanation replaces the checkboxes and Apply.
  - **List:** icon, name, bundle id or source in monospace, status pill, checkbox. Helpers are dimmed
    and cannot be selected.
  - **Detail:** the stores the entry is in, each check with a tick or cross (path, Spotlight, Launch
    Services), and exactly what removal deletes, such as the number of stored notifications.
- **Flow:** stage → review → apply → verify. The bottom bar shows "N changes staged" and "Review
  changes". The review sheet lists removals in plain words, the backup location and one Apply button.
  The results view shows each step, with "Undo last change".
- **Look:** close to native. System font, automatic light/dark, rounded pills. Red = missing or broken,
  amber = stale source, grey = helper or OK; colour only for meaning.
- **Keyboard:** ⌘R rescan, ⌘F search, Space toggles a row, ⌘⏎ opens review.
- **Icons:** PNG, through the same `osascript`/`NSWorkspace` call.

## Next steps

1. GUI.

**Never run `--prune` or `--undo` on the live stores without the owner's explicit yes for that run.** For
tests, use copies with `--ncprefs`, `--db` and `--backup-dir`.

## Deliberate exceptions to the shared rules

None.
