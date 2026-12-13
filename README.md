# notif-audit

> Finds macOS notification entries whose app or tool no longer exists, and removes the ones you choose.

macOS keeps the notification settings of apps after you uninstall them. This tool finds those leftovers,
shows the evidence for each one, and can remove them and put them back. It comes as a [macOS
application](#the-application) and as a [command](#the-command).

This is housekeeping of stored data. System Settings may already hide the entries of missing apps, so do not
expect the list you see there to change.

## Status

The tool works, but removing and undoing were tested live on **one Mac, with macOS 26.7.3 (build 25G342)**.
Apple does not document these formats, so on **any other build the tool only reports** and refuses to change
anything. [Adding a build](docs/development.md#add-a-macos-build) is possible.
The application uses the same code; its changes were tested on copies only.

Use it at your own risk.

## The application

<p>
  <a href="docs/images/app-light.png"><img width="49%" alt="The application in light mode: filters on the left, the list of entries in the middle, and the evidence for the selected entry on the right" src="docs/images/app-light.png"></a>
  <a href="docs/images/app-dark.png"><img width="49%" alt="The same window in dark mode" src="docs/images/app-dark.png"></a>
</p>

*Light and dark mode, shown with invented entries. Click a picture to enlarge it.*

- **See why.** Each entry has a status, and the checks behind it: its recorded path, Launch Services, Spotlight and the
  apps of your iPhone.
- **Choose, then review.** Only entries that can be removed have a checkbox. Nothing changes until you confirm a list of
  exactly what will be deleted.
- **Undo.** A backup is made before each removal, and **Undo last removal…** puts back what it deleted.
- **Safe by default.** If the data of macOS does not have the expected format, the application is read-only and says why.

There is no download: you [build it yourself](#install). [The guide](docs/gui.md) explains the window, the keyboard
shortcuts and the colours.

## The command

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

The options:

```bash
bin/notif-audit            # what needs attention; changes nothing
bin/notif-audit --all      # every entry
bin/notif-audit --json     # the complete report, for other programs
bin/notif-audit --prune    # choose entries to remove
bin/notif-audit --undo     # put back what the last --prune removed
```

`--prune` asks about each entry, shows your choice once more, and goes on only if you type `yes`. It makes a
backup of both stores first, and checks the result afterwards. [Usage](docs/usage.md) describes every option.

## Install

```bash
git clone https://github.com/alain2sf/notif-audit.git
cd notif-audit
```

**The command** needs macOS and Go 1.27.3 or newer:

```bash
make build        # creates bin/notif-audit
```

**The application** needs macOS 26 or newer, Go 1.27.3 or newer, Xcode or its command-line tools, and Node.js 22.12 or
newer with npm:

```bash
cd gui
(cd frontend && npm ci)
make app IDENTITY=-        # creates bin/Notif Audit.app
open "bin/Notif Audit.app"
```

Built like this, expect to grant the access below again after each build. With
[your own certificate](docs/gui.md#the-certificate), it is kept.

**Full Disk Access:** the notification database cannot be read without it. Give it to your terminal for the command, or
to Notif Audit for the application, in System Settings → Privacy & Security, then restart that program. Neither ever
needs `sudo`.

## Good to know

- **Check the list before you remove anything.** An app on a disk that is not connected can look missing.
- **Backups contain the text of stored notifications.** They are in
  `~/Library/Application Support/notif-audit/backups`, readable only by you, and never deleted automatically.
- **Nothing is sent anywhere.** The tool makes no network connections.

## Documentation

| Document | Content |
|---|---|
| [Usage](docs/usage.md) | every option, what each status means, backups, undo, problems |
| [The application](docs/gui.md) | using and building the application, its signature, developing it |
| [How it works](docs/how-it-works.md) | where macOS keeps the data, how a missing app is recognised, safety checks, limits |
| [Development](docs/development.md) | building, testing, packages, adding a macOS build |
| [Design of `--prune` and `--undo`](docs/prune-design.md) | decisions, failure handling, live test results |

## License

BSD 3-Clause, see [LICENSE](LICENSE).
