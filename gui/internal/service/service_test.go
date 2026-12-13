package service_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/alain2sf/notif-audit/gui/internal/service"
	"github.com/alain2sf/notif-audit/internal/locate"
	"github.com/alain2sf/notif-audit/internal/prune"
)

const fixtureDir = "../../../testdata/macos-26.7.3-25G342"

// onlyFinder finds Finder and nothing else.
type onlyFinder struct{}

const finderPath = "/System/Library/CoreServices/Finder.app"

func (onlyFinder) Apps(_ context.Context, ids []string) (locate.Results, error) {
	res := locate.Results{ByID: map[string]locate.Result{}}
	missing := locate.Check{State: locate.Missing}
	for _, id := range ids {
		res.ByID[id] = locate.Result{LaunchServices: missing, Spotlight: missing, Phone: missing}
		if strings.EqualFold(id, "com.apple.finder") {
			res.ByID[id] = locate.Result{LaunchServices: locate.Check{State: locate.Present, Paths: []string{finderPath}}}
		}
	}
	return res, nil
}

func fakeIcons(_ context.Context, paths []string) ([][]byte, error) {
	out := make([][]byte, len(paths))
	for i, p := range paths {
		out[i] = []byte(p)
	}
	return out, nil
}

// newService works on copies of the invented stores.
func newService(t *testing.T, build string) (*service.Service, prune.Stores) {
	t.Helper()
	return newServiceWith(t, build, func(service.Step) {})
}

// newServiceWithSteps also returns the ids of the steps of each change.
func newServiceWithSteps(t *testing.T, build string) (*service.Service, prune.Stores, *[]string) {
	t.Helper()
	var steps []string
	s, stores := newServiceWith(t, build, func(step service.Step) { steps = append(steps, step.ID) })
	return s, stores, &steps
}

func newServiceWith(t *testing.T, build string, progress func(service.Step)) (*service.Service, prune.Stores) {
	t.Helper()
	dir := t.TempDir()
	stores := prune.Stores{
		Preferences: filepath.Join(dir, "prefs.plist"), Database: filepath.Join(dir, "db"), BackupDir: filepath.Join(dir, "backups"),
	}
	prefs, err := os.ReadFile(filepath.Join(fixtureDir, "ncprefs-synthetic.plist"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stores.Preferences, prefs, 0o600); err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(filepath.Join(fixtureDir, "usernoted-schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := sql.Open("sqlite", stores.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	for _, s := range []string{string(schema), `
		INSERT INTO dbinfo VALUES ('compatibleVersion', '17'), ('version', '19');
		INSERT INTO app (app_id, identifier) VALUES (1, 'com.example.editor'), (2, 'evil' || char(8238) || 'x'), (3, '');
		INSERT INTO record (app_id, data) VALUES (1, 'secret-text')`} {
		if _, err := conn.ExecContext(t.Context(), s); err != nil {
			t.Fatal(err)
		}
	}
	system, err := prune.NewSystem(prune.Host{Home: dir, Build: build, Locator: onlyFinder{}}, stores)
	if err != nil {
		t.Fatal(err)
	}
	return service.New(system, true, fakeIcons, progress), stores
}

func find(t *testing.T, scan *service.Scan, id string) service.Item {
	t.Helper()
	i := slices.IndexFunc(scan.Items, func(i service.Item) bool { return i.BundleID == id })
	if i < 0 {
		t.Fatalf("no item %q", id)
	}
	return scan.Items[i]
}

func TestScan(t *testing.T) {
	t.Parallel()
	s, _ := newService(t, "25G342")
	scan, err := s.Scan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !scan.Copies || scan.NeedsAccess || len(scan.ReadOnly) != 0 || scan.Preferences.Count != 9 || scan.Database.Count != 3 {
		t.Errorf("scan = %+v", scan)
	}

	editor := find(t, scan, "com.example.editor")
	if editor.Status != "missing" || !editor.Attention ||
		!slices.Equal(editor.Deletes, []string{"1 preferences entry", "1 database app", "1 stored notification"}) ||
		!slices.Equal(editor.Stores, []string{"Preferences: 1 entry", "Database: 1 app, 1 stored notification"}) {
		t.Errorf("editor = %+v", editor)
	}
	want := []service.Check{
		{Name: "Recorded path", State: "missing", Detail: "/Applications/Example Editor.app"},
		{Name: "Launch Services", State: "missing", Detail: "Not found"},
		{Name: "Spotlight", State: "missing", Detail: "Not found"},
		{Name: "iPhone apps", State: "missing", Detail: "Not found"},
	}
	if !slices.Equal(editor.Checks, want) {
		t.Errorf("checks of editor = %+v, want %+v", editor.Checks, want)
	}

	finder := find(t, scan, "com.apple.finder")
	if finder.Status != "stale-source" || len(finder.Gone) != 2 || finder.Checks[2].State != "skipped" {
		t.Errorf("finder = %+v", finder)
	}
	for _, item := range scan.Items {
		if strings.ContainsRune(item.BundleID+item.Name, '‮') {
			t.Errorf("text direction mark in %q", item.BundleID)
		}
		if item.Stores == nil || item.Checks == nil || item.Deletes == nil || item.Gone == nil {
			t.Errorf("%s has a nil list, which would be null for the interface", item.BundleID)
		}
		if item.Status == "system" && len(item.Deletes) > 0 {
			t.Errorf("a system item can be removed: %+v", item)
		}
	}
}

func TestScanReadOnly(t *testing.T) {
	t.Parallel()
	s, _ := newService(t, "99A1")
	scan, err := s.Scan(t.Context())
	if err != nil || len(scan.ReadOnly) == 0 {
		t.Errorf("scan = %+v, %v, want reasons for read-only", scan, err)
	}
}

func TestScanWithoutAccess(t *testing.T) {
	t.Parallel()
	s, stores := newService(t, "25G342")
	if err := os.Chmod(stores.Database, 0); err != nil {
		t.Fatal(err)
	}
	scan, err := s.Scan(t.Context())
	if err != nil || !scan.NeedsAccess || scan.Database.Error == "" || len(scan.ReadOnly) == 0 {
		t.Errorf("scan = %+v, %v, want NeedsAccess", scan, err)
	}
}

func TestLoadIcons(t *testing.T) {
	t.Parallel()
	s, _ := newService(t, "25G342")
	if _, err := s.LoadIcons(t.Context(), 1); !errors.Is(err, service.ErrOldScan) {
		t.Errorf("before a scan: error = %v, want ErrOldScan", err)
	}
	first, err := s.Scan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	icons, err := s.LoadIcons(t.Context(), first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := icons[find(t, first, "com.apple.finder").Key]; len(icons) != 1 || !strings.HasPrefix(got, "data:image/png;base64,") {
		t.Errorf("icons = %v, want only Finder's", icons)
	}
	if _, err := s.Scan(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadIcons(t.Context(), first.ID); !errors.Is(err, service.ErrOldScan) {
		t.Errorf("after another scan: error = %v, want ErrOldScan", err)
	}
}
