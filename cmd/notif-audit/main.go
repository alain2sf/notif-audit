// Command notif-audit finds macOS notification entries whose application or
// tool no longer exists. It only reports: it changes nothing.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/locate"
	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/usernoted"
)

// Version and BuildTime are set at build time with -ldflags (see the Makefile).
var (
	Version   = "dev"
	BuildTime = "unknown"
)

const usage = `Usage: notif-audit [options]

Reports macOS notification entries whose application or tool no longer exists.
Nothing is changed. The terminal needs Full Disk Access to read the database.

Options:
  --all            list every entry, not only those that need attention
  --json           print the complete report as JSON
  --ncprefs FILE   read a property list file instead of the live preferences
  --db FILE        read another copy of the usernoted database
  --version        print the version and exit
  -h, --help       print this help and exit
`

// Exit codes.
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "notif-audit: %v\n", err)
		os.Exit(exitError)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	p := program{
		build:   systemBuild,
		locator: locate.New(locate.Exec, home),
		stdout:  os.Stdout,
		stderr:  os.Stderr,
	}
	code := p.run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}

// program holds what the command needs from the system.
type program struct {
	build   func(context.Context) (string, error)
	locator audit.Locator
	stdout  io.Writer
	stderr  io.Writer
}

func (p program) run(ctx context.Context, args []string) int {
	flags := flag.NewFlagSet("notif-audit", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // errors and help are printed here
	all := flags.Bool("all", false, "")
	asJSON := flags.Bool("json", false, "")
	prefsFile := flags.String("ncprefs", "", "")
	dbFile := flags.String("db", "", "")
	version := flags.Bool("version", false, "")

	err := flags.Parse(args)
	if err == nil && flags.NArg() > 0 {
		err = fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	switch {
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(p.stdout, usage)
		return exitOK
	case err != nil:
		fmt.Fprintf(p.stderr, "notif-audit: %s (see notif-audit --help)\n", printable(err.Error()))
		return exitUsage
	case *version:
		fmt.Fprintf(p.stdout, "notif-audit %s (built %s)\n", Version, BuildTime)
		return exitOK
	}

	if err := p.report(ctx, *prefsFile, *dbFile, *all, *asJSON); err != nil {
		fmt.Fprintf(p.stderr, "notif-audit: %s\n", printable(err.Error()))
		return exitError
	}
	return exitOK
}

func (p program) report(ctx context.Context, prefsFile, dbFile string, all, asJSON bool) error {
	build, err := p.build(ctx)
	if err != nil {
		return err
	}
	load := ncprefs.Load
	if prefsFile != "" {
		load = func(context.Context) (*ncprefs.Document, error) { return ncprefs.LoadFile(prefsFile) }
	}
	if dbFile == "" {
		if dbFile, err = usernoted.DefaultPath(); err != nil {
			return err
		}
	}
	r, err := audit.Run(ctx, audit.Options{
		Build:           build,
		LoadPreferences: load,
		DatabasePath:    dbFile,
		Locator:         p.locator,
	})
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(p.stdout, r)
	}
	return writeText(p.stdout, r, all)
}

// systemBuild returns the build of the running macOS, such as 25G342.
func systemBuild(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "/usr/bin/sw_vers", "-buildVersion").Output()
	if err != nil {
		return "", fmt.Errorf("read the macOS build: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
