package ncprefs_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"howett.net/plist"

	"github.com/alain2sf/notif-audit/internal/ncprefs"
)

const (
	build      = "25G342"
	fixtureDir = "../../testdata/macos-26.7.3-25G342"

	// Positions in ncprefs-synthetic.plist.
	finder     = 0 // three sources: no path, a removed tool, a kept tool
	editor     = 1 // one source
	broken     = 2 // empty bundle id
	systemItem = 6 // no path, no src, no auth
	entryCount = 9
)

func fixture(t testing.TB) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fixtureDir, "ncprefs-synthetic.plist"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func mustParse(t testing.TB, data []byte) *ncprefs.Document {
	t.Helper()
	d, err := ncprefs.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func mustVerify(t testing.TB, d *ncprefs.Document) *ncprefs.Verified {
	t.Helper()
	v, err := ncprefs.Verify(build, d)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func mustEntries(t testing.TB, d *ncprefs.Document) []ncprefs.Entry {
	t.Helper()
	e, err := d.Entries()
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// copyOf decodes the fixture into raw values.
func copyOf(t testing.TB, root *map[string]any) {
	t.Helper()
	if _, err := plist.Unmarshal(fixture(t), root); err != nil {
		t.Fatal(err)
	}
}

// edited returns the fixture after a change to its raw values.
func edited(t testing.TB, edit func(root map[string]any)) *ncprefs.Document {
	t.Helper()
	var root map[string]any
	copyOf(t, &root)
	edit(root)
	data, err := plist.Marshal(root, plist.XMLFormat)
	if err != nil {
		t.Fatal(err)
	}
	return mustParse(t, data)
}

func app(root map[string]any, i int) map[string]any {
	return root["apps"].([]any)[i].(map[string]any)
}

func source(root map[string]any, i, j int) map[string]any {
	return app(root, i)["src"].([]any)[j].(map[string]any)
}

func TestParseRejects(t *testing.T) {
	t.Parallel()
	// 40 bytes with a valid header and a nonsense trailer.
	badTrailer := append([]byte("bplist00"), bytes.Repeat([]byte{0xff}, 32)...)
	tests := map[string][]byte{
		"empty":             nil,
		"text plist string": []byte("hello"),
		"text plist dict":   []byte("{ apps = (); }"),
		"top-level array":   []byte(`<plist version="1.0"><array/></plist>`),
		"truncated XML":     fixture(t)[:500],
		"bad trailer":       badTrailer,
		"too large":         make([]byte, 4<<20+1),
	}
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := ncprefs.Parse(data); err == nil {
				t.Error("Parse accepted it")
			}
		})
	}
}

func TestBinaryRoundTrip(t *testing.T) {
	t.Parallel()
	d := mustParse(t, fixture(t))
	data, err := d.Binary()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("bplist00")) {
		t.Errorf("not a binary property list: %q", data[:8])
	}
	if !d.Equal(mustParse(t, data)) {
		t.Error("the binary form does not equal the XML it came from")
	}
}

func TestEntries(t *testing.T) {
	t.Parallel()
	entries := mustEntries(t, mustParse(t, fixture(t)))
	if len(entries) != entryCount {
		t.Fatalf("%d entries, want %d", len(entries), entryCount)
	}
	for i, e := range entries {
		if e.Index != i {
			t.Errorf("entry %d has index %d", i, e.Index)
		}
	}
	want := []ncprefs.Source{
		{Index: 0},
		{Index: 1, Path: "/opt/example/bin/removed-tool"},
		{Index: 2, Path: "/opt/example/bin/kept-tool"},
	}
	if got := entries[finder]; got.BundleID != "com.apple.finder" || !slices.Equal(got.Sources, want) {
		t.Errorf("finder entry = %+v", got)
	}
	if got := entries[broken]; got.BundleID != "" || got.Path == "" {
		t.Errorf("broken entry = %+v", got)
	}
	if got := entries[systemItem]; got.Path != "" || got.Sources != nil {
		t.Errorf("system entry = %+v", got)
	}
}

func TestEntriesRejectsUnreadable(t *testing.T) {
	t.Parallel()
	tests := map[string]func(map[string]any){
		"no apps":             func(r map[string]any) { delete(r, "apps") },
		"apps not an array":   func(r map[string]any) { r["apps"] = "x" },
		"entry not a dict":    func(r map[string]any) { r["apps"].([]any)[0] = "x" },
		"no bundle-id":        func(r map[string]any) { delete(app(r, editor), "bundle-id") },
		"path not a string":   func(r map[string]any) { app(r, editor)["path"] = 1 },
		"src not an array":    func(r map[string]any) { app(r, editor)["src"] = "x" },
		"source not a dict":   func(r map[string]any) { app(r, editor)["src"] = []any{"x"} },
		"source path integer": func(r map[string]any) { source(r, editor, 0)["path"] = 1 },
	}
	for name, edit := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := edited(t, edit).Entries(); err == nil {
				t.Error("Entries accepted it")
			}
		})
	}
}

func TestVerifyAcceptsFixture(t *testing.T) {
	t.Parallel()
	mustVerify(t, mustParse(t, fixture(t)))
}

func TestVerifyUnknownBuild(t *testing.T) {
	t.Parallel()
	for _, b := range []string{"", "25G343", "25g342", "25G342 "} {
		if _, err := ncprefs.Verify(b, mustParse(t, fixture(t))); !errors.Is(err, ncprefs.ErrUnverifiedBuild) {
			t.Errorf("build %q: error = %v, want ErrUnverifiedBuild", b, err)
		}
	}
}

func TestVerifyRejectsOtherLayouts(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		edit func(map[string]any)
		want string
	}{
		"unknown top-level key": {func(r map[string]any) { r["new"] = 1 }, `unknown key "new"`},
		"missing top-level key": {func(r map[string]any) { delete(r, "sort_order") }, "missing key sort_order"},
		"other version":         {func(r map[string]any) { r["version"] = 2 }, "version is not the integer 1"},
		"version as string":     {func(r map[string]any) { r["version"] = "1" }, "version is not the integer 1"},
		"apps as dict":          {func(r map[string]any) { r["apps"] = map[string]any{} }, "apps is dictionary, want array"},
		"boolean as integer":    {func(r map[string]any) { r["summarize_previews"] = 1 }, "summarize_previews is integer, want boolean"},
		"entry as string":       {func(r map[string]any) { r["apps"].([]any)[1] = "x" }, "apps[1] is string, want dictionary"},
		"unknown entry key":     {func(r map[string]any) { app(r, 1)["new"] = 1 }, `unknown key apps[1]."new"`},
		"missing entry key":     {func(r map[string]any) { delete(app(r, 1), "flags") }, "missing key apps[1].flags"},
		"entry flags as string": {func(r map[string]any) { app(r, 1)["flags"] = "1" }, "apps[1].flags is string, want integer"},
		"entry flags as real":   {func(r map[string]any) { app(r, 1)["flags"] = 1.5 }, "apps[1].flags is float64, want integer"},
		"unknown source key":    {func(r map[string]any) { source(r, 0, 2)["new"] = 1 }, `unknown key apps[0].src[2]."new"`},
		"missing source uuid":   {func(r map[string]any) { delete(source(r, 0, 2), "uuid") }, "missing key apps[0].src[2].uuid"},
		"source req as string":  {func(r map[string]any) { source(r, 0, 2)["req"] = "x" }, "apps[0].src[2].req is string, want data"},
		"unknown push key":      {func(r map[string]any) { app(r, 3)["push"].(map[string]any)["new"] = 1 }, `unknown key apps[3].push."new"`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v, err := ncprefs.Verify(build, edited(t, tt.edit))
			var layoutErr *ncprefs.LayoutError
			if v != nil || !errors.As(err, &layoutErr) {
				t.Fatalf("Verify = %v, %v, want a LayoutError", v, err)
			}
			if !slices.Equal(layoutErr.Problems, []string{tt.want}) {
				t.Errorf("problems = %q, want only %q", layoutErr.Problems, tt.want)
			}
		})
	}
}

func TestVerifyErrorHidesValues(t *testing.T) {
	t.Parallel()
	d := edited(t, func(r map[string]any) { app(r, 1)["flags"] = "private-value" })
	if _, err := ncprefs.Verify(build, d); err == nil || strings.Contains(err.Error(), "private-value") {
		t.Errorf("error = %v", err)
	}
}

func TestLayoutErrorIsShort(t *testing.T) {
	t.Parallel()
	_, err := ncprefs.Verify(build, edited(t, func(r map[string]any) {
		for i := range entryCount {
			app(r, i)["new"] = 1
		}
	}))
	if err == nil || !strings.HasSuffix(err.Error(), `apps[2]."new"; and 6 more`) {
		t.Errorf("error = %v", err)
	}
}

func TestRemove(t *testing.T) {
	t.Parallel()
	// Each expectation is built from the raw fixture, not with Remove.
	dropApp := func(r map[string]any, i int) {
		apps := r["apps"].([]any)
		r["apps"] = slices.Delete(slices.Clone(apps), i, i+1)
	}
	tests := map[string]struct {
		sel  ncprefs.Selection
		want func(map[string]any)
	}{
		"entry": {
			ncprefs.Selection{Entries: []int{broken}},
			func(r map[string]any) { dropApp(r, broken) },
		},
		"source, entry kept": {
			ncprefs.Selection{Sources: []ncprefs.SourceRef{{Entry: finder, Source: 1}}},
			func(r map[string]any) {
				src := app(r, finder)["src"].([]any)
				app(r, finder)["src"] = []any{src[0], src[2]}
			},
		},
		"last source drops the src key": {
			ncprefs.Selection{Sources: []ncprefs.SourceRef{{Entry: editor, Source: 0}}},
			func(r map[string]any) { delete(app(r, editor), "src") },
		},
		"entries and sources together": {
			ncprefs.Selection{
				Entries: []int{broken, editor},
				Sources: []ncprefs.SourceRef{{Entry: finder, Source: 2}, {Entry: finder, Source: 0}},
			},
			func(r map[string]any) {
				app(r, finder)["src"] = []any{source(r, finder, 1)}
				dropApp(r, broken)
				dropApp(r, editor)
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			before := mustParse(t, fixture(t))
			after, err := mustVerify(t, before).Remove(tt.sel)
			if err != nil {
				t.Fatal(err)
			}
			if !after.Equal(edited(t, tt.want)) {
				t.Error("result is not the original minus the selection")
			}
			if !before.Equal(mustParse(t, fixture(t))) {
				t.Error("Remove changed the original document")
			}
			mustVerify(t, after)
			if _, err := after.Binary(); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestRemoveRejects(t *testing.T) {
	t.Parallel()
	tests := map[string]ncprefs.Selection{
		"nothing":                 {},
		"negative entry":          {Entries: []int{-1}},
		"entry out of range":      {Entries: []int{entryCount}},
		"entry twice":             {Entries: []int{1, 1}},
		"source of unknown entry": {Sources: []ncprefs.SourceRef{{Entry: entryCount}}},
		"negative source":         {Sources: []ncprefs.SourceRef{{Entry: finder, Source: -1}}},
		"source out of range":     {Sources: []ncprefs.SourceRef{{Entry: finder, Source: 3}}},
		"entry without sources":   {Sources: []ncprefs.SourceRef{{Entry: systemItem}}},
		"source twice":            {Sources: []ncprefs.SourceRef{{Entry: finder, Source: 1}, {Entry: finder, Source: 1}}},
		"entry and its source":    {Entries: []int{finder}, Sources: []ncprefs.SourceRef{{Entry: finder, Source: 1}}},
	}
	for name, sel := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v := mustVerify(t, mustParse(t, fixture(t)))
			if d, err := v.Remove(sel); err == nil || d != nil {
				t.Errorf("Remove = %v, %v, want an error", d, err)
			}
		})
	}
}

// TestRealCapture checks a real export, which is personal and not in git.
func TestRealCapture(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(fixtureDir, "com.apple.ncprefs.plist"))
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("no real capture on this machine")
	}
	if err != nil {
		t.Fatal(err)
	}
	checkReal(t, mustParse(t, data))
}

// TestLive reads, and never writes, the live domain of the current user.
func TestLive(t *testing.T) {
	if os.Getenv("NOTIF_AUDIT_LIVE") != "1" {
		t.Skip("set NOTIF_AUDIT_LIVE=1 to read the live domain")
	}
	d, err := ncprefs.Live().Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	checkReal(t, d)
}

func checkReal(t *testing.T, d *ncprefs.Document) {
	t.Helper()
	mustVerify(t, d)
	if _, err := d.Binary(); err != nil {
		t.Error(err)
	}
	t.Logf("%d entries", len(mustEntries(t, d)))
}

// FuzzParse checks that no input makes the package panic, and that a document
// that passes Verify can be reported on.
func FuzzParse(f *testing.F) {
	xml := fixture(f)
	binary, err := mustParse(f, xml).Binary()
	if err != nil {
		f.Fatal(err)
	}
	f.Add(xml)
	f.Add(binary)
	f.Add([]byte("{ apps = (); }"))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := ncprefs.Parse(data)
		if err != nil {
			return
		}
		_, _ = d.Binary()
		_, entriesErr := d.Entries()
		v, err := ncprefs.Verify(build, d)
		if err != nil {
			return
		}
		if entriesErr != nil {
			t.Fatalf("verified, but Entries fails: %v", entriesErr)
		}
		if len(mustEntries(t, d)) > 0 {
			if _, err := v.Remove(ncprefs.Selection{Entries: []int{0}}); err != nil {
				t.Fatal(err)
			}
		}
	})
}
