package ncprefs_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alain2sf/notif-audit/internal/ncprefs"
)

func remove(t *testing.T, v *ncprefs.Verified, sel ncprefs.Selection) *ncprefs.Document {
	t.Helper()
	d, err := v.Remove(sel)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestDomain uses the real "defaults" program on a domain in a temporary
// directory, never on the live one.
func TestDomain(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "it's a domain")
	if err := edited(t, func(r map[string]any) { r["sort_order"] = 5 }).Save(path + ".plist"); err != nil {
		t.Fatal(err)
	}
	domain := ncprefs.NewDomain(path)
	if domain.Name() != path {
		t.Errorf("name = %q", domain.Name())
	}

	// The new entries come from a document whose other keys differ, to show
	// that only the entries are written.
	after := remove(t, mustVerify(t, mustParse(t, fixture(t))), ncprefs.Selection{Entries: []int{broken}})
	if err := domain.Write(t.Context(), mustVerify(t, after)); err != nil {
		t.Fatal(err)
	}
	got, err := domain.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := edited(t, func(r map[string]any) {
		r["sort_order"] = 5
		r["apps"] = slices.Delete(r["apps"].([]any), broken, broken+1)
	})
	if !got.Equal(want) {
		t.Error("the domain does not hold the new entries and its own other keys")
	}
}

func TestFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "file.plist")
	if err := os.WriteFile(path, fixture(t), 0o640); err != nil { // #nosec G306 -- to see that it is kept
		t.Fatal(err)
	}
	file := ncprefs.NewFile(path)
	doc, err := file.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	after := remove(t, mustVerify(t, doc), ncprefs.Selection{Entries: []int{editor}})
	if err := file.Write(t.Context(), mustVerify(t, after)); err != nil {
		t.Fatal(err)
	}
	got, err := file.Load(t.Context())
	if err != nil || !got.Equal(after) {
		t.Errorf("the file does not hold what was written: %v", err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("mode %v, %v, want 0640", info.Mode(), err)
	}

	if _, err := ncprefs.NewFile(path + "-gone").Load(t.Context()); err == nil {
		t.Error("Load accepted a missing file")
	}
	if err := ncprefs.NewFile(path+"-gone").Write(t.Context(), mustVerify(t, after)); err == nil {
		t.Error("Write created a file")
	}
}

func TestRestoreCommand(t *testing.T) {
	t.Parallel()
	if got, want := ncprefs.Live().RestoreCommand("/a b/it's"), `defaults import 'com.apple.ncprefs' '/a b/it'\''s'`; got != want {
		t.Errorf("domain: %s, want %s", got, want)
	}
	if got, want := ncprefs.NewFile("/x").RestoreCommand("/y"), `cp '/y' '/x'`; got != want {
		t.Errorf("file: %s, want %s", got, want)
	}
}

func TestRestore(t *testing.T) {
	t.Parallel()
	sel := ncprefs.Selection{
		Entries: []int{editor, broken},
		Sources: []ncprefs.SourceRef{{Entry: finder, Source: 1}},
	}
	apps := func(r map[string]any) []any { return r["apps"].([]any) }
	// removed makes the change that Remove(sel) makes, on raw values.
	removed := func(r map[string]any) {
		src := app(r, finder)["src"].([]any)
		app(r, finder)["src"] = []any{src[0], src[2]}
		r["apps"] = slices.Concat(apps(r)[:editor], apps(r)[broken+1:])
	}
	tests := map[string]struct {
		later   func(map[string]any) // what happened after the removal
		want    func(map[string]any) // starting from the original
		skipped []string
	}{
		"nothing else changed": {
			later: func(map[string]any) {}, want: func(map[string]any) {},
		},
		"another setting changed": {
			later: func(r map[string]any) { r["sort_order"] = 7 },
			want:  func(r map[string]any) { r["sort_order"] = 7 },
		},
		"another entry changed": {
			later: func(r map[string]any) { app(r, 1)["flags"] = 99 },
			want: func(r map[string]any) {
				ed, br, gone := app(r, editor), app(r, broken), source(r, finder, 1)
				removed(r)
				app(r, 1)["flags"] = 99
				app(r, finder)["src"] = append(app(r, finder)["src"].([]any), gone)
				r["apps"] = append(apps(r), ed, br)
			},
		},
		"removed entry is back": {
			later: func(r map[string]any) {
				r["apps"] = append(apps(r), map[string]any{"bundle-id": "COM.example.editor", "content_visibility": 0, "flags": 1, "grouping": 0})
			},
			want: func(r map[string]any) {
				br, gone := app(r, broken), source(r, finder, 1)
				removed(r)
				app(r, finder)["src"] = append(app(r, finder)["src"].([]any), gone)
				r["apps"] = append(apps(r),
					map[string]any{"bundle-id": "COM.example.editor", "content_visibility": 0, "flags": 1, "grouping": 0}, br)
			},
			skipped: []string{"entry com.example.editor"},
		},
		"entry of the source is gone": {
			later: func(r map[string]any) { r["apps"] = apps(r)[1:] },
			want: func(r map[string]any) {
				ed, br := app(r, editor), app(r, broken)
				removed(r)
				r["apps"] = append(apps(r)[1:], ed, br)
			},
			skipped: []string{"source /opt/example/bin/removed-tool of com.apple.finder"},
		},
		"everything is there already": {
			later: func(r map[string]any) {
				var original map[string]any
				copyOf(t, &original)
				r["apps"] = original["apps"]
			},
			want: func(map[string]any) {},
			skipped: []string{"source /opt/example/bin/removed-tool of com.apple.finder",
				"entry com.example.editor", "entry (no bundle id)"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			earlier := mustVerify(t, mustParse(t, fixture(t)))
			now := edited(t, func(r map[string]any) { removed(r); tt.later(r) })
			got, skipped, err := mustVerify(t, now).Restore(earlier, sel)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(edited(t, tt.want)) {
				t.Error("wrong result")
			}
			if !slices.Equal(skipped, tt.skipped) {
				t.Errorf("skipped %q, want %q", skipped, tt.skipped)
			}
			mustVerify(t, got)
		})
	}
	t.Run("selection not in the earlier document", func(t *testing.T) {
		t.Parallel()
		v := mustVerify(t, mustParse(t, fixture(t)))
		if _, _, err := v.Restore(v, ncprefs.Selection{Entries: []int{entryCount}}); err == nil || !strings.Contains(err.Error(), "no entry") {
			t.Errorf("error = %v", err)
		}
	})
}
