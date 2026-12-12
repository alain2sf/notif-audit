# notif-audit.sh

Finds macOS notification entries (System Settings → Notifications) whose app or binary no longer exists, and optionally removes them.

> **Superseded.** This is the first prototype, kept for comparison. Use the Go program in this repository instead: it checks that Apple has not changed the formats before it writes, verifies the result and can undo it. This script does none of that, so use it for reports only, without `--prune`.

macOS has no button to delete an entry from its notification data. Entries for uninstalled apps, deleted command-line tools and moved bundles stay stored there. System Settings may already hide them: on the Mac where this was checked, it showed none of those that were looked for.

Tested against a copy of a macOS Tahoe 26.7 notification preferences file and a mock usernoted database. It has not been run end to end on a live Mac yet, so run it in report mode first.

## Requirements

- macOS (written for Tahoe 26.x; the stores it reads have existed since Sequoia 15)
- `python3` (comes with the Xcode Command Line Tools: `xcode-select --install`)
- **Full Disk Access for your terminal app** (System Settings → Privacy & Security → Full Disk Access), so it can read the usernoted database

The script is Bash with embedded Python. Python does the parsing, because Bash alone can't read binary plists or SQLite reliably. It uses only the Python standard library (`plistlib`, `sqlite3`).

## Usage

```bash
chmod +x notif-audit.sh

./notif-audit.sh            # report only, changes nothing
./notif-audit.sh --prune    # report, then ask y/N/q before each removal
```

| Option | Effect |
|---|---|
| *(none)* | Report only. Nothing is changed. |
| `--prune` | After the report, asks about each candidate one by one (`y` remove, `N` keep, `q` stop asking). Makes a backup first. |
| `--ncprefs FILE` | Read and write a plist file instead of the live `com.apple.ncprefs` domain. Useful for testing on a copy. |
| `--db FILE` | Use another copy of the usernoted database. Useful for testing on a copy. |

## What it checks

macOS keeps notification registrations in two places, and the list in System Settings can come from either:

1. **Notification preferences**: the `com.apple.ncprefs` domain (`~/Library/Preferences/com.apple.ncprefs.plist`). Each entry has a bundle ID, an app path, and a `src` list of the binaries that have posted notifications under that app.
2. **usernoted database**: `~/Library/Group Containers/group.com.apple.usernoted/db2/db` (SQLite). Its `app` table lists the bundle IDs that have registered for notifications.

To decide whether an app still exists, the script checks:

- the recorded path on disk
- **Launch Services** (`lsregister -dump`), matched by bundle ID
- **Spotlight** (`mdfind`), matched by bundle ID, case-insensitively

## Reading the report

### Notification preferences

| Status | Meaning | Removed by `--prune`? |
|---|---|---|
| `OK` | App exists at its recorded path. | No |
| `MISSING` | The app at the recorded path is gone and isn't found anywhere else. | Yes, the whole entry (after you confirm) |
| `STALESRC` | The app exists, but one of the binaries recorded under it is gone. | Only that binary's record; the entry is kept (after you confirm) |
| `BROKEN` | Entry with an empty bundle ID. Usually a leftover duplicate of another entry. | Yes, the whole entry (after you confirm) |
| `MOVED` | Recorded path is gone, but the same bundle ID exists elsewhere. | No |
| `NOTFOUND` | No path recorded and the bundle ID isn't found. | No (too little information) |

Apple system and web-notification entries that have no path on disk (`_SYSTEM_CENTER_:…`, `_WEB_CENTER_:…`) are skipped.

### usernoted database

| Status | Meaning | Removed by `--prune`? |
|---|---|---|
| `OK` | Bundle ID found on disk. | No |
| `HELPER` | A helper of an installed app, such as a Chromium browser's alert service (`…framework.alertnotificationservice`). | No |
| `NOTFOUND` | Neither Launch Services nor Spotlight knows the bundle ID. | Yes, the app row and every row that refers to it (after you confirm) |

`com.apple.*` and `_…` identifiers are skipped.

## Things to know

### "Duplicate" entries that aren't duplicates

Chromium-based browsers (Chrome, Chrome for Testing, Brave, Edge, and CEF/Electron apps) register **two** notification clients:

- the main app, for banner-style notifications
- an alert helper inside the app's framework, for alert-style notifications that stay on screen

Both appear under the app's name in System Settings, so they look like a duplicate. Both are needed. If you delete one, it comes back the next time the app posts that kind of notification. To silence the app, turn off **Allow notifications** on each entry instead.

### Command-line tools filed under other apps

A command-line tool that posts notifications without a bundle of its own gets recorded in the `src` list of the app that launched it, often **Terminal** or **Finder**. When such a tool is uninstalled, the script reports the parent entry as `STALESRC`. Prune removes only that tool's record, because removing the whole Finder or Terminal entry would reset that app's notification settings.

### False positives

- **Hidden folders:** Spotlight doesn't index hidden folders (for example `~/.cache`, where Puppeteer stores Chrome for Testing), external drives or excluded folders. If Launch Services doesn't know such an app either, it can show up as `NOTFOUND`. Answer `n` for anything you still use.
- **iOS apps on Apple Silicon:** these run from temporary wrapper paths under `/private/var/folders/…`. Those paths are ignored.

### Entries that come back

An entry returns whenever its app (or binary) posts a notification again. Removing entries is for apps and tools you've actually uninstalled.

## How `--prune` changes things

1. **Backup:** copies the current preferences and the database files (`db`, `db-wal`, `db-shm`) to `~/Desktop/notif-audit-backup-YYYYMMDD-HHMMSS/`.
2. **Preferences:** writes the edited plist back with `defaults import com.apple.ncprefs`. Going through the preferences service (`cfprefsd`) stops its cached copy from overwriting a direct file edit.
3. **Database:** deletes the selected rows from `app`, and from every other table that has an `app_id` column, such as stored notifications.
4. **Restart:** offers to run `killall usernoted NotificationCenter` so the change takes effect.

Then reopen System Settings → Notifications and run the script again to confirm.

### If an entry reappears right away

`usernoted` may have written its cached state over the change. Restart the Mac, then run `./notif-audit.sh --prune` again before opening any app.

## Undo

From the backup folder:

```bash
B=~/Desktop/notif-audit-backup-YYYYMMDD-HHMMSS
DB="$HOME/Library/Group Containers/group.com.apple.usernoted/db2"

defaults import com.apple.ncprefs "$B/com.apple.ncprefs.plist"
cp "$B"/db "$B"/db-wal "$B"/db-shm "$DB"/ 2>/dev/null
killall cfprefsd usernoted NotificationCenter
```

## Manual inspection

To look at the raw data yourself:

```bash
# Preferences entries matching a name
defaults export com.apple.ncprefs - | grep -i -B2 -A6 "example"

# Database entries matching a name
DB="$HOME/Library/Group Containers/group.com.apple.usernoted/db2/db"
sqlite3 "$DB" "select * from app;" | grep -i "example"

# Where Launch Services thinks a bundle lives
/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -dump \
  | grep -i -B5 "identifier:.*example"

# Unregister an app copy you deleted by hand
/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister -u "/path/to/Old.app"
```

## Limitations

- The usernoted database schema isn't documented by Apple. The script expects an `app` table with an `identifier` column, and uses `app_id` (or the table's first column) as the key. If the schema changes, the database part stops with a message and changes nothing.
- Entries with no recorded path are only reported, never removed.
- Removing an entry also removes its notification settings. If the app comes back, macOS asks for permission again.
