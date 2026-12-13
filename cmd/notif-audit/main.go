// Command notif-audit finds macOS notification entries whose application or
// tool no longer exists, and removes the ones that the user selects.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/locate"
	"github.com/alain2sf/notif-audit/internal/prune"
	"github.com/alain2sf/notif-audit/internal/view"
)

// Version and BuildTime are set at build time with -ldflags (see the Makefile).
var (
	Version   = "dev"
	BuildTime = "unknown"
)

const usage = `Usage: notif-audit [options]

Reports macOS notification entries whose application or tool no longer exists.
Without --prune or --undo nothing is changed. The terminal needs Full Disk
Access to read the database.

Report:
  --all              list every entry, not only those that need attention
  --json             print the complete report as JSON

Changes (they ask before doing anything, and make a backup first):
  --prune            choose entries to remove
  --undo             put back what the last --prune removed

Other stores, to work on copies:
  --ncprefs FILE     a property list file instead of the live preferences
  --db FILE          another copy of the usernoted database
  --backup-dir DIR   where backups go (default: ~/Library/Application Support/
                     notif-audit/backups)
  --prune and --undo need all three of them, or no file at all.

  --version          print the version and exit
  -h, --help         print this help and exit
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
	info, err := os.Stdin.Stat()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	p := program{
		home:        home,
		build:       prune.MacOSBuild,
		locator:     locate.New(locate.Exec, home),
		restart:     prune.RestartServices,
		settle:      10 * time.Second,
		stdin:       os.Stdin,
		interactive: err == nil && info.Mode()&os.ModeCharDevice != 0,
		stdout:      os.Stdout,
		stderr:      os.Stderr,
	}
	code := p.run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}

// program holds what the command needs from the system.
type program struct {
	home        string
	build       func(context.Context) (string, error)
	locator     audit.Locator
	restart     func(context.Context) error
	settle      time.Duration // how long after a restart the result is checked
	stdin       io.Reader
	interactive bool // stdin is a terminal
	stdout      io.Writer
	stderr      io.Writer
}

// options are the parsed command line.
type options struct {
	all, json, prune, undo, version bool
	stores                          prune.Stores
}

func parse(args []string) (options, error) {
	var o options
	flags := flag.NewFlagSet("notif-audit", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // the caller prints errors and help
	flags.BoolVar(&o.all, "all", false, "")
	flags.BoolVar(&o.json, "json", false, "")
	flags.BoolVar(&o.prune, "prune", false, "")
	flags.BoolVar(&o.undo, "undo", false, "")
	flags.BoolVar(&o.version, "version", false, "")
	flags.StringVar(&o.stores.Preferences, "ncprefs", "", "")
	flags.StringVar(&o.stores.Database, "db", "", "")
	flags.StringVar(&o.stores.BackupDir, "backup-dir", "", "")
	if err := flags.Parse(args); err != nil {
		return o, err
	}
	if flags.NArg() > 0 {
		return o, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	changes := o.prune || o.undo
	switch {
	case o.prune && o.undo:
		return o, errors.New("--prune and --undo exclude each other")
	case changes && (o.json || o.all):
		return o, errors.New("--json and --all are for the report only")
	case changes:
		return o, o.stores.CheckChange()
	}
	return o, nil
}

func (p program) run(ctx context.Context, args []string) int {
	o, err := parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(p.stdout, usage)
		return exitOK
	case err != nil:
		fmt.Fprintf(p.stderr, "notif-audit: %s (see notif-audit --help)\n", view.Printable(err.Error()))
		return exitUsage
	case o.version:
		fmt.Fprintf(p.stdout, "notif-audit %s (built %s)\n", Version, BuildTime)
		return exitOK
	}
	if err := p.execute(ctx, o); err != nil {
		fmt.Fprintf(p.stderr, "notif-audit: %s\n", view.Printable(err.Error()))
		return exitError
	}
	return exitOK
}

func (p program) execute(ctx context.Context, o options) error {
	if (o.prune || o.undo) && !p.interactive {
		return errors.New("--prune and --undo ask questions, so they need a terminal")
	}
	s, err := p.system(ctx, o)
	if err != nil {
		return err
	}
	switch {
	case o.prune:
		return p.prune(ctx, s)
	case o.undo:
		return p.undo(ctx, s)
	}
	r, err := s.Audit(ctx)
	if err != nil {
		return err
	}
	if o.json {
		return writeJSON(p.stdout, r)
	}
	return writeText(p.stdout, r, o.all)
}

func (p program) system(ctx context.Context, o options) (*prune.System, error) {
	build, err := p.build(ctx)
	if err != nil {
		return nil, err
	}
	s, err := prune.NewSystem(prune.Host{
		Home: p.home, Build: build, Version: Version, Locator: p.locator, Restart: p.restart, Settle: p.settle,
	}, o.stores)
	if err != nil {
		return nil, err
	}
	s.Progress = func(step prune.Step) { fmt.Fprintf(p.stdout, "  %s.\n", view.Printable(step.Text)) }
	return s, nil
}
