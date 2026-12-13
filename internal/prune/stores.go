package prune

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/usernoted"
)

// Host is the Mac and the program that works on it.
type Host struct {
	Home    string // home directory of the user
	Build   string // as printed by sw_vers -buildVersion
	Version string // of this program
	Locator audit.Locator
	Restart func(context.Context) error // normally RestartServices
	Settle  time.Duration               // see System
}

// Stores names the files to work on. An empty name means the live store, or
// the usual place for backups.
type Stores struct {
	Preferences string
	Database    string
	BackupDir   string
}

// CheckChange tells whether these stores may be changed together: both live,
// or both copies with a place of their own for backups.
func (s Stores) CheckChange() error {
	switch {
	case (s.Preferences == "") != (s.Database == ""):
		return errors.New("a change needs both --ncprefs and --db, or neither: never one copy and one live store")
	case s.Preferences != "" && s.BackupDir == "":
		return errors.New("a change to copies needs --backup-dir too")
	}
	return nil
}

// Live tells whether at least one of the stores is a live one.
func (s Stores) Live() bool { return s.Preferences == "" || s.Database == "" }

// NewSystem returns a system for these stores. Reports always work; a change
// is refused unless CheckChange allows it. Services are restarted only when
// both stores are live.
func NewSystem(h Host, s Stores) (*System, error) {
	sys := &System{
		Build:        h.Build,
		Version:      h.Version,
		Preferences:  ncprefs.Live(),
		DatabasePath: usernoted.DefaultPath(h.Home),
		Locator:      h.Locator,
		BackupDir:    filepath.Join(h.Home, "Library/Application Support/notif-audit/backups"),
		refuse:       s.CheckChange(),
	}
	if s.Preferences == "" && s.Database == "" {
		sys.Restart, sys.Settle = h.Restart, h.Settle
	}
	// Absolute paths, because the record of a removal names the stores.
	if s.Preferences != "" {
		path, err := filepath.Abs(s.Preferences)
		if err != nil {
			return nil, err
		}
		sys.Preferences = ncprefs.NewFile(path)
	}
	for _, f := range []struct {
		name   string
		target *string
	}{{s.Database, &sys.DatabasePath}, {s.BackupDir, &sys.BackupDir}} {
		if f.name == "" {
			continue
		}
		path, err := filepath.Abs(f.name)
		if err != nil {
			return nil, err
		}
		*f.target = path
	}
	return sys, nil
}

// MacOSBuild returns the build of the running macOS, such as 25G342.
func MacOSBuild(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "/usr/bin/sw_vers", "-buildVersion").Output()
	if err != nil {
		return "", fmt.Errorf("read the macOS build: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
