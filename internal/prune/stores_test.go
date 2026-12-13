package prune_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/alain2sf/notif-audit/internal/prune"
)

func TestNewSystem(t *testing.T) {
	t.Parallel()
	host := prune.Host{Home: "/Users/x", Build: build, Locator: nothing{}, Restart: func(context.Context) error { return nil }}
	tests := map[string]struct {
		stores              prune.Stores
		change, live, start bool // may be changed, a live store is involved, services are restarted
		prefs, database     string
	}{
		"live": {prune.Stores{}, true, true, true, "com.apple.ncprefs",
			"/Users/x/Library/Group Containers/group.com.apple.usernoted/db2/db"},
		"live, other backups": {prune.Stores{BackupDir: "/b"}, true, true, true, "com.apple.ncprefs",
			"/Users/x/Library/Group Containers/group.com.apple.usernoted/db2/db"},
		"copies":                    {prune.Stores{Preferences: "/p", Database: "/d", BackupDir: "/b"}, true, false, false, "/p", "/d"},
		"copies without backup dir": {prune.Stores{Preferences: "/p", Database: "/d"}, false, false, false, "/p", "/d"},
		"one copy of the database":  {prune.Stores{Database: "/d", BackupDir: "/b"}, false, true, false, "com.apple.ncprefs", "/d"},
		"one copy of the preferences": {prune.Stores{Preferences: "/p", BackupDir: "/b"}, false, true, false, "/p",
			"/Users/x/Library/Group Containers/group.com.apple.usernoted/db2/db"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, err := prune.NewSystem(host, tt.stores)
			if err != nil {
				t.Fatal(err)
			}
			if s.Preferences.Name() != tt.prefs || s.DatabasePath != tt.database {
				t.Errorf("stores %q and %q, want %q and %q", s.Preferences.Name(), s.DatabasePath, tt.prefs, tt.database)
			}
			if got := tt.stores.CheckChange() == nil; got != tt.change {
				t.Errorf("may be changed: %v, want %v", got, tt.change)
			}
			if got := tt.stores.Live(); got != tt.live {
				t.Errorf("live: %v, want %v", got, tt.live)
			}
			if got := s.Restart != nil; got != tt.start {
				t.Errorf("restarts services: %v, want %v", got, tt.start)
			}
		})
	}
}

// TestMixedStoresAreRefused checks that the refusal does not depend on the
// caller asking CheckChange first.
func TestMixedStoresAreRefused(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	p := plan(t, w.system)
	original := w.state()
	s, err := prune.NewSystem(prune.Host{Home: t.TempDir(), Build: build, Locator: nothing{}},
		prune.Stores{Preferences: filepath.Join(t.TempDir(), "p"), BackupDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	// The stores of the test, with the refusal of a mixed pair.
	s.Preferences, s.DatabasePath = w, w.system.DatabasePath
	if _, err := s.Apply(t.Context(), p); err == nil {
		t.Error("Apply accepted mixed stores")
	}
	if _, err := s.Undo(t.Context(), &prune.Removal{}); err == nil {
		t.Error("Undo accepted mixed stores")
	}
	w.expect(original, "after the refusal")
}
