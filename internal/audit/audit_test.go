package audit_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"howett.net/plist"
	_ "modernc.org/sqlite"

	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/locate"
	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/usernoted"
)

const (
	build      = "25G342"
	fixtureDir = "../../testdata/macos-26.7.3-25G342"
	unplugged  = "/Volumes/notif-audit-test/App.app" // on a disk that is not connected
)

// entry is one preferences entry; an empty path is not recorded.
type entry struct {
	id, path string
	sources  []string
}

// app is one database row.
type app struct {
	id      int
	name    string
	records int
}

func document(t *testing.T, entries []entry) *ncprefs.Document {
	t.Helper()
	apps := []any{}
	for _, e := range entries {
		a := map[string]any{"bundle-id": e.id, "content_visibility": 0, "flags": 1, "grouping": 0}
		if e.path != "" {
			a["path"] = e.path
		}
		var src []any
		for _, p := range e.sources {
			s := map[string]any{"flags": 0, "uuid": "x"}
			if p != "" {
				s["path"] = p
			}
			src = append(src, s)
		}
		if src != nil {
			a["src"] = src
		}
		apps = append(apps, a)
	}
	data, err := plist.Marshal(map[string]any{
		"apps": apps, "content_visibility": 0, "dnd_prefs": []byte{1}, "play_forwarded_notifications_sounds": true,
		"sort_order": 0, "summarize_previews": false, "version": 1,
	}, plist.BinaryFormat)
	if err != nil {
		t.Fatal(err)
	}
	d, err := ncprefs.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func database(t *testing.T, apps []app) string {
	t.Helper()
	schema, err := os.ReadFile(filepath.Join(fixtureDir, "usernoted-schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "db")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	exec := func(query string, args ...any) {
		if _, err := conn.ExecContext(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(string(schema))
	exec("INSERT INTO dbinfo VALUES ('compatibleVersion', '17'), ('version', '19'), ('build', 'x')")
	for _, a := range apps {
		exec("INSERT INTO app (app_id, identifier) VALUES (?, ?)", a.id, a.name)
		for range a.records {
			exec("INSERT INTO record (app_id) VALUES (?)", a.id)
		}
	}
	return path
}

var (
	missing = locate.Check{State: locate.Missing}
	nowhere = locate.Result{LaunchServices: missing, Spotlight: missing, Phone: missing}
)

func at(path string) locate.Result {
	return locate.Result{LaunchServices: locate.Check{State: locate.Present, Paths: []string{path}}}
}

// locator answers from a map by lowercased id; any other id is nowhere.
type locator struct {
	known        map[string]locate.Result
	err          error
	spotlightErr error
}

func (l locator) Apps(_ context.Context, ids []string) (locate.Results, error) {
	res := locate.Results{ByID: map[string]locate.Result{}, SpotlightErr: l.spotlightErr}
	for _, id := range ids {
		r, ok := l.known[strings.ToLower(id)]
		switch {
		case id == "":
			r = locate.Result{}
		case !ok:
			r = nowhere
		}
		res.ByID[id] = r
	}
	return res, l.err
}

func options(t *testing.T, entries []entry, apps []app, l locator) audit.Options {
	t.Helper()
	d := document(t, entries)
	return audit.Options{
		Build:           build,
		LoadPreferences: func(context.Context) (*ncprefs.Document, error) { return d, nil },
		DatabasePath:    database(t, apps),
		Locator:         l,
	}
}

func run(t *testing.T, opts audit.Options) *audit.Report {
	t.Helper()
	r, err := audit.Run(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestItem checks the status and the removal of one bundle id at a time.
func TestItem(t *testing.T) {
	t.Parallel()
	// Not t.TempDir: that is below /var/folders, which the audit ignores.
	dir, err := os.MkdirTemp("/tmp", "notif-audit-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	mkdir := func(path string) string {
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	here := mkdir("Here.app")
	elsewhere := mkdir("Other/Here.app")
	tool := mkdir("bin/tool")
	helper := mkdir("Parent.app/Contents/Versions/2/Helper (Alerts).app")
	wrapped := mkdir("Phone.app/Wrapper/Phone.app")
	gone := filepath.Join(dir, "Gone.app")
	goneTool := filepath.Join(dir, "bin/gone-tool")
	const temporary = "/private/var/folders/xx/notif-audit-test/Wrapped.app"

	entries := func(e ...entry) []entry { return e }
	apps := func(a ...app) []app { return a }
	known := func(id string, r locate.Result) map[string]locate.Result { return map[string]locate.Result{id: r} }
	wholeEntry := ncprefs.Selection{Entries: []int{0}}
	source := func(i ...int) audit.Removal {
		var rm audit.Removal
		for _, j := range i {
			rm.Preferences.Sources = append(rm.Preferences.Sources, ncprefs.SourceRef{Entry: 0, Source: j})
		}
		return rm
	}

	tests := map[string]struct {
		entries []entry
		apps    []app
		known   map[string]locate.Result
		status  audit.Status
		parent  string
		removal audit.Removal
	}{
		"installed": {
			entries: entries(entry{id: "com.x.a", path: here}), apps: apps(app{1, "com.x.a", 2}),
			known: known("com.x.a", at(here)), status: audit.StatusOK,
		},
		"path exists, id not found": {
			entries: entries(entry{id: "com.x.a", path: here}), apps: apps(app{1, "com.x.a", 2}), status: audit.StatusOK,
		},
		"gone from both stores, ids in different case": {
			entries: entries(entry{id: "com.x.App", path: gone}), apps: apps(app{7, "com.x.app", 2}),
			status: audit.StatusMissing,
			removal: audit.Removal{Preferences: wholeEntry,
				Apps: []usernoted.App{{ID: 7, Identifier: "com.x.app", Records: 2}}},
		},
		"gone, only in the preferences": {
			entries: entries(entry{id: "com.x.a", path: gone}),
			status:  audit.StatusMissing, removal: audit.Removal{Preferences: wholeEntry},
		},
		"gone, only in the database": {
			apps:   apps(app{7, "com.x.a", 0}),
			status: audit.StatusMissing, removal: audit.Removal{Apps: []usernoted.App{{ID: 7, Identifier: "com.x.a"}}},
		},
		"gone with its sources": {
			entries: entries(entry{id: "com.x.a", path: gone, sources: []string{gone, goneTool}}),
			status:  audit.StatusMissing, removal: audit.Removal{Preferences: wholeEntry},
		},
		"moved": {
			entries: entries(entry{id: "com.x.a", path: gone}), known: known("com.x.a", at(elsewhere)),
			status: audit.StatusMoved,
		},
		"on a disk that is not connected": {
			entries: entries(entry{id: "com.x.a", path: unplugged}), apps: apps(app{1, "com.x.a", 0}),
			status: audit.StatusUnknown,
		},
		"disk not connected, but found": {
			entries: entries(entry{id: "com.x.a", path: unplugged}), known: known("com.x.a", at(here)),
			status: audit.StatusOK,
		},
		"lookup without an answer": {
			entries: entries(entry{id: "com.x.a", path: gone}), known: known("com.x.a", locate.Result{LaunchServices: missing}),
			status: audit.StatusUnknown,
		},
		"two entries, one path exists": {
			entries: entries(entry{id: "com.x.a", path: unplugged}, entry{id: "COM.x.a", path: here}),
			status:  audit.StatusOK,
		},
		"two entries, one path unknown": {
			entries: entries(entry{id: "com.x.a", path: gone}, entry{id: "COM.x.a", path: unplugged}),
			status:  audit.StatusUnknown,
		},
		"no recorded path": {
			entries: entries(entry{id: "com.x.a"}), apps: apps(app{1, "com.x.a", 0}), status: audit.StatusUnknown,
		},
		"temporary path": {
			entries: entries(entry{id: "com.x.a", path: temporary}), status: audit.StatusUnknown,
		},
		"iPhone app": {
			apps:   apps(app{1, "com.x.a", 0}),
			known:  known("com.x.a", locate.Result{LaunchServices: missing, Spotlight: missing, Phone: locate.Check{State: locate.Present}}),
			status: audit.StatusPhone,
		},

		"helper inside an app": {
			entries: entries(entry{id: "com.x.a.helper", path: helper}),
			status:  audit.StatusHelper, parent: filepath.Join(dir, "Parent.app"),
		},
		"helper in a folder that changed with an update": {
			entries: entries(entry{id: "com.x.a.helper", path: filepath.Join(dir, "Parent.app/Contents/Versions/1/Helper (Alerts).app"),
				sources: []string{filepath.Join(dir, "Parent.app/Contents/Versions/0/Helper (Alerts).app")}}),
			known:  known("com.x.a.helper", at(helper)),
			status: audit.StatusHelper, parent: filepath.Join(dir, "Parent.app"),
		},
		"helper not indexed, app exists": {
			apps: apps(app{1, "com.x.a.framework.helper", 0}), known: known("com.x.a", at(here)),
			status: audit.StatusHelper, parent: "com.x.a",
		},
		"helper not indexed, app unknown": {
			apps: apps(app{1, "com.x.a.framework.helper", 0}), known: known("com.x.a", locate.Result{}),
			status: audit.StatusUnknown,
		},
		"helper of an app that is gone": {
			apps:   apps(app{1, "com.x.a.framework.helper", 0}),
			status: audit.StatusMissing, removal: audit.Removal{Apps: []usernoted.App{{ID: 1, Identifier: "com.x.a.framework.helper"}}},
		},
		"iOS app in its wrapper is not a helper": {
			entries: entries(entry{id: "com.x.a", path: wrapped}), status: audit.StatusOK,
		},

		"Apple, gone from its path": {
			entries: entries(entry{id: "com.apple.iWork.X", path: gone}), apps: apps(app{1, "com.apple.iwork.x", 3}),
			status: audit.StatusMissing, removal: audit.Removal{Preferences: wholeEntry}, // never the database row
		},
		"Apple, only in the database": {
			apps: apps(app{1, "com.apple.x", 3}), status: audit.StatusSystem,
		},
		"Apple, no path": {
			entries: entries(entry{id: "com.apple.x"}), status: audit.StatusSystem,
		},
		"Apple, no path, lookup without an answer": {
			entries: entries(entry{id: "com.apple.x"}), known: known("com.apple.x", locate.Result{}), status: audit.StatusSystem,
		},
		"system center": {
			entries: entries(entry{id: "_SYSTEM_CENTER_:com.x.a"}), status: audit.StatusSystem,
		},
		"web center, only in the database": {
			apps: apps(app{1, "_web_center_:com.x.a", 0}), status: audit.StatusSystem,
		},

		"stale source": {
			entries: entries(entry{id: "com.x.a", path: here, sources: []string{"", goneTool, tool, here}}),
			status:  audit.StatusStaleSource, removal: source(1),
		},
		"two stale sources": {
			entries: entries(entry{id: "com.x.a", path: here, sources: []string{goneTool, tool, gone}}),
			status:  audit.StatusStaleSource, removal: source(0, 2),
		},
		"stale source of an Apple entry without path": {
			entries: entries(entry{id: "com.apple.x", sources: []string{goneTool}}),
			status:  audit.StatusStaleSource, removal: source(0),
		},
		"sources that prove nothing": {
			entries: entries(entry{id: "com.x.a", path: here, sources: []string{
				temporary, unplugged, filepath.Join(dir, "Old/Here.app")}}),
			status: audit.StatusOK,
		},

		"no bundle id": {
			entries: entries(entry{path: here, sources: []string{goneTool}}),
			status:  audit.StatusBroken, removal: audit.Removal{Preferences: wholeEntry},
		},
		"database row without bundle id": {
			apps: apps(app{1, "", 0}), status: audit.StatusSystem,
		},
		"database row without bundle id, with notifications": {
			apps: apps(app{1, "", 1}), status: audit.StatusSystem,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := run(t, options(t, tt.entries, tt.apps, locator{known: tt.known}))
			if len(r.Items) != 1 {
				t.Fatalf("%d items, want 1: %+v", len(r.Items), r.Items)
			}
			got := r.Items[0]
			if got.Status != tt.status || got.Parent != tt.parent {
				t.Errorf("status %q, parent %q, want %q and %q (%s)", got.Status, got.Parent, tt.status, tt.parent, got.Reason)
			}
			if !reflect.DeepEqual(got.Removal, tt.removal) {
				t.Errorf("removal = %+v, want %+v", got.Removal, tt.removal)
			}
			if got.Reason == "" {
				t.Error("no reason given")
			}
			if len(r.ReadOnly) != 0 || len(r.Warnings) != 0 {
				t.Errorf("read-only %q, warnings %q, want none", r.ReadOnly, r.Warnings)
			}
		})
	}
}

// TestPhoneAppName checks that an iPhone app has its real name, or else its id.
func TestPhoneAppName(t *testing.T) {
	t.Parallel()
	for phoneName, want := range map[string]string{"Example Cam": "Example Cam", "": "com.x.a"} {
		known := map[string]locate.Result{"com.x.a": {LaunchServices: missing, Spotlight: missing,
			Phone: locate.Check{State: locate.Present}, PhoneName: phoneName}}
		r := run(t, options(t, nil, []app{{1, "com.x.a", 0}}, locator{known: known}))
		if len(r.Items) != 1 || r.Items[0].Name != want {
			t.Errorf("items %+v, want one named %q", r.Items, want)
		}
	}
}

// TestItemsWithoutIDStaySeparate checks that rows without an id are never
// taken for one application.
func TestItemsWithoutIDStaySeparate(t *testing.T) {
	t.Parallel()
	r := run(t, options(t, []entry{{path: "/a"}, {path: "/b"}}, []app{{1, "", 0}}, locator{}))
	var got []audit.Status
	for _, item := range r.Items {
		got = append(got, item.Status)
	}
	if want := []audit.Status{audit.StatusBroken, audit.StatusBroken, audit.StatusSystem}; !slices.Equal(got, want) {
		t.Errorf("statuses %q, want %q", got, want)
	}
}

func TestOrder(t *testing.T) {
	t.Parallel()
	r := run(t, options(t,
		[]entry{{id: "com.apple.x"}, {id: "com.x.B", path: "/gone"}, {}},
		[]app{{1, "com.x.c", 0}, {2, "com.x.a", 0}}, locator{}))
	var got []string
	for _, item := range r.Items {
		got = append(got, item.ID)
	}
	if want := []string{"com.x.a", "com.x.B", "com.x.c", "", "com.apple.x"}; !slices.Equal(got, want) {
		t.Errorf("order %q, want %q", got, want)
	}
	if r.Preferences.Count != 3 || r.Database.Count != 2 {
		t.Errorf("counts %d and %d, want 3 and 2", r.Preferences.Count, r.Database.Count)
	}
}

// TestReadOnly checks the cases in which nothing may be changed, although the
// report itself is complete.
func TestReadOnly(t *testing.T) {
	t.Parallel()
	entries, apps := []entry{{id: "com.x.a", path: "/gone"}}, []app{{1, "com.x.b", 0}}
	boom := errors.New("boom")
	tests := map[string]struct {
		change  func(*testing.T, *audit.Options)
		reasons int
		items   int
	}{
		"unverified build": {func(_ *testing.T, o *audit.Options) { o.Build = "99A1" }, 2, 2},
		"database schema changed": {func(t *testing.T, o *audit.Options) {
			conn, err := sql.Open("sqlite", o.DatabasePath)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if _, err := conn.ExecContext(t.Context(), "DROP TRIGGER app_deleted"); err != nil {
				t.Fatal(err)
			}
		}, 1, 2},
		"preferences not readable": {func(_ *testing.T, o *audit.Options) {
			o.LoadPreferences = func(context.Context) (*ncprefs.Document, error) { return nil, boom }
		}, 1, 1},
		"database not readable": {func(_ *testing.T, o *audit.Options) { o.DatabasePath += "-gone" }, 1, 1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			opts := options(t, entries, apps, locator{})
			tt.change(t, &opts)
			r := run(t, opts)
			if len(r.ReadOnly) != tt.reasons || len(r.Items) != tt.items {
				t.Errorf("read-only %q with %d items, want %d reasons and %d items", r.ReadOnly, len(r.Items), tt.reasons, tt.items)
			}
		})
	}

	t.Run("nothing readable", func(t *testing.T) {
		t.Parallel()
		opts := options(t, entries, apps, locator{})
		opts.DatabasePath += "-gone"
		opts.LoadPreferences = func(context.Context) (*ncprefs.Document, error) { return nil, boom }
		if _, err := audit.Run(t.Context(), opts); !errors.Is(err, boom) {
			t.Errorf("error = %v, want boom", err)
		}
	})
}

func TestLocatorProblems(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	if _, err := audit.Run(t.Context(), options(t, nil, []app{{1, "com.x.a", 0}}, locator{err: boom})); !errors.Is(err, boom) {
		t.Errorf("error = %v, want boom", err)
	}
	// Two lookups, one warning.
	r := run(t, options(t, nil, []app{{1, "com.x.a", 0}}, locator{spotlightErr: boom}))
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "boom") {
		t.Errorf("warnings = %q, want one about boom", r.Warnings)
	}
}

func TestCancelled(t *testing.T) {
	t.Parallel()
	opts := options(t, nil, nil, locator{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := audit.Run(ctx, opts); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}
