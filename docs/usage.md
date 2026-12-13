# Usage

`notif-audit` without options prints a report and changes nothing.

## Before you start

Give your terminal **Full Disk Access** (System Settings → Privacy & Security → Full Disk Access) and restart
it. The notification database is protected. Run the tool as yourself, never with `sudo`.

## Options

| Option | Effect |
|---|---|
| *(none)* | Report the entries that need attention |
| `--all` | Report every entry |
| `--json` | Print the complete report as JSON |
| `--prune` | Choose entries to remove |
| `--undo` | Put back what the last `--prune` removed |
| `--ncprefs FILE` | Read a property list file instead of the live preferences |
| `--db FILE` | Read another copy of the notification database |
| `--backup-dir DIR` | Put backups somewhere else |
| `--version`, `--help` | Print the version, or the help |

`--prune` and `--undo` work on the live stores, or on copies. For copies they need `--ncprefs`, `--db` and
`--backup-dir` together, so that a copy and a live store are never mixed.

Exit codes: 0 for success, 1 for an error, 2 for a wrong command line. Finding entries is not an error, and
neither is answering no.

## Read the report

| Status | Meaning | Can be removed? |
|---|---|---|
| Missing app | The app is gone from its recorded path and is not found anywhere else | Yes |
| Stale source | The app exists, but a tool recorded in its entry is gone | Yes, only the record of the tool |
| Broken entry | A preferences entry without a bundle id | Yes |
| Unknown | There is not enough evidence | No |
| Moved | The app exists, but not at its recorded path | No |
| Helper | Part of an app that exists | No |
| iPhone app | An app of your iPhone, whose notifications can appear on the Mac | No |
| System | Belongs to macOS or to a web site | No |
| OK | The app exists | No, unless you uninstall it |

The report shows the first four. `--all` shows the others too.

### What looks strange but is normal

- **Two entries for a browser.** Chrome, Brave and other Chromium-based apps register twice: the app itself for
  banners, and a helper for alerts that stay on screen. Both are needed.
- **A command-line tool under Finder or Terminal.** A tool without an app of its own is recorded in the entry of
  the app that started it. Removing a stale source deletes only that record. Finder keeps its settings.
- **An app you still use is reported as missing.** It may be on a disk that is not connected, or in a place that
  neither Launch Services nor Spotlight knows. Answer `n`.

### Read-only

If the last lines say `Read-only:`, the tool will refuse to change anything, and give the reason: an unknown
macOS build, a changed format, or a store that could not be read. The report can still be used.

## Remove entries

```
$ notif-audit --prune
2 items could be removed. Answer y to remove, n to keep (default), q to stop asking.

[1/2] Example Editor (com.example.editor)
      Gone from its recorded path, and not found anywhere else.
      Deletes: 1 preferences entry, 1 database app.
      Remove? [y/N/q] y
…
== Review

  Example Editor (com.example.editor)

  In total: 1 preferences entry, 1 database app.

  Backup: a new folder in /Users/you/Library/Application Support/notif-audit/backups
  It holds both stores, with the text of stored notifications.
  The notification services are restarted afterwards.

Type yes to remove them: yes
```

- Pressing Return means no. `q` skips the remaining questions and keeps the answers given so far.
- Only the whole word `yes` starts the removal.
- **Ctrl-C** is safe at any time. Before the first write it cancels. After that, the change finishes or is put
  back.
- Banners on screen can disappear when the notification services restart.
- After ten seconds the tool checks whether anything came back, and tells you. An entry also returns when its
  app posts a notification again.
- If you install the app again later, macOS may ask again whether it may send notifications.

## Undo

`notif-audit --undo` shows the last removal and puts it back after you type `yes`. **Undo last removal…** in
[the application](gui.md) does the same. Both use the [backup](#backups) of that removal, in
`~/Library/Application Support/notif-audit/backups`.

- **It picks the last removal made on these same stores**, not simply the newest folder. An undo makes a backup too,
  and that one is never picked.
- **It does not restore the whole backup.** It puts back everything that this removal deleted, not single entries, and
  keeps what changed since: newer notifications, and settings of other apps. Entries that returned by themselves are
  left alone and listed.
- **It goes back one step only.** Once that removal is undone, it does not move on to an older one.
- **It needs the folder of that removal.** If you delete the folder, that removal can no longer be undone, and an
  older removal whose folder is still there would be offered instead.
- **Copies have their own backups.** `make demo` keeps them in `gui/bin/demo/backups` and never touches the real ones.
- If macOS has used one of the internal numbers again, the undo stops and changes nothing.

## Backups

Every removal and every undo makes a folder in `~/Library/Application Support/notif-audit/backups`, named after
the time in UTC:

| File | Content |
|---|---|
| `ncprefs.plist` | the complete notification preferences |
| `usernoted.db` | the complete notification database, **with the text of stored notifications** |
| `manifest.json` | what was removed, and whether it was undone |

Nothing deletes them automatically. [Undo](#undo) needs the folder of the last removal. Delete older ones when you no
longer want them.

### Restore the preferences by hand

If a change fails and the preferences cannot be put back automatically, the tool prints a command like this one.
It replaces all entries with those of the backup:

```bash
defaults import 'com.apple.ncprefs' '/path/to/backup/ncprefs.plist'
```

The database needs no such command: it is changed last, in one step that happens completely or not at all. Do not
copy `usernoted.db` over the live database. macOS keeps that file open, and this was never tested.

## JSON

`--json` prints one object:

| Field | Content |
|---|---|
| `format` | version of this structure, now 1. It increases when a field is removed or changes its meaning |
| `version`, `macosBuild` | of the tool, and of the running macOS |
| `readOnly` | reasons why nothing may be changed. Empty if changes are possible |
| `warnings` | for example, that Spotlight could not be used |
| `preferences`, `database` | `count`, and `error` if the store could not be read |
| `items` | one per bundle id |

Each item has `bundleId`, `name`, `status`, `reason`, the answers of `launchServices`, `spotlight` and `iphone`,
and what the two stores hold. `removal` is present only if something can be removed. The values of `status` are
`missing`, `stale-source`, `broken`, `unknown`, `moved`, `helper`, `iphone`, `system` and `ok`.

List the bundle ids of missing apps with `jq`:

```bash
notif-audit --json | jq -r '.items[] | select(.status == "missing") | .bundleId'
```

The output names the apps you use or used. Think of that before you share it.

## Problems

| Message or symptom | What to do |
|---|---|
| The database could not be read | Give the terminal Full Disk Access, and restart it |
| `not verified for this macOS build` | Expected on other builds. See [Add a macOS build](development.md#add-a-macos-build) |
| `the stores changed since the report` | Another program changed an entry meanwhile. Run the command again |
| `another removal or undo is running` | Wait for the other one to finish |
| `--prune and --undo ask questions, so they need a terminal` | Run it in a terminal window, without a pipe |
| Many entries are Unknown, with a warning about Spotlight | Spotlight is off or still indexing. Try again later |
| The result could not be checked | The change is complete. Log out and in, then run `notif-audit` |
