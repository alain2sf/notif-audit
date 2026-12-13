package usernoted_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/alain2sf/notif-audit/internal/usernoted"
)

const (
	build      = "25G342"
	schemaFile = "../../testdata/macos-26.7.3-25G342/usernoted-schema.sql"
)

// The invented rows of every test database.
var (
	finder = usernoted.App{ID: 1, Identifier: "com.apple.finder", Records: 1}
	gone   = usernoted.App{ID: 2, Identifier: "com.example.gone", Records: 3}
	silent = usernoted.App{ID: 3, Identifier: "com.example.silent"}
	noName = usernoted.App{ID: 5}
)

const rows = `
INSERT INTO dbinfo VALUES ('compatibleVersion', '17'), ('version', '19'), ('build', '22D68');
INSERT INTO app VALUES (1, 'com.apple.finder', NULL), (2, 'com.example.gone', 4),
                       (3, 'com.example.silent', NULL), (5, NULL, NULL);
INSERT INTO record (rec_id, app_id, uuid, data) VALUES
	(10, 1, x'01', x'aa'), (11, 2, x'02', x'bb'), (12, 2, x'03', x'cc'), (13, 2, x'04', x'dd');
INSERT INTO requests   VALUES (1, x'01'), (2, x'02');
INSERT INTO delivered  VALUES (1, x'01'), (2, x'02'), (3, x'03');
INSERT INTO displayed  VALUES (1, x'01'), (2, x'02');
INSERT INTO snoozed    VALUES (2, x'02');
INSERT INTO categories VALUES (1, x'01'), (2, x'02');`

// testDB is a database kept open by a writer in WAL mode, as usernoted does.
type testDB struct {
	path   string
	writer *sql.DB
}

func (db testDB) exec(t *testing.T, statements string) {
	t.Helper()
	if _, err := db.writer.ExecContext(t.Context(), statements); err != nil {
		t.Fatal(err)
	}
}

func newDB(t *testing.T) testDB {
	t.Helper()
	// Characters that would break a carelessly built SQLite URI.
	dir := filepath.Join(t.TempDir(), "Group Containers?mode=rwc#%41")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "db")
	db := testDB{path: path, writer: openRaw(t, path)}
	schema, err := os.ReadFile(schemaFile)
	if err != nil {
		t.Fatal(err)
	}
	db.exec(t, "PRAGMA journal_mode = WAL")
	db.exec(t, string(schema))
	db.exec(t, rows)
	return db
}

func openRaw(t *testing.T, path string) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path}).String())
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// dump returns every row of every table as text.
func dump(t *testing.T, conn *sql.DB) []string {
	t.Helper()
	var out []string
	for _, table := range []string{"app", "record", "requests", "delivered", "displayed", "snoozed", "categories", "dbinfo"} {
		func() {
			rows, err := conn.QueryContext(t.Context(), "SELECT * FROM "+table+" ORDER BY 1")
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			cols, err := rows.Columns()
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				values := make([]any, len(cols))
				targets := make([]any, len(cols))
				for i := range values {
					targets[i] = &values[i]
				}
				if err := rows.Scan(targets...); err != nil {
					t.Fatal(err)
				}
				out = append(out, fmt.Sprintf("%s %v", table, values))
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
		}()
	}
	return out
}

func open(t *testing.T, path string) *usernoted.DB {
	t.Helper()
	db, err := usernoted.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func verify(t *testing.T, path string) *usernoted.Verified {
	t.Helper()
	v, err := open(t, path).Verify(t.Context(), build)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func backup(t *testing.T, v *usernoted.Verified) *usernoted.Backup {
	t.Helper()
	b, err := v.Backup(t.Context(), filepath.Join(t.TempDir(), "backup.db"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestOpenMissing(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "db")
	if _, err := usernoted.Open(t.Context(), path); err == nil {
		t.Error("Open accepted a missing file")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Error("Open created the file")
	}
}

func TestOpenWithoutPermission(t *testing.T) {
	t.Parallel()
	path := newDB(t).path
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := usernoted.Open(t.Context(), path); !errors.Is(err, os.ErrPermission) {
		t.Errorf("error = %v, want ErrPermission", err)
	}
}

func TestOpenNotADatabase(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "db")
	if err := os.WriteFile(path, []byte("this is not an SQLite database, only text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := usernoted.Open(t.Context(), path); err == nil {
		t.Error("Open accepted a text file")
	}
}

func TestApps(t *testing.T) {
	t.Parallel()
	apps, err := open(t, newDB(t).path).Apps(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := []usernoted.App{finder, gone, silent, noName}; !slices.Equal(apps, want) {
		t.Errorf("Apps = %+v, want %+v", apps, want)
	}
}

func TestVerify(t *testing.T) {
	t.Parallel()
	db := open(t, newDB(t).path)
	if _, err := db.Verify(t.Context(), build); err != nil {
		t.Error(err)
	}
	for _, b := range []string{"", "25G343", "22D68"} {
		if _, err := db.Verify(t.Context(), b); !errors.Is(err, usernoted.ErrUnverifiedBuild) {
			t.Errorf("build %q: error = %v, want ErrUnverifiedBuild", b, err)
		}
	}
}

// layoutChanges are differences that must make a database read-only.
var layoutChanges = map[string]string{
	"column added":    `ALTER TABLE app ADD COLUMN new INTEGER`,
	"column renamed":  `ALTER TABLE snoozed RENAME COLUMN list TO items`,
	"table added":     `CREATE TABLE new (app_id INTEGER)`,
	"index added":     `CREATE INDEX new ON record (app_id)`,
	"view added":      `CREATE VIEW new AS SELECT app_id FROM app`,
	"trigger added":   `CREATE TRIGGER new AFTER DELETE ON record BEGIN DELETE FROM dbinfo; END`,
	"trigger removed": `DROP TRIGGER app_deleted`,
	"trigger changed": `DROP TRIGGER app_deleted;
		CREATE TRIGGER app_deleted AFTER DELETE ON app BEGIN DELETE FROM record WHERE app_id=old.app_id; END`,
	"newer version":            `UPDATE dbinfo SET value = '20' WHERE key = 'version'`,
	"newer compatible version": `UPDATE dbinfo SET value = '18' WHERE key = 'compatibleVersion'`,
	"no version":               `DELETE FROM dbinfo WHERE key = 'version'`,
	"version twice":            `INSERT INTO dbinfo VALUES ('version', '19')`,
	"version NULL":             `UPDATE dbinfo SET value = NULL WHERE key = 'version'`,
	"unknown dbinfo key":       `INSERT INTO dbinfo VALUES ('new', '1')`,
}

func TestVerifyRejectsOtherSchemas(t *testing.T) {
	t.Parallel()
	for name, change := range layoutChanges {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := newDB(t)
			db.exec(t, change)
			if v, err := open(t, db.path).Verify(t.Context(), build); v != nil || !errors.Is(err, usernoted.ErrLayout) {
				t.Errorf("Verify = %v, %v, want ErrLayout", v, err)
			}
		})
	}
}

func TestBackup(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	v := verify(t, db.path)
	b := backup(t, v)
	info, err := os.Stat(b.Path())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("backup mode is %v, want 0600", info.Mode().Perm())
	}
	if got, want := dump(t, openRaw(t, b.Path())), dump(t, db.writer); !slices.Equal(got, want) {
		t.Errorf("backup holds %q, want %q", got, want)
	}
}

func TestBackupKeepsExistingFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "backup.db")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := verify(t, newDB(t).path).Backup(t.Context(), path); !errors.Is(err, os.ErrExist) {
		t.Errorf("error = %v, want ErrExist", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("the existing file is gone: %v", err)
	}
}

func TestBackupFailureLeavesNoFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "backup.db")
	ctx, cancel := context.WithCancel(t.Context())
	v := verify(t, newDB(t).path)
	cancel()
	if _, err := v.Backup(ctx, path); err == nil {
		t.Error("Backup succeeded with a cancelled context")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a partial backup is left: %v", err)
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		apps   []usernoted.App
		counts usernoted.Counts
		left   func(row string) bool
	}{
		"app with rows in every table": {
			[]usernoted.App{gone},
			usernoted.Counts{App: 1, Record: 3, Requests: 1, Delivered: 1, Displayed: 1, Snoozed: 1, Categories: 1},
			func(row string) bool {
				return !slices.Contains([]string{
					"app [2 com.example.gone 4]",
					"record [11 2 [2] [187] <nil> <nil> <nil> <nil> <nil> <nil>]",
					"record [12 2 [3] [204] <nil> <nil> <nil> <nil> <nil> <nil>]",
					"record [13 2 [4] [221] <nil> <nil> <nil> <nil> <nil> <nil>]",
					"requests [2 [2]]", "delivered [2 [2]]", "displayed [2 [2]]",
					"snoozed [2 [2]]", "categories [2 [2]]",
				}, row)
			},
		},
		"two apps, one without a name": {
			[]usernoted.App{noName, silent},
			usernoted.Counts{App: 2, Delivered: 1},
			func(row string) bool {
				return !slices.Contains([]string{
					"app [3 com.example.silent <nil>]", "app [5 <nil> <nil>]", "delivered [3 [3]]",
				}, row)
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := newDB(t)
			var want []string
			before := dump(t, db.writer)
			for _, row := range before {
				if tt.left(row) {
					want = append(want, row)
				}
			}
			v := verify(t, db.path)
			b := backup(t, v)
			got, err := v.Delete(t.Context(), b, tt.apps)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.counts {
				t.Errorf("deleted %+v, want %+v", got, tt.counts)
			}
			if after := dump(t, db.writer); !slices.Equal(after, want) {
				t.Errorf("left %q, want %q", after, want)
			}
			if saved := dump(t, openRaw(t, b.Path())); !slices.Equal(saved, before) {
				t.Errorf("backup changed: %q", saved)
			}
			verify(t, db.path)
		})
	}
}

// TestDeleteRefuses checks that a refused deletion changes nothing, also when
// another app in the same call could have been deleted.
func TestDeleteRefuses(t *testing.T) {
	t.Parallel()
	type call struct {
		apps   []usernoted.App
		change string // made after Verify and Backup
		want   error  // nil: any error
	}
	renamed, recounted, unknown := gone, gone, gone
	renamed.Identifier = "com.example.other"
	recounted.Records = 2
	unknown.ID = 99
	tests := map[string]call{
		"nothing":          {},
		"unknown id":       {apps: []usernoted.App{silent, unknown}, want: usernoted.ErrChanged},
		"other identifier": {apps: []usernoted.App{silent, renamed}, want: usernoted.ErrChanged},
		"other records":    {apps: []usernoted.App{silent, recounted}, want: usernoted.ErrChanged},
		"same app twice":   {apps: []usernoted.App{silent, silent}},
		"new notification": {
			apps:   []usernoted.App{silent, gone},
			change: `INSERT INTO record (rec_id, app_id) VALUES (14, 2)`,
			want:   usernoted.ErrChanged,
		},
	}
	for name, change := range layoutChanges {
		tests["after Verify, "+name] = call{apps: []usernoted.App{silent}, change: change, want: usernoted.ErrLayout}
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := newDB(t)
			v := verify(t, db.path)
			b := backup(t, v)
			if tt.change != "" {
				db.exec(t, tt.change)
			}
			before := dump(t, db.writer)
			got, err := v.Delete(t.Context(), b, tt.apps)
			if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
			if got != (usernoted.Counts{}) {
				t.Errorf("reported deletions: %+v", got)
			}
			if after := dump(t, db.writer); !slices.Equal(after, before) {
				t.Errorf("database changed: %q, was %q", after, before)
			}
		})
	}
}

func TestDeleteNeedsItsOwnBackup(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	before := dump(t, db.writer)
	v := verify(t, db.path)
	for name, b := range map[string]*usernoted.Backup{
		"none":             nil,
		"another database": backup(t, verify(t, newDB(t).path)),
	} {
		if _, err := v.Delete(t.Context(), b, []usernoted.App{gone}); err == nil {
			t.Errorf("%s: Delete accepted it", name)
		}
	}
	if after := dump(t, db.writer); !slices.Equal(after, before) {
		t.Error("database changed")
	}
}

// TestDeleteWhileLocked checks that a writer that keeps its lock makes Delete
// give up, not wait for ever or write anyway.
func TestDeleteWhileLocked(t *testing.T) {
	t.Parallel()
	db := newDB(t)
	v := verify(t, db.path)
	b := backup(t, v)
	before := dump(t, db.writer)
	db.exec(t, "BEGIN IMMEDIATE")
	start := time.Now()
	if _, err := v.Delete(t.Context(), b, []usernoted.App{gone}); err == nil {
		t.Error("Delete succeeded under another writer's lock")
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("gave up after %v", d)
	}
	db.exec(t, "ROLLBACK")
	if after := dump(t, db.writer); !slices.Equal(after, before) {
		t.Error("database changed")
	}
}

// TestLive reads, and never writes, the database of the current user.
func TestLive(t *testing.T) {
	if os.Getenv("NOTIF_AUDIT_LIVE") != "1" {
		t.Skip("set NOTIF_AUDIT_LIVE=1 to read the live database")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	db := open(t, usernoted.DefaultPath(home))
	apps, err := db.Apps(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d apps", len(apps))
	if _, err := db.Verify(t.Context(), build); err != nil {
		t.Error(err)
	}
}
