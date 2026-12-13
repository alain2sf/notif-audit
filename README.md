# notif-audit

> Finds macOS notification entries whose app or tool no longer exists, and removes the ones you choose.

macOS keeps the notification settings of apps after you uninstall them. This tool finds those leftovers,
shows the evidence for each one, and can remove them and put them back. It comes as a command and as a macOS
application.

This is housekeeping of stored data. System Settings may already hide the entries of missing apps, so do not
expect the list you see there to change.

## Status

The tool works, but removing and undoing were tested live on **one Mac, with macOS 26.7.3 (build 25G342)**.
Apple does not document these formats, so on **any other build the tool only reports** and refuses to change
anything. [Adding a build](docs/development.md#add-a-macos-build) is possible.
The application uses the same code; its changes were tested on copies only.

Use it at your own risk.

## Example

```
$ notif-audit
== Missing app

  Example Editor (com.example.editor)
      Gone from its recorded path, and not found anywhere else.
      Removal would delete: 1 preferences entry, 1 database app.

== Stale source

  Finder (com.apple.finder)
      The entry is kept, but this no longer exists: /opt/example/bin/removed-tool.
      Removal would delete: 1 source.

== Summary

  Preferences  114 entries
  Database     157 apps
  Missing app  1
  Stale source 1
  Helper       5
  System       43
  OK           107

Formats verified for macOS build 25G342.
Apps on a disk that is not connected can look missing: connect it and run this again.
2 items could be removed. Nothing was changed.
```

## Install

You need macOS and Go 1.27.3 or newer.

```bash
git clone https://github.com/alain2sf/notif-audit.git
cd notif-audit
make build        # creates bin/notif-audit
```

Give your terminal **Full Disk Access** in System Settings → Privacy & Security, then restart the terminal.
Without it, the notification database cannot be read. The tool never needs `sudo`.

For the application, see [docs/gui.md](docs/gui.md).

## Use

```bash
bin/notif-audit            # what needs attention; changes nothing
bin/notif-audit --all      # every entry
bin/notif-audit --json     # the complete report, for other programs
bin/notif-audit --prune    # choose entries to remove
bin/notif-audit --undo     # put back what the last --prune removed
```

`--prune` asks about each entry, shows your choice once more, and goes on only if you type `yes`. It makes a
backup of both stores first, and checks the result afterwards.

## Good to know

- **Check the list before you remove anything.** An app on a disk that is not connected can look missing.
- **Backups contain the text of stored notifications.** They are in
  `~/Library/Application Support/notif-audit/backups`, readable only by you, and never deleted automatically.
- **Nothing is sent anywhere.** The tool makes no network connections.

## Documentation

| Document | Content |
|---|---|
| [Usage](docs/usage.md) | every option, what each status means, backups, undo, problems |
| [The application](docs/gui.md) | using and building the macOS window, its signature, developing it |
| [How it works](docs/how-it-works.md) | where macOS keeps the data, how a missing app is recognised, safety checks, limits |
| [Development](docs/development.md) | building, testing, packages, adding a macOS build |
| [Design of `--prune` and `--undo`](docs/prune-design.md) | decisions, failure handling, live test results |

## License

BSD 3-Clause, see [LICENSE](LICENSE).
