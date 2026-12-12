package prune_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/locate"
	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/prune"
	"github.com/alain2sf/notif-audit/internal/usernoted"
)

const (
	build      = "25G342"
	fixtureDir = "../../testdata/macos-26.7.3-25G342"
)

// nothing finds no application at all, so everything with a path is missing.
type nothing struct{}

func (nothing) Apps(_ context.Context, ids []string) (locate.Results, error) {
	res := locate.Results{ByID: map[string]locate.Result{}}
	missing := locate.Check{State: locate.Missing}
	for _, id := range ids {
		res.ByID[id] = locate.Result{LaunchServices: missing, Spotlight: missing, Phone: missing}
	}
	return res, nil
}

// world is a pair of stores with hooks to disturb a change.
type world struct {
	t      *testing.T
	system *prune.System
	file   ncprefs.File
	conn   *sql.DB // another program that has the database open

	loads, writes int
	onLoad        func(n int) error                           // before the n-th load
	onWrite       func(n int, write func() error) (err error) // instead of the n-th write
}

func (w *world) Name() string                        { return w.file.Name() }
func (w *world) RestoreCommand(backup string) string { return "restore " + backup }

func (w *world) Load(ctx context.Context) (*ncprefs.Document, error) {
	w.loads++
	if w.onLoad != nil {
		if err := w.onLoad(w.loads); err != nil {
			return nil, err
		}
	}
	return w.file.Load(ctx)
}

func (w *world) Write(ctx context.Context, v *ncprefs.Verified) error {
	w.writes++
	write := func() error { return w.file.Write(ctx, v) }
	if w.onWrite != nil {
		return w.onWrite(w.writes, write)
	}
	return write()
}

func newWorld(t *testing.T) *world {
	t.Helper()
	dir := t.TempDir()
	prefs, err := os.ReadFile(filepath.Join(fixtureDir, "ncprefs-synthetic.plist"))
	if err != nil {
		t.Fatal(err)
	}
	prefsPath, dbPath := filepath.Join(dir, "prefs.plist"), filepath.Join(dir, "db")
	if err := os.WriteFile(prefsPath, prefs, 0o600); err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(filepath.Join(fixtureDir, "usernoted-schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	w := &world{t: t, file: ncprefs.NewFile(prefsPath), conn: conn}
	w.exec("PRAGMA journal_mode = WAL")
	w.exec(string(schema))
	w.exec(`INSERT INTO dbinfo VALUES ('compatibleVersion', '17'), ('version', '19');
		INSERT INTO app VALUES (1, 'com.example.editor', 2), (2, '', NULL), (3, 'com.example.only-db', NULL), (4, 'com.apple.finder', NULL);
		INSERT INTO record (rec_id, app_id, data) VALUES (10, 1, 'one'), (11, 1, 'two'), (12, 4, 'three');
		INSERT INTO delivered VALUES (1, x'01'), (4, x'02')`)
	w.system = &prune.System{
		Build: build, Version: "test", Preferences: w, DatabasePath: dbPath,
		Locator: nothing{}, BackupDir: filepath.Join(dir, "a", "backups"),
	}
	return w
}

func (w *world) exec(query string) {
	w.t.Helper()
	if _, err := w.conn.ExecContext(w.t.Context(), query); err != nil {
		w.t.Fatal(err)
	}
}

// state is the complete content of both stores.
type state struct {
	prefs *ncprefs.Document
	rows  []string
}

func (w *world) state() state {
	w.t.Helper()
	doc, err := w.file.Load(w.t.Context())
	if err != nil {
		w.t.Fatal(err)
	}
	return state{doc, dump(w.t, w.conn)}
}

func (w *world) expect(want state, what string) {
	w.t.Helper()
	got := w.state()
	if !got.prefs.Equal(want.prefs) {
		w.t.Errorf("%s: the preferences are not as expected", what)
	}
	if !slices.Equal(got.rows, want.rows) {
		w.t.Errorf("%s: the database holds %q, want %q", what, got.rows, want.rows)
	}
}

func dump(t *testing.T, conn *sql.DB) []string {
	t.Helper()
	var out []string
	for _, query := range []string{
		"SELECT 'app', app_id, identifier, badge FROM app ORDER BY app_id",
		"SELECT 'record', rec_id, app_id, data FROM record ORDER BY rec_id",
		"SELECT 'requests', app_id, list, 0 FROM requests ORDER BY app_id",
		"SELECT 'delivered', app_id, list, 0 FROM delivered ORDER BY app_id",
		"SELECT 'displayed', app_id, list, 0 FROM displayed ORDER BY app_id",
		"SELECT 'snoozed', app_id, list, 0 FROM snoozed ORDER BY app_id",
		"SELECT 'categories', app_id, categories, 0 FROM categories ORDER BY app_id",
	} {
		out = append(out, rowsOf(t, conn, query)...)
	}
	return out
}

func rowsOf(t *testing.T, conn *sql.DB, query string) []string {
	t.Helper()
	rows, err := conn.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a, b, c, d any
		if err := rows.Scan(&a, &b, &c, &d); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%v %v %v %v", a, b, c, d))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// plan selects everything that the report offers.
func plan(t *testing.T, s *prune.System) *prune.Plan {
	t.Helper()
	r, err := s.Audit(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	p, err := prune.NewPlan(r, offered(r))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func offered(r *audit.Report) []audit.Item {
	var items []audit.Item
	for _, item := range r.Items {
		if !item.Removal.Empty() {
			items = append(items, item)
		}
	}
	return items
}

func (w *world) apply() *prune.Result {
	w.t.Helper()
	res, err := w.system.Apply(w.t.Context(), plan(w.t, w.system))
	if err != nil {
		w.t.Fatal(err)
	}
	return res
}

func (w *world) last() *prune.Removal {
	w.t.Helper()
	last, err := w.system.LastRemoval()
	if err != nil {
		w.t.Fatal(err)
	}
	return last
}

func TestApplyAndUndo(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	original := w.state()
	res := w.apply()

	if want := (usernoted.Counts{App: 2, Record: 2, Delivered: 1}); res.Deleted != want {
		t.Errorf("deleted %+v, want %+v", res.Deleted, want)
	}
	if res.Returned != nil || res.CheckErr != nil {
		t.Errorf("returned %q, check error %v", res.Returned, res.CheckErr)
	}
	after := w.state()
	if want := []string{"app 2  <nil>", "app 4 com.apple.finder <nil>", "record 12 4 three", "delivered 4 [2] 0"}; !slices.Equal(after.rows, want) {
		t.Errorf("database holds %q, want %q", after.rows, want)
	}
	entries, err := after.prefs.Entries()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range entries {
		ids = append(ids, e.BundleID)
	}
	if want := []string{"com.apple.finder", "com.example.phone", "_SYSTEM_CENTER_:com.example.system", "_WEB_CENTER_:web.com.example"}; !slices.Equal(ids, want) {
		t.Errorf("preferences hold %q, want %q", ids, want)
	}
	r, err := w.system.Audit(t.Context())
	if err != nil || len(offered(r)) != 0 {
		t.Errorf("still offered: %+v, %v", offered(r), err)
	}

	// The backup is complete, and only the user can read it.
	saved, err := ncprefs.NewFile(filepath.Join(res.Backup, "ncprefs.plist")).Load(t.Context())
	if err != nil || !saved.Equal(original.prefs) {
		t.Errorf("backup of the preferences differs: %v", err)
	}
	for path, want := range map[string]os.FileMode{
		w.system.BackupDir: 0o700, res.Backup: 0o700,
		filepath.Join(res.Backup, "ncprefs.plist"): 0o600, filepath.Join(res.Backup, "usernoted.db"): 0o600,
		filepath.Join(res.Backup, "manifest.json"): 0o600,
	} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: mode %v, %v, want %v", path, info.Mode().Perm(), err, want)
		}
	}

	last := w.last()
	if last.Dir != res.Backup || last.State != prune.StateApplied || len(last.Entries) != 5 || len(last.Sources) != 2 || len(last.Apps) != 2 {
		t.Errorf("last removal = %+v", last)
	}
	undone, err := w.system.Undo(t.Context(), last)
	if err != nil {
		t.Fatal(err)
	}
	if undone.Skipped != nil || undone.Missing != nil || undone.CheckErr != nil || undone.Added != res.Deleted {
		t.Errorf("undo = %+v", undone)
	}
	w.expect(original, "after the undo")
	if _, err := w.system.LastRemoval(); !errors.Is(err, prune.ErrNothingToUndo) {
		t.Errorf("second undo: error = %v, want ErrNothingToUndo", err)
	}
	if _, err := w.system.Undo(t.Context(), last); !errors.Is(err, prune.ErrNothingToUndo) {
		t.Errorf("undo with the old record: error = %v, want ErrNothingToUndo", err)
	}
}

func TestOneStoreOnly(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"com.example.browser", "com.example.only-db"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			original := w.state()
			r, err := w.system.Audit(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			p, err := prune.NewPlan(r, slices.DeleteFunc(offered(r), func(i audit.Item) bool { return i.ID != id }))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.system.Apply(t.Context(), p); err != nil {
				t.Fatal(err)
			}
			now := w.state()
			if inPrefs := id == "com.example.browser"; now.prefs.Equal(original.prefs) == inPrefs ||
				slices.Equal(now.rows, original.rows) != inPrefs {
				t.Error("wrong store changed")
			}
			if _, err := w.system.Undo(t.Context(), w.last()); err != nil {
				t.Fatal(err)
			}
			w.expect(original, "after the undo")
		})
	}
}

func TestNewPlanRefuses(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	r, err := w.system.Audit(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prune.NewPlan(r, nil); err == nil {
		t.Error("accepted an empty selection")
	}
	nothingToRemove := slices.DeleteFunc(slices.Clone(r.Items), func(i audit.Item) bool { return !i.Removal.Empty() })
	if _, err := prune.NewPlan(r, nothingToRemove[:1]); err == nil {
		t.Error("accepted an item with nothing to remove")
	}
	invented := offered(r)[0]
	invented.Removal.Preferences.Entries = []int{0}
	if _, err := prune.NewPlan(r, []audit.Item{invented}); err == nil {
		t.Error("accepted an item that is not in the report")
	}
	r.ReadOnly = []string{"reason"}
	if _, err := prune.NewPlan(r, offered(r)); err == nil || !strings.Contains(err.Error(), "reason") {
		t.Errorf("read-only report: error = %v", err)
	}
}

// rewrite changes the preferences as another program would.
func (w *world) rewrite(sel ncprefs.Selection) {
	w.t.Helper()
	doc, err := w.file.Load(w.t.Context())
	if err != nil {
		w.t.Fatal(err)
	}
	v, err := ncprefs.Verify(build, doc)
	if err != nil {
		w.t.Fatal(err)
	}
	after, err := v.Remove(sel)
	if err != nil {
		w.t.Fatal(err)
	}
	if v, err = ncprefs.Verify(build, after); err != nil {
		w.t.Fatal(err)
	}
	if err := w.file.Write(w.t.Context(), v); err != nil {
		w.t.Fatal(err)
	}
}

// TestApplyFails provokes a problem at every step. Afterwards both stores must
// be as they were just before the change, with nothing to undo.
func TestApplyFails(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	tests := map[string]struct {
		disturb func(*testing.T, *world) // after the plan is made
		want    error                    // nil: any error
		failure bool                     // it had begun to write
		changed bool                     // by the disturbance, so the stores differ from the original
	}{
		"preferences changed since the report": {
			disturb: func(_ *testing.T, w *world) { w.rewrite(ncprefs.Selection{Entries: []int{0}}) },
			want:    prune.ErrChanged, changed: true,
		},
		"database changed since the report": {
			disturb: func(_ *testing.T, w *world) { w.exec("INSERT INTO record (app_id) VALUES (1)") },
			want:    prune.ErrChanged, changed: true,
		},
		"schema changed since the report": {
			disturb: func(_ *testing.T, w *world) { w.exec("DROP TRIGGER app_deleted") },
		},
		"macOS updated since the report": {
			disturb: func(_ *testing.T, w *world) { w.system.Build = "99A1" },
		},
		"preferences changed just before the write": {
			disturb: func(_ *testing.T, w *world) {
				w.onLoad = func(n int) error {
					if n == 2 { // 1 is the second audit
						w.rewrite(ncprefs.Selection{Entries: []int{7}})
					}
					return nil
				}
			},
			want: prune.ErrChanged, changed: true,
		},
		"backup directory not writable": {
			disturb: func(t *testing.T, w *world) {
				if err := os.WriteFile(filepath.Dir(w.system.BackupDir), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			},
		},
		"write fails": {
			disturb: func(_ *testing.T, w *world) {
				w.onWrite = func(n int, write func() error) error {
					if n == 1 {
						return boom
					}
					return write()
				}
			},
			want: boom, failure: true,
		},
		"write fails after writing": {
			disturb: func(_ *testing.T, w *world) {
				w.onWrite = func(n int, write func() error) error {
					if err := write(); err != nil || n > 1 {
						return err
					}
					return boom
				}
			},
			want: boom, failure: true,
		},
		"write has no effect": {
			disturb: func(_ *testing.T, w *world) {
				w.onWrite = func(n int, write func() error) error {
					if n == 1 {
						return nil
					}
					return write()
				}
			},
			failure: true,
		},
		"write has another effect": {
			disturb: func(_ *testing.T, w *world) {
				w.onWrite = func(n int, write func() error) error {
					err := write()
					if n == 1 {
						w.rewrite(ncprefs.Selection{Entries: []int{0}})
					}
					return err
				}
			},
			failure: true,
		},
		"read back fails": {
			disturb: func(_ *testing.T, w *world) {
				w.onLoad = func(n int) error {
					if n == 3 {
						return boom
					}
					return nil
				}
			},
			want: boom, failure: true,
		},
		"database refuses": {
			disturb: func(_ *testing.T, w *world) {
				w.onWrite = func(n int, write func() error) error {
					if n == 1 {
						w.exec("UPDATE app SET identifier = 'com.example.other' WHERE app_id = 3")
					}
					return write()
				}
			},
			want: usernoted.ErrChanged, failure: true, changed: true,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			p := plan(t, w.system)
			w.loads = 0
			original := w.state()
			tt.disturb(t, w)
			before := w.state()

			res, err := w.system.Apply(t.Context(), p)
			if err == nil || res != nil || (tt.want != nil && !errors.Is(err, tt.want)) {
				t.Fatalf("Apply = %+v, %v, want error %v", res, err, tt.want)
			}
			var f *prune.Failure
			if errors.As(err, &f) != tt.failure {
				t.Errorf("error %v is a Failure: %v, want %v", err, !tt.failure, tt.failure)
			} else if tt.failure && f.PutBackErr != nil {
				t.Errorf("could not put back: %v", f.PutBackErr)
			}

			switch {
			case name == "preferences changed just before the write":
				if got := w.state(); !slices.Equal(got.rows, original.rows) || w.writes != 0 {
					t.Error("something was written")
				}
			case name == "database refuses":
				got := w.state()
				if !got.prefs.Equal(original.prefs) {
					t.Error("the preferences were not put back")
				}
				if len(got.rows) != len(original.rows) {
					t.Errorf("rows deleted: %q", got.rows)
				}
			case tt.changed:
				w.expect(before, "after the failure")
			default:
				w.expect(original, "after the failure")
			}
			if tt.failure == (w.writes == 0) {
				t.Errorf("%d writes", w.writes)
			}
			if name == "backup directory not writable" {
				return
			}
			if _, err := w.system.LastRemoval(); !errors.Is(err, prune.ErrNothingToUndo) {
				t.Errorf("LastRemoval: error = %v, want ErrNothingToUndo", err)
			}
		})
	}
}

// TestPutBackFails is the worst case: the user gets a command, and an undo
// repairs it.
func TestPutBackFails(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	w := newWorld(t)
	p := plan(t, w.system)
	original := w.state()
	w.onWrite = func(n int, write func() error) error {
		if n == 1 {
			return errors.Join(write(), boom)
		}
		return boom
	}
	_, err := w.system.Apply(t.Context(), p)
	var f *prune.Failure
	if !errors.As(err, &f) || !errors.Is(f.PutBackErr, boom) {
		t.Fatalf("error = %v, want a Failure that could not put back", err)
	}
	if want := "restore " + filepath.Join(f.Backup, "ncprefs.plist"); !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not contain %q", err, want)
	}

	w.onWrite = nil
	last := w.last()
	if last.State != prune.StatePrepared {
		t.Errorf("state = %q, want prepared", last.State)
	}
	if _, err := w.system.Undo(t.Context(), last); err != nil {
		t.Fatal(err)
	}
	w.expect(original, "after the undo")
}

// TestCancel checks that Ctrl-C stops a change before it writes, and never in
// the middle.
func TestCancel(t *testing.T) {
	t.Parallel()
	t.Run("before writing", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t)
		p := plan(t, w.system)
		original := w.state()
		ctx, cancel := context.WithCancel(t.Context())
		w.system.Progress = func(step string) {
			if strings.HasPrefix(step, "Backup made") {
				cancel()
			}
		}
		if _, err := w.system.Apply(ctx, p); !errors.Is(err, context.Canceled) || w.writes != 0 {
			t.Errorf("error = %v after %d writes, want context.Canceled after none", err, w.writes)
		}
		w.expect(original, "after Ctrl-C")
	})
	t.Run("while writing", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t)
		p := plan(t, w.system)
		ctx, cancel := context.WithCancel(t.Context())
		w.onWrite = func(_ int, write func() error) error { cancel(); return write() }
		res, err := w.system.Apply(ctx, p)
		if err != nil || res.CheckErr == nil {
			t.Fatalf("Apply = %+v, %v, want a completed change that was not checked", res, err)
		}
		if got := w.state(); len(got.rows) != 4 || w.last().State != prune.StateApplied {
			t.Errorf("the change is not complete: %q", got.rows)
		}
	})
}

func TestLock(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	p := plan(t, w.system)
	var inner error
	tried := false
	w.system.Progress = func(step string) {
		if strings.HasPrefix(step, "Backup made") && !tried {
			tried = true // once, or a broken lock would recurse for ever
			_, inner = w.system.Apply(t.Context(), p)
		}
	}
	if _, err := w.system.Apply(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if inner == nil || !strings.Contains(inner.Error(), "is running") {
		t.Errorf("second run: error = %v", inner)
	}
}

func TestAfterRestart(t *testing.T) {
	t.Parallel()
	t.Run("entries return", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t)
		w.system.Restart = func(context.Context) error {
			w.exec("INSERT INTO app (identifier) VALUES ('COM.example.only-db')")
			return nil
		}
		res := w.apply()
		if want := []string{"com.example.only-db in the database"}; !slices.Equal(res.Returned, want) {
			t.Errorf("returned %q, want %q", res.Returned, want)
		}
	})
	t.Run("restart fails", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t)
		boom := errors.New("boom")
		w.system.Restart = func(context.Context) error { return boom }
		if res := w.apply(); !errors.Is(res.CheckErr, boom) || w.last().State != prune.StateApplied {
			t.Errorf("result = %+v", res)
		}
	})
}

func TestUndoKeepsLaterChanges(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	original := w.state()
	w.apply()
	w.exec(`INSERT INTO app VALUES (9, 'com.example.only-db', NULL), (10, 'com.example.new', NULL);
		INSERT INTO record (rec_id, app_id, data) VALUES (50, 10, 'new')`)
	res, err := w.system.Undo(t.Context(), w.last())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"database app com.example.only-db"}; !slices.Equal(res.Skipped, want) {
		t.Errorf("skipped %q, want %q", res.Skipped, want)
	}
	got := w.state()
	if !got.prefs.Equal(original.prefs) {
		t.Error("the preferences are not as they were")
	}
	want := append(slices.DeleteFunc(slices.Clone(original.rows), func(r string) bool { return r == "app 3 com.example.only-db <nil>" }),
		"app 9 com.example.only-db <nil>", "app 10 com.example.new <nil>", "record 50 10 new")
	slices.Sort(want)
	slices.Sort(got.rows)
	if !slices.Equal(got.rows, want) {
		t.Errorf("database holds %q, want %q", got.rows, want)
	}
}

// TestUndoFails checks that a refused undo changes neither store and can be
// tried again.
func TestUndoFails(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.apply()
	w.exec("INSERT INTO app VALUES (1, 'com.example.new', NULL)") // takes the id of a removed app
	before := w.state()
	if _, err := w.system.Undo(t.Context(), w.last()); !errors.Is(err, usernoted.ErrConflict) {
		t.Fatalf("error = %v, want ErrConflict", err)
	}
	w.expect(before, "after the refused undo")
	if w.last().State != prune.StateApplied {
		t.Error("the removal can no longer be undone")
	}
}

func TestLastRemoval(t *testing.T) {
	t.Parallel()
	t.Run("none", func(t *testing.T) {
		t.Parallel()
		if _, err := newWorld(t).system.LastRemoval(); !errors.Is(err, prune.ErrNothingToUndo) {
			t.Errorf("error = %v, want ErrNothingToUndo", err)
		}
	})
	t.Run("other stores", func(t *testing.T) {
		t.Parallel()
		w, other := newWorld(t), newWorld(t)
		w.apply()
		other.system.BackupDir = w.system.BackupDir
		if _, err := other.system.LastRemoval(); !errors.Is(err, prune.ErrNothingToUndo) {
			t.Errorf("error = %v, want ErrNothingToUndo", err)
		}
	})
	t.Run("interrupted backup is skipped", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t)
		res := w.apply()
		if err := os.Mkdir(filepath.Join(w.system.BackupDir, "99990101T000000.000000Z"), 0o700); err != nil {
			t.Fatal(err)
		}
		if got := w.last().Dir; got != res.Backup {
			t.Errorf("last removal is %s, want %s", got, res.Backup)
		}
	})
	t.Run("damaged record stops", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t)
		res := w.apply()
		for _, content := range []string{"{", `{"format": 2}`} {
			if err := os.WriteFile(filepath.Join(res.Backup, "manifest.json"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := w.system.LastRemoval(); err == nil || errors.Is(err, prune.ErrNothingToUndo) {
				t.Errorf("%s: error = %v, want one about the record", content, err)
			}
		}
	})
}

// TestCopiesOfLiveStores removes everything that the report offers from copies
// of the real stores, with the real locator, and undoes it. The live stores are
// only read. The copies are deleted with the test directory.
func TestCopiesOfLiveStores(t *testing.T) {
	if os.Getenv("NOTIF_AUDIT_LIVE") != "1" {
		t.Skip("set NOTIF_AUDIT_LIVE=1 to copy the live stores")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	prefsPath, dbPath := filepath.Join(dir, "prefs.plist"), filepath.Join(dir, "db")
	live, err := ncprefs.Live().Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := live.Save(prefsPath); err != nil {
		t.Fatal(err)
	}
	db, err := usernoted.Open(t.Context(), usernoted.DefaultPath(home))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	v, err := db.Verify(t.Context(), build)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Backup(t.Context(), dbPath); err != nil {
		t.Fatal(err)
	}

	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	s := &prune.System{
		Build: build, Version: "test", Preferences: ncprefs.NewFile(prefsPath), DatabasePath: dbPath,
		Locator: locate.New(locate.Exec, home), BackupDir: filepath.Join(dir, "backups"),
	}
	rows := dump(t, conn)
	r, err := s.Audit(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(offered(r)) == 0 {
		t.Skip("the live stores have nothing to remove")
	}
	res, err := s.Apply(t.Context(), plan(t, s))
	if err != nil {
		t.Fatal(err)
	}
	if r, err = s.Audit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(offered(r)) != 0 || len(r.ReadOnly) != 0 {
		t.Errorf("after the removal: %d items offered, read-only %q", len(offered(r)), r.ReadOnly)
	}
	last, err := s.LastRemoval()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("removed %d entries, %d sources, %+v", len(last.Entries), len(last.Sources), res.Deleted)
	if _, err := s.Undo(t.Context(), last); err != nil {
		t.Fatal(err)
	}
	now, err := s.Preferences.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !now.Equal(live) {
		t.Error("the preferences are not as they were")
	}
	if !slices.Equal(dump(t, conn), rows) { // no details: this is real data
		t.Error("the database is not as it was")
	}
}
