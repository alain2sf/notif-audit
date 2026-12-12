# Design: removing entries (`--prune`) and undoing it (`--undo`)

Status: **implemented.** Approved by the owner on 2026-12-12. All five live tests passed on 2026-12-13, on one
Mac with macOS 26.7.3 (25G342), followed by a first real cleanup.

## Goal

Remove the items the user selects from both stores, change nothing else, and be able to put them back.
If anything is in doubt, stop before the first write.

## Facts this relies on

| Fact | How it is known |
|---|---|
| `defaults import` merges: it replaces the top-level keys in the file and keeps all others | tested on a scratch file, 26.7.3 |
| `defaults import` refuses a file that is not a dictionary, exits 1 and changes nothing | tested on a scratch file |
| Deleting an `app` row deletes its rows in the six other tables (trigger) | schema, tested on a copy |
| `app_id` values are reused: after deleting the highest one, the next new app gets it | tested on a copy |
| Deleted rows can be copied back from a backup, giving a dump identical to the original | tested on a copy |
| `usernoted` keeps the database open all the time, and launchd restarts it when it exits (`keepalive`) | `lsof`, `launchctl print` |
| `usernoted` does not write removed apps back after a normal restart | live tests 2, 3 and 5 |

## User interface

`notif-audit --prune`, only on a terminal:

1. Run the audit. If the report is read-only, print the reasons and stop.
2. Ask about each item: `y` remove, `N` keep (default), `q` stop asking.
3. Print the review: what will be deleted from each store, how many stored notifications, and where the
   backup goes.
4. Ask once more for the whole list. Only the typed word `yes` continues.
5. Apply, and print the result of each step.

There is no option to skip the questions. `notif-audit --undo` puts the last removal back.

`--ncprefs FILE` and `--db FILE` work with `--prune` and `--undo` for tests, but only together and with
`--backup-dir DIR`: never one file and one live store. Files are changed in place, and no service is
restarted. The manifest names the stores, so that an undo never mixes them.

### Rows without a bundle id

A preferences entry without a bundle id is broken and can be removed. A database row without one is never
offered: it was at first, but when it was removed, `usernoted` had a new, empty one within ten seconds of its
restart. What makes it do so is not known. The row holds nothing, so it is reported as part of the system.

## Applying a removal

1. **Lock.** Take a lock file, so that two runs cannot overlap.
2. **Audit again.** Minutes can pass while the user answers. Every selected item must be exactly as it
   was, with the same positions. Otherwise stop: "changed since the report, run it again".
3. **Verify** both layouts for this macOS build (`ncprefs.Verify`, `usernoted.Verify`).
4. **Back up** both stores and write the manifest (below). Read the backup back and compare it.
5. **Write the preferences.** Import a file that holds only the key `apps`.
6. **Read back.** The live document must equal the original minus the selection. Otherwise go to
   *Failure*.
7. **Delete from the database** in one transaction, which checks the schema, the apps and all row counts
   again (`Verified.Delete`, exists).
8. **Restart the services.**
9. **Check again** after ten seconds: both stores must still be without the removed items. If some came
   back, say which. That is not a failure: an entry also returns when its app posts a notification.

The preferences come first because they are the store without transactions. If the database then refuses,
only the preferences have to be put back, and the database was never changed.

### Failure

| Failing step | What happens |
|---|---|
| 1 to 4 | Nothing was written. Report why. |
| 5 or 6 | Import `apps` from the backup, read back, report. |
| 7 | The transaction rolls back. Import `apps` from the backup, read back, report. |
| 8 | The removal is complete. Ask the user to log out and in. |
| Restoring fails | Print both backup paths and the exact commands to restore by hand. |

After step 5 has begun, Ctrl-C does not interrupt the run: it finishes or puts back.

### Remaining risk

The preferences service offers no lock. If another program changes `apps` in the few milliseconds
between the last read and the import, that change is lost. The window is kept as short as possible, and
a change after the import is noticed at step 6.

## Backup

`~/Library/Application Support/notif-audit/backups/<date-time>/`, directory mode 0700, files 0600:

- `ncprefs.plist`: the complete preferences.
- `usernoted.db`: the complete database. It **contains the text of stored notifications**.
- `manifest.json`: macOS build, tool version, the removed items, and the state: prepared, applied,
  undone.

Backups are never deleted automatically. The result tells where they are.

## Undo

Undo puts back only what was removed, and keeps everything that happened since. Replacing the whole
database would lose newer notifications, and would do so under a running `usernoted`.

- **Same checks** as a removal: lock, verified layouts, a new backup, read-back, rollback on failure.
- **Database:** attach the backup read-only and copy the rows of the removed apps back, in one
  transaction. An app whose bundle id is back already is skipped. If an `app_id` or a record id is in use
  again by something else, leave the database as it is and say so.
- **Preferences:** add the removed entries back to `apps`, at their old position if the rest is
  unchanged, otherwise at the end. An entry whose bundle id is back already is skipped. A removed source
  returns to its entry, unless its `uuid` is there again.
- **Only the last applied removal** can be undone.

## Restarting the services

`usernoted` may write its memory back when it is asked to stop. Two ways:

- **A. Normal stop:** `killall usernoted NotificationCenter` (what the prototype does). If `usernoted`
  saves on exit, removed entries return.
- **B. Forced stop:** `SIGKILL`, right after the commit, so that it cannot save. SQLite recovers from
  this by design. What `usernoted` had not saved yet, such as a notification of the last moment, is lost.

**Decided:** A. The tool never switches to B by itself: if entries return, the owner sees the result and
decides. Only processes of the current user are signalled.

## Code

| Package | Change |
|---|---|
| `internal/ncprefs` | write and read back, for the live domain and for a file; merge for undo |
| `internal/usernoted` | `Restore`: copy rows back from a `Backup` |
| `internal/prune` (new) | plan from the selected audit items, steps 1 to 9, undo, manifest, lock |
| `internal/audit` | hand over the documents it judged, so that positions stay valid |
| `cmd/notif-audit` | questions, review, results |

The GUI will use `internal/prune` too: stage, review, apply and verify are the same steps. As elsewhere,
types carry the safety: a plan can only be made from a report that is not read-only.

## Tests

1. **Automatic, on files:** every failure in the table is provoked. After each one, both stores must
   equal the original. Also: undo after newer changes, reused ids, two runs at once.
2. **On copies of the real stores:** remove everything the report offers, then undo, and compare.
3. **Live, one step at a time, each with the owner's explicit yes:**
   1. Restart the services without any change. Are both stores unchanged?
      **Passed on 2026-12-13** (25G342). `usernoted` logs "Termination requested", closes the database and
      exits with code 0. launchd started both services again within a second. After ten seconds both
      stores were identical. A minute later one notification was gone, because the app that had posted it
      cleared it: the log names the request. Such changes are normal between two looks at the database.
   2. Remove one app that is only in the database and has no notifications. Check after ten seconds,
      after ten minutes, and after the next login.
      **Passed on 2026-12-13**, with the normal stop. Exactly one app row and its category row were
      deleted, and both stores were otherwise unchanged. The app had not returned after ten seconds, after
      ten minutes, or after logging out and in.
   3. Remove one entry that is only in the preferences. Same checks, and look at System Settings.
      **Passed on 2026-12-13.** macOS accepted the import, and only that entry went. It had not returned
      after ten seconds, ten minutes, or logging out and in. System Settings did not show the old entries
      of other missing apps either, so it probably hides them: the proof is the data, not the list.
   4. Undo step 3. Is the entry back in System Settings?
      **Passed on 2026-12-13.** The complete preferences were identical to a copy from just before step 3,
      order included, and still were ten minutes later. Checked in the data, because System Settings hides
      this entry. Not covered: undo in the live database.
   5. Remove one app that is in both stores.
      **Passed on 2026-12-13.** Removed, undone and removed again. After the undo, the preferences and every
      row of the seven database tables were exactly as before. The app had not returned after ten minutes,
      or after logging out and in.

   Only then offer `--prune` for the whole list. **Done on 2026-12-13:** 31 items in one run (9 entries, 1
   source, 26 database apps, 2 stored notifications). Ten minutes later 30 of them were still gone. The
   exception was the database row without a bundle id, see above.

### What the live tests answered

- A normal stop of `usernoted` is enough. It did not write any removed app back, to either store.
- Restarting `usernoted` and `NotificationCenter` is enough. No logout is needed.
- System Settings showed none of the entries of missing apps that were looked for, before or after. The
  proof of a removal is the data, not the visible list.

Not tested live: a failure in the middle of a change, a notification that arrives during one, and undoing a
removal of more than one app. The first and the last are covered on files and copies.
