# notif-audit

> Finds macOS notification entries (System Settings → Notifications) whose app or binary no longer exists, and removes them safely.

macOS keeps the notification settings of apps after you uninstall them. This tool finds those leftovers, shows
the evidence for each one, and removes the ones you choose.

This is housekeeping of stored data. System Settings may already hide the entries of missing apps, so do not
expect the list you see there to change.

**Status:** the command-line tool works. Removing and undoing were tested live on **one Mac, with macOS 26.7.3
(build 25G342)**. The formats are not documented by Apple, so on any other build the tool only reports and
refuses to change anything. Use it at your own risk. A graphical interface is planned.

```bash
make build
bin/notif-audit          # entries that need attention
bin/notif-audit --all    # every entry
bin/notif-audit --json   # the complete report, for other programs
bin/notif-audit --prune  # choose entries to remove: asks, backs up, removes, checks
bin/notif-audit --undo   # put back what the last --prune removed
```

Backups are in `~/Library/Application Support/notif-audit/backups`. They contain the text of stored
notifications and are never deleted automatically. `--undo` needs the one of the last removal, and puts back
everything that this removal deleted.

Check the report before you act on it: an app on a disk that is not connected can look missing.

## Design in short

- Reads two stores: the `com.apple.ncprefs` preferences and the usernoted database.
- Fails closed: on a store layout or macOS build that has not been verified, it
  reports but refuses to change anything.
- Backs up before writing, then reads the result back and checks it.

## Prerequisites

- macOS, and Go 1.27.3 or newer to build.
- Full Disk Access for the terminal, to read the usernoted database.
- Optional, for `make vulncheck`, `make staticcheck` and `make gosec`:
  `govulncheck`, `staticcheck` and `gosec`.

## Layout

```
notif-audit/
├── cmd/notif-audit/        # command-line tool
├── internal/               # private packages
├── docs/                   # design of --prune and --undo, with the live test results
├── scripts/                # old shell prototype, kept for comparison
├── testdata/<macos-build>/ # store layouts and fixtures per macOS build
├── go.mod
└── Makefile
```

## Getting started

```bash
make help             # list all targets
make check            # done gate: tidy-check, fmt-check, vet, build, tests with -race
make build            # vet + build bin/notif-audit
make run ARGS="-h"    # go run, passing flags to the program
make deps             # go mod tidy (the only target that changes go.mod / go.sum)
make vulncheck        # govulncheck ./... (needs network)
make clean            # remove artifacts, test cache and bin/
```

A change is done only when `make check` is clean.

## License

BSD 3-Clause, see [LICENSE](LICENSE).
