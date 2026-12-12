package usernoted_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/alain2sf/notif-audit/internal/usernoted"
)

// removeAndReopen deletes apps, and returns what a restore needs.
func removeAndReopen(t *testing.T, db testDB, apps ...usernoted.App) (now, saved *usernoted.Verified) {
	t.Helper()
	now = verify(t, db.path)
	b := backup(t, now)
	if _, err := now.Delete(t.Context(), b, apps); err != nil {
		t.Fatal(err)
	}
	return now, verify(t, b.Path())
}

func TestRestore(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		later   string // SQL run after the removal
		skipped []usernoted.App
		counts  usernoted.Counts
	}{
		"nothing else changed": {
			counts: usernoted.Counts{App: 3, Record: 3, Requests: 1, Delivered: 2, Displayed: 1, Snoozed: 1, Categories: 1},
		},
		"newer rows are kept": {
			later:  `INSERT INTO app VALUES (50, 'com.example.new', NULL); INSERT INTO record (rec_id, app_id) VALUES (90, 50), (91, 1)`,
			counts: usernoted.Counts{App: 3, Record: 3, Requests: 1, Delivered: 2, Displayed: 1, Snoozed: 1, Categories: 1},
		},
		"an app registered again": {
			later:   `INSERT INTO app VALUES (51, 'COM.example.gone', NULL)`,
			skipped: []usernoted.App{gone},
			counts:  usernoted.Counts{App: 2, Delivered: 1},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := newDB(t)
			original := dump(t, db.writer)
			now, saved := removeAndReopen(t, db, gone, silent, noName)
			if tt.later != "" {
				db.exec(t, tt.later)
			}
			before := dump(t, db.writer)
			counts, skipped, err := now.Restore(t.Context(), backup(t, now), saved, []usernoted.App{gone, silent, noName})
			if err != nil {
				t.Fatal(err)
			}
			if counts != tt.counts || !slices.Equal(skipped, tt.skipped) {
				t.Errorf("added %+v, skipped %+v, want %+v and %+v", counts, skipped, tt.counts, tt.skipped)
			}
			after := dump(t, db.writer)
			for _, row := range before {
				if !slices.Contains(after, row) {
					t.Errorf("row lost: %s", row)
				}
			}
			if tt.skipped == nil {
				for _, row := range original {
					if !slices.Contains(after, row) {
						t.Errorf("row not restored: %s", row)
					}
				}
			}
			if tt.later == "" && !slices.Equal(after, original) {
				t.Errorf("not as it was: %q, want %q", after, original)
			}
		})
	}
}

func TestRestoreRefuses(t *testing.T) {
	t.Parallel()
	other := gone
	other.Records = 9
	unknown := usernoted.App{ID: 77, Identifier: "com.example.unknown"}
	tests := map[string]struct {
		later string
		apps  []usernoted.App
		want  error // nil: any error
	}{
		"app id reused":        {`INSERT INTO app VALUES (2, 'com.example.new', NULL)`, []usernoted.App{silent, gone}, usernoted.ErrConflict},
		"app id in a table":    {`INSERT INTO snoozed VALUES (2, x'01')`, []usernoted.App{silent, gone}, usernoted.ErrConflict},
		"record id reused":     {`INSERT INTO record (rec_id, app_id) VALUES (12, 1)`, []usernoted.App{silent, gone}, usernoted.ErrConflict},
		"not as in the backup": {"", []usernoted.App{silent, other}, nil},
		"not in the backup":    {"", []usernoted.App{silent, unknown}, nil},
		"schema changed":       {`DROP TRIGGER app_deleted`, []usernoted.App{silent}, usernoted.ErrLayout},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := newDB(t)
			now, saved := removeAndReopen(t, db, gone, silent)
			b := backup(t, now)
			if tt.later != "" {
				db.exec(t, tt.later)
			}
			before := dump(t, db.writer)
			_, _, err := now.Restore(t.Context(), b, saved, tt.apps)
			if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
			if after := dump(t, db.writer); !slices.Equal(after, before) {
				t.Errorf("database changed: %q, was %q", after, before)
			}
		})
	}
	t.Run("no fresh backup", func(t *testing.T) {
		t.Parallel()
		now, saved := removeAndReopen(t, newDB(t), gone)
		if _, _, err := now.Restore(t.Context(), nil, saved, []usernoted.App{gone}); err == nil {
			t.Error("Restore accepted it")
		}
	})
}
