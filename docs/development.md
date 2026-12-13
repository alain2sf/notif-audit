# Development

## Build and test

You need macOS and Go 1.27.3 or newer. The application in `gui/` is a module of its own, see
[The application](gui.md).

```bash
make check    # must pass before every commit: go.mod tidy, gofmt, vet, build, tests with -race
make build    # bin/notif-audit
make help     # all targets
```

`make staticcheck`, `make gosec` and `make vulncheck` need those tools installed. The Makefile never installs
anything, and `make deps` is the only target that changes `go.mod` or `go.sum`.

The tests use invented data and never touch your own stores. Two more kinds run on request:

```bash
# Read your live stores, and remove and undo everything on temporary copies of them
NOTIF_AUDIT_LIVE=1 go test -count=1 -run 'TestLive|TestCopies' ./internal/...

# Fuzz, one test at a time: the property list parser, removing and putting back, reading the name of an iPhone app, and
# making text safe to print
go test ./internal/ncprefs -run '^$' -fuzz FuzzParse -fuzztime 60s
go test ./internal/ncprefs -run '^$' -fuzz FuzzRemoveRestore -fuzztime 60s
go test ./internal/locate -run '^$' -fuzz FuzzPhoneName -fuzztime 60s
go test ./internal/view -run '^$' -fuzz FuzzPrintable -fuzztime 60s
```

## Packages

| Package | Responsibility |
|---|---|
| `cmd/notif-audit` | command line, report as text, questions |
| `internal/audit` | combines both stores into a report. The rules are in `judge.go` |
| `internal/prune` | applies a removal to both stores, undoes it, keeps the backups |
| `internal/ncprefs` | the preferences: read, check the format, remove, restore, write |
| `internal/usernoted` | the database: read, check the schema, back up, delete, restore |
| `internal/locate` | does an app exist? Path, Launch Services, Spotlight, iPhone apps |
| `internal/view` | the report in words, safe text for the terminal, and the JSON types |
| `internal/atomicfile` | replaces a file in one step |

Two ideas hold it together:

- **Types carry the safety.** Removing is a method of `Verified`, and only a successful format check makes a
  `Verified`. Deleting from the database also needs a `Backup`. Code that skips a check does not compile.
- **No cgo.** The command is pure Go; only the application in `gui/` needs cgo. Dependencies are `howett.net/plist` and `modernc.org/sqlite`, with what they
  require. Please open an issue before you add another.

## Rules for changes

- In doubt, the answer is *unknown* and nothing is removed. Never weaken a check to make something work.
- Every bug fix comes with a test that fails without it.
- Text from the stores is untrusted: no shell, only SQL with parameters, and escape it before printing.
- Never print notification contents or push tokens, and never put values in a format error.
- **Never commit real data.** A real property list or database shows which apps somebody uses. `.gitignore` covers
  `com.apple.ncprefs.plist` and names with `.real.`, but look at what you commit.

## Add a macOS build

On a build it does not know, the tool is read-only. To support one, compare its real formats with the recorded ones.
Never add a build only to make the message disappear.

1. Note the version and the build:

   ```bash
   sw_vers
   ```

2. Save the database schema, without any data, in a new `testdata/macos-<version>-<build>/`:

   ```bash
   DB="$HOME/Library/Group Containers/group.com.apple.usernoted/db2/db"
   sqlite3 -readonly "$DB" .schema > testdata/macos-<version>-<build>/usernoted-schema.sql
   sqlite3 -readonly "$DB" "SELECT key, value FROM dbinfo"
   ```

3. Compare the schema with the one of the last known build. If it is the same, the same fingerprint applies. If not,
   read `internal/usernoted/delete.go` and `restore.go` and check every statement against the new schema, the trigger
   above all.

4. Add the build to both `layouts` maps, in `internal/ncprefs/layout.go` and `internal/usernoted/layout.go`, and run
   the report:

   ```bash
   make build && bin/notif-audit
   ```

   It reads your live stores. After `Read-only:` it names the first differences in the preferences, and prints both
   fingerprints if the schema differs. Do not use `--prune` yet.

5. If the preferences differ, describe the new format as a new layout next to `layoutV1`. Do not loosen the old one.

6. Set the constant `build` and the fixture folder in the tests to the new build, and run `make check` and the tests
   on copies (`NOTIF_AUDIT_LIVE=1`, above).

7. Repeat the five live tests of [the design](prune-design.md#tests), one at a time, and write down the results. A
   format that looks the same can still be used differently.

In the pull request, say which of these steps you did. The schema and the results are enough: do not attach your
preferences or your database.
