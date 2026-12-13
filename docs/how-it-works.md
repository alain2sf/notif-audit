# How it works

Apple documents none of what follows. It was observed on macOS 26.7.3 (25G342) and can change with any update.

## Where macOS keeps the data

### The preferences

The preferences domain `com.apple.ncprefs` has one entry per app, with its bundle id, its path and its
notification settings. An entry also has a list of *sources*: the programs that registered under it.

The tool reads and writes it with `defaults export` and `defaults import`, because the preferences service
(`cfprefsd`) can hold newer data than the file on disk, and could overwrite a direct change to that file. An import
replaces only the keys it contains, so the tool writes the list of apps and nothing else.

### The database

`~/Library/Group Containers/group.com.apple.usernoted/db2/db` is an SQLite database of `usernoted`, the notification
service. The table `app` has one row per app. Six other tables refer to it: stored notifications, requests,
delivered, displayed and snoozed lists, and categories. A trigger in the database deletes their rows when an app is
deleted.

## How a missing app is recognised

"Not found" is only evidence if the search worked. Every check therefore has three answers, *present*, *missing* and
*unknown*, and only a complete set of *missing* leads to a removal:

1. **Recorded path.** Missing only if the place can be examined. A path on a disk that is not connected, behind a
   broken link or in a closed directory is unknown.
2. **Launch Services.** One call asks macOS for all bundle ids at once.
3. **Spotlight**, for the ids that Launch Services does not know.
4. **iPhone apps.** macOS keeps placeholders for the apps of a linked iPhone. Their notifications can appear on the
   Mac although the app was never installed there. The placeholder also gives the name that the report shows, as a
   bundle id can be very different from the name on the iPhone. The name plays no part in the decision.

Launch Services and Spotlight are also asked for Finder each time. Spotlight answers a search with nothing when it
is turned off, exactly as if the app did not exist. If Finder is not found, the answer is unknown.

Some entries are treated with more care:

- **Helpers.** If a missing id starts with the id of an app that exists, it is probably its helper, and is kept.
- **Apple.** An Apple entry in the preferences can be removed only if its recorded path is gone. Apple rows in the
  database are never removed, because nothing there proves that a part of macOS is gone.
- **Rows without a bundle id** in the database are never removed: `usernoted` creates an empty one again.
- **Old places of the same app.** Chromium keeps its helpers in a folder named after the version, so old paths
  disappear with each update. A source with the file name of its own app is not called stale.

## How a change is kept safe

**Nothing is written unless the formats are known.** Each macOS build that the tool may change has a recorded
format. Every key and type of the preferences must match it, and so must the complete database schema, including
the trigger. Any difference, or an unknown build, makes the tool read-only.

A removal then goes through these steps, and an undo through almost the same:

1. Lock, so that two runs cannot overlap.
2. Run the complete audit again. Every chosen entry must be unchanged.
3. Back up both stores, and read the copies back.
4. Write the preferences, and read them back. They must be exactly the original without the chosen entries.
5. Delete from the database in one transaction. It checks the schema and the apps again, and commits only if each
   table lost exactly the expected rows.
6. Restart `usernoted` and Notification Center, so that they read the data again.
7. Check after ten seconds that nothing came back.

If step 4 or 5 fails, the preferences are put back. The database comes last, so a failure never leaves it changed.
[The design](prune-design.md) has the reasons and all failure cases.

## Privacy

- The tool makes no network connections.
- It never prints or decodes the contents of notifications or push tokens. It counts stored notifications.
- Backups are complete copies, so they do contain them. Only your user can read the files.
- Names and paths in the stores come from other programs. Control characters in them are escaped before they reach
  the terminal.

## Known limits

- **One tested build.** Changes were tested live on one Mac.
- **Disconnected disks.** macOS does not mention apps on them. If only the database knows such an app, it looks
  missing.
- **iPhone apps** are recognised by an undocumented folder. If Apple moves it, they will look missing.
- **A very small window.** The preferences service has no lock. If another program changes an entry in the
  milliseconds between the last check and the write, that change is lost.
- **Crafted files.** A hostile property list given with `--ncprefs` can make the tool very slow.
