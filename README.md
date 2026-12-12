# notif-audit

> Finds macOS notification entries (System Settings → Notifications) whose app or binary no longer exists, and removes them safely.

**Status: in development.** The report works. Removing and undoing are tested on files and copies, but
**not yet on a live Mac**: do not use `--prune` without the file options for now.

```bash
make build
bin/notif-audit          # entries that need attention
bin/notif-audit --all    # every entry
bin/notif-audit --json   # the complete report, for other programs
bin/notif-audit --prune  # choose entries to remove: asks, backs up, removes, checks
bin/notif-audit --undo   # put back what the last --prune removed
```

Backups are in `~/Library/Application Support/notif-audit/backups`. They contain the text of stored
notifications and are never deleted automatically.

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
├── scripts/                # shell prototype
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

TODO: Add license.
