package prune

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/alain2sf/notif-audit/internal/atomicfile"
	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/usernoted"
)

// Names of the files in the directory of one change.
const (
	prefsFile    = "ncprefs.plist"
	databaseFile = "usernoted.db"
	manifestFile = "manifest.json"
)

// State tells how far a change got.
type State string

const (
	StatePrepared  State = "prepared"  // backup made; an interrupted change stays like this
	StateApplied   State = "applied"   // complete
	StateCancelled State = "cancelled" // failed, and nothing is changed
	StateUndone    State = "undone"    // a removal that was undone
)

const (
	kindRemoval = "removal"
	kindUndo    = "undo"
)

const manifestFormat = 1

// Manifest describes a change. It is kept with the backup made before it.
type Manifest struct {
	Format      int       `json:"format"`
	Kind        string    `json:"kind"`
	State       State     `json:"state"`
	Created     time.Time `json:"created"`
	Version     string    `json:"version"`
	MacOSBuild  string    `json:"macosBuild"`
	Preferences string    `json:"preferences"` // the stores that were changed
	Database    string    `json:"database"`
	Entries     []Entry   `json:"entries"`
	Sources     []Source  `json:"sources"`
	Apps        []App     `json:"apps"`
}

// Entry is a removed preferences entry. Index is its position in the backup.
type Entry struct {
	Index    int    `json:"index"`
	BundleID string `json:"bundleId"`
}

// Source is a removed "src" item, with its position in the backup.
type Source struct {
	Entry    int    `json:"entry"`
	Source   int    `json:"source"`
	BundleID string `json:"bundleId"`
	Path     string `json:"path"`
}

// App is a removed database app.
type App struct {
	AppID         int64  `json:"appId"`
	Identifier    string `json:"identifier"`
	Notifications int64  `json:"notifications"`
}

// describe fills in what a removal from these entries deletes.
func (m *Manifest) describe(rm audit.Removal, entries []ncprefs.Entry) {
	for _, i := range rm.Preferences.Entries {
		m.Entries = append(m.Entries, Entry{Index: i, BundleID: entries[i].BundleID})
	}
	for _, ref := range rm.Preferences.Sources {
		e := entries[ref.Entry]
		m.Sources = append(m.Sources, Source{
			Entry: ref.Entry, Source: ref.Source, BundleID: e.BundleID, Path: e.Sources[ref.Source].Path})
	}
	for _, a := range rm.Apps {
		m.Apps = append(m.Apps, App{AppID: a.ID, Identifier: a.Identifier, Notifications: a.Records})
	}
}

func (m *Manifest) selection() ncprefs.Selection {
	var sel ncprefs.Selection
	for _, e := range m.Entries {
		sel.Entries = append(sel.Entries, e.Index)
	}
	for _, s := range m.Sources {
		sel.Sources = append(sel.Sources, ncprefs.SourceRef{Entry: s.Entry, Source: s.Source})
	}
	return sel
}

func (m *Manifest) apps() []usernoted.App {
	var apps []usernoted.App
	for _, a := range m.Apps {
		apps = append(apps, usernoted.App{ID: a.AppID, Identifier: a.Identifier, Records: a.Notifications})
	}
	return apps
}

// present and absent name the parts of the removal that the stores do and do
// not hold now.
func (m *Manifest) compare(entries []ncprefs.Entry, apps []usernoted.App) (present, absent []string) {
	add := func(found bool, label string) {
		if found {
			present = append(present, label)
		} else {
			absent = append(absent, label)
		}
	}
	for _, e := range m.Entries {
		add(slices.ContainsFunc(entries, func(now ncprefs.Entry) bool {
			return strings.EqualFold(now.BundleID, e.BundleID)
		}), idLabel(e.BundleID)+" in the preferences")
	}
	for _, s := range m.Sources {
		add(slices.ContainsFunc(entries, func(now ncprefs.Entry) bool {
			return strings.EqualFold(now.BundleID, s.BundleID) &&
				slices.ContainsFunc(now.Sources, func(src ncprefs.Source) bool { return src.Path == s.Path })
		}), s.Path+" in the entry "+idLabel(s.BundleID))
	}
	for _, a := range m.Apps {
		add(slices.ContainsFunc(apps, func(now usernoted.App) bool {
			return strings.EqualFold(now.Identifier, a.Identifier)
		}), idLabel(a.Identifier)+" in the database")
	}
	return present, absent
}

func idLabel(id string) string {
	if id == "" {
		return "(no bundle id)"
	}
	return id
}

func (m *Manifest) save(dir string) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(dir, manifestFile), append(data, '\n'), 0o600)
}

func loadManifest(dir string) (*Manifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, manifestFile)) // #nosec G304 -- in the backup directory
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("read %s: %w", filepath.Join(dir, manifestFile), err)
	}
	if m.Format != manifestFormat {
		return nil, fmt.Errorf("read %s: format %d, want %d", filepath.Join(dir, manifestFile), m.Format, manifestFormat)
	}
	return &m, nil
}

// newBackupDir creates the directory of a change. Names sort by time.
func (s *System) newBackupDir(now time.Time) (string, error) {
	dir := filepath.Join(s.BackupDir, now.UTC().Format("20060102T150405.000000Z"))
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// changes returns the directories of all changes, newest first.
func (s *System) changes() ([]string, error) {
	entries, err := os.ReadDir(s.BackupDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, e := range slices.Backward(entries) { // ReadDir sorts by name
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(s.BackupDir, e.Name()))
		}
	}
	return dirs, nil
}

// lock keeps a second run away until the returned function is called. The
// system releases it if the program dies.
func (s *System) lock() (unlock func(), err error) {
	if err := os.MkdirAll(s.BackupDir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(s.BackupDir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) // #nosec G115 -- a file descriptor fits in an int
	if err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New("another removal or undo is running")
		}
		return nil, fmt.Errorf("lock %s: %w", f.Name(), err)
	}
	return func() { _ = f.Close() }, nil
}
