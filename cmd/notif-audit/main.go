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
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/locate"
	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/prune"
	"github.com/alain2sf/notif-audit/internal/usernoted"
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
		build:       systemBuild,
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
	prefs, db, backups              string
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
	flags.StringVar(&o.prefs, "ncprefs", "", "")
	flags.StringVar(&o.db, "db", "", "")
	flags.StringVar(&o.backups, "backup-dir", "", "")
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
	case changes && (o.prefs == "") != (o.db == ""):
		return o, errors.New("a change needs both --ncprefs and --db, or neither: never one copy and one live store")
	case changes && o.prefs != "" && o.backups == "":
		return o, errors.New("a change to copies needs --backup-dir too")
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
		fmt.Fprintf(p.stderr, "notif-audit: %s (see notif-audit --help)\n", printable(err.Error()))
		return exitUsage
	case o.version:
		fmt.Fprintf(p.stdout, "notif-audit %s (built %s)\n", Version, BuildTime)
		return exitOK
	}
	if err := p.execute(ctx, o); err != nil {
		fmt.Fprintf(p.stderr, "notif-audit: %s\n", printable(err.Error()))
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

// system selects the live stores, or the files named in the options. Services
// are restarted only for the live ones.
func (p program) system(ctx context.Context, o options) (*prune.System, error) {
	build, err := p.build(ctx)
	if err != nil {
		return nil, err
	}
	s := &prune.System{
		Build:        build,
		Version:      Version,
		Preferences:  ncprefs.Live(),
		DatabasePath: usernoted.DefaultPath(p.home),
		Locator:      p.locator,
		BackupDir:    filepath.Join(p.home, "Library/Application Support/notif-audit/backups"),
		Progress:     func(step string) { fmt.Fprintf(p.stdout, "  %s.\n", printable(step)) },
	}
	if o.prefs == "" && o.db == "" {
		s.Restart, s.Settle = p.restart, p.settle
	}
	// Absolute paths, because the record of a removal names the stores.
	if o.prefs != "" {
		path, err := filepath.Abs(o.prefs)
		if err != nil {
			return nil, err
		}
		s.Preferences = ncprefs.NewFile(path)
	}
	for _, f := range []struct {
		option string
		target *string
	}{{o.db, &s.DatabasePath}, {o.backups, &s.BackupDir}} {
		if f.option == "" {
			continue
		}
		if *f.target, err = filepath.Abs(f.option); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// systemBuild returns the build of the running macOS, such as 25G342.
func systemBuild(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "/usr/bin/sw_vers", "-buildVersion").Output()
	if err != nil {
		return "", fmt.Errorf("read the macOS build: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
