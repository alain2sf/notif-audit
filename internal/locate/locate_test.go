package locate_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alain2sf/notif-audit/internal/locate"
)

const finderID = "com.apple.finder"

func mkdir(t *testing.T, elem ...string) string {
	t.Helper()
	path := filepath.Join(elem...)
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestCheckPath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	app := mkdir(t, dir, "Exists.app")
	file := filepath.Join(dir, "tool")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	symlink(t, app, filepath.Join(dir, "good-link"))
	symlink(t, "/Volumes/notif-audit-test/Apps", filepath.Join(dir, "broken-link"))
	closed := mkdir(t, dir, "closed")
	mkdir(t, closed, "Inside.app")
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })

	tests := map[string]struct {
		path string
		want locate.State
	}{
		"bundle":                     {app, locate.Present},
		"file":                       {file, locate.Present},
		"through a link":             {filepath.Join(dir, "good-link"), locate.Present},
		"gone":                       {filepath.Join(dir, "Gone.app"), locate.Missing},
		"gone with its parents":      {filepath.Join(dir, "a/b/Gone.app"), locate.Missing},
		"gone behind a good link":    {filepath.Join(dir, "good-link/Gone.app"), locate.Missing},
		"below a file":               {filepath.Join(file, "Gone.app"), locate.Missing},
		"broken link":                {filepath.Join(dir, "broken-link"), locate.Unknown},
		"behind a broken link":       {filepath.Join(dir, "broken-link/Gone.app"), locate.Unknown},
		"disk not connected":         {"/Volumes/notif-audit-test/Gone.app", locate.Unknown},
		"disk not connected, dots":   {"/Volumes/x/../notif-audit-test/Gone.app", locate.Unknown},
		"in a closed directory":      {filepath.Join(closed, "Inside.app"), locate.Unknown},
		"gone in a closed directory": {filepath.Join(closed, "Gone.app"), locate.Unknown},
		"relative":                   {"Gone.app", locate.Unknown},
		"empty":                      {"", locate.Unknown},
		"NUL byte":                   {"/Applications/a\x00b", locate.Unknown},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := locate.CheckPath(tt.path); got != tt.want {
				t.Errorf("CheckPath(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

// services is a fake of the two programs. Each map is bundle id → paths.
type services struct {
	launchServices map[string][]string
	spotlight      map[string][]string
	spotlightErr   error
	queries        []string // ids that Spotlight was asked for
}

func (s *services) run(_ context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	if name == "/usr/bin/osascript" {
		var ids []string
		if err := json.Unmarshal(stdin, &ids); err != nil {
			return nil, err
		}
		found := make([][]string, len(ids))
		for i, id := range ids {
			found[i] = append([]string{}, s.launchServices[id]...)
		}
		return json.Marshal(found)
	}
	query := args[len(args)-1]
	id := strings.TrimSuffix(strings.TrimPrefix(query, "kMDItemCFBundleIdentifier == '"), "'c")
	s.queries = append(s.queries, id)
	var out strings.Builder
	for _, p := range s.spotlight[id] {
		out.WriteString(p + "\x00")
	}
	return []byte(out.String()), s.spotlightErr
}

func TestApps(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	finder := mkdir(t, dir, "Finder.app")
	one, two := mkdir(t, dir, "One.app"), mkdir(t, dir, "Two\nlines.app")
	gone := filepath.Join(dir, "Gone.app")
	const unplugged = "/Volumes/notif-audit-test/App.app"

	s := &services{
		launchServices: map[string][]string{
			finderID:     {finder},
			"known":      {one, gone, two},
			"stale":      {gone},
			"unplugged":  {unplugged},
			"it's 'odd'": nil,
		},
		spotlight: map[string][]string{
			finderID:         {finder},
			"spotlight-only": {two},
		},
	}
	ids := []string{"known", "known", "stale", "unplugged", "spotlight-only", "nowhere", "it's 'odd'", ""}
	res, err := locate.New(s.run, t.TempDir()).Apps(t.Context(), ids)
	if err != nil || res.SpotlightErr != nil {
		t.Fatal(err, res.SpotlightErr)
	}
	if len(res.ByID) != 7 {
		t.Errorf("%d results, want 7", len(res.ByID))
	}
	want := map[string]locate.State{
		"known":          locate.Present,
		"stale":          locate.Missing,
		"unplugged":      locate.Unknown,
		"spotlight-only": locate.Present,
		"nowhere":        locate.Missing,
		"it's 'odd'":     locate.Unknown, // Spotlight cannot be asked safely
		"":               locate.Unknown,
	}
	for id, state := range want {
		if got := res.ByID[id].State(); got != state {
			t.Errorf("%q is %v, want %v", id, got, state)
		}
	}
	if got := res.ByID["known"].LaunchServices.Paths; !slices.Equal(got, []string{one, two}) {
		t.Errorf("paths of known = %q", got)
	}
	if want := []string{finderID, "stale", "unplugged", "spotlight-only", "nowhere"}; !slices.Equal(s.queries, want) {
		t.Errorf("Spotlight was asked for %q, want %q", s.queries, want)
	}
}

// TestAppsBrokenSpotlight checks that a Spotlight that cannot answer never
// makes an application Missing.
func TestAppsBrokenSpotlight(t *testing.T) {
	t.Parallel()
	finder := mkdir(t, t.TempDir(), "Finder.app")
	tests := map[string]*services{
		"fails":            {spotlight: map[string][]string{finderID: {finder}}, spotlightErr: errors.New("no")},
		"finds nothing":    {},
		"only stale paths": {spotlight: map[string][]string{finderID: {finder + "-gone"}}},
	}
	for name, s := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s.launchServices = map[string][]string{finderID: {finder}}
			res, err := locate.New(s.run, t.TempDir()).Apps(t.Context(), []string{"nowhere"})
			if err != nil {
				t.Fatal(err)
			}
			if res.SpotlightErr == nil {
				t.Error("SpotlightErr is nil")
			}
			if got := res.ByID["nowhere"].State(); got != locate.Unknown {
				t.Errorf("state is %v, want unknown", got)
			}
		})
	}
}

func TestAppsBrokenLaunchServices(t *testing.T) {
	t.Parallel()
	finder := mkdir(t, t.TempDir(), "Finder.app")
	tests := map[string]struct {
		out string
		err error
	}{
		"fails":             {"", errors.New("no")},
		"no output":         {"", nil},
		"not JSON":          {"undefined", nil},
		"too few answers":   {`[["` + finder + `"]]`, nil},
		"null answer":       {`[["` + finder + `"],null]`, nil},
		"Finder not found":  {`[[],[]]`, nil},
		"Finder path stale": {`[["` + finder + `-gone"],[]]`, nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run := func(context.Context, []byte, string, ...string) ([]byte, error) { return []byte(tt.out), tt.err }
			if res, err := locate.New(run, t.TempDir()).Apps(t.Context(), []string{"x"}); err == nil || res.ByID != nil {
				t.Errorf("Apps = %+v, %v, want an error", res, err)
			}
		})
	}
}

func TestAppsCancelled(t *testing.T) {
	t.Parallel()
	finder := mkdir(t, t.TempDir(), "Finder.app")
	s := &services{launchServices: map[string][]string{finderID: {finder}}}
	ctx, cancel := context.WithCancel(t.Context())
	run := func(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
		if name == "/usr/bin/mdfind" {
			cancel()
			return nil, ctx.Err()
		}
		return s.run(ctx, stdin, name, args...)
	}
	if res, err := locate.New(run, t.TempDir()).Apps(ctx, []string{"x"}); !errors.Is(err, context.Canceled) || res.ByID != nil {
		t.Errorf("Apps = %+v, %v, want context.Canceled", res, err)
	}
}

// TestAppsOnPhone checks the placeholders that macOS keeps for iPhone apps.
func TestAppsOnPhone(t *testing.T) {
	t.Parallel()
	finder := mkdir(t, t.TempDir(), "Finder.app")
	found := map[string][]string{finderID: {finder}}
	s := &services{launchServices: found, spotlight: found}
	home := t.TempDir()
	containers := mkdir(t, home, "Library/Daemon Containers")
	mkdir(t, containers, "0000-other/Data")
	placeholders := mkdir(t, containers, "1111/Data/Library/Caches/Placeholders-v6.noindex")
	for _, name := range []string{"com.example.Phone-1.2", "com.example.Phone-1.3", "com.example.two-words-4.0", ".DS_Store"} {
		mkdir(t, placeholders, name)
	}
	ids := []string{"com.example.phone", "com.example.two", "com.example.two-words", "com.example", "com.example.phone-1"}
	want := []locate.State{locate.Present, locate.Missing, locate.Present, locate.Missing, locate.Missing}

	res, err := locate.New(s.run, home).Apps(t.Context(), ids)
	if err != nil || res.PhoneErr != nil {
		t.Fatal(err, res.PhoneErr)
	}
	for i, id := range ids {
		if got := res.ByID[id]; got.State() != want[i] || got.OnMac() {
			t.Errorf("%s = %+v, want %v and not on the Mac", id, got, want[i])
		}
	}

	if err := os.Chmod(placeholders, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(placeholders, 0o700) })
	res, err = locate.New(s.run, home).Apps(t.Context(), []string{"nowhere"})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.ByID["nowhere"].State(); res.PhoneErr == nil || got != locate.Unknown {
		t.Errorf("unreadable placeholders: state %v, error %v, want unknown and an error", got, res.PhoneErr)
	}
}

// infoPlist returns an XML property list with these keys and string values.
func infoPlist(pairs ...string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>`)
	for i := 0; i < len(pairs); i += 2 {
		b.WriteString("<key>" + pairs[i] + "</key><string>" + pairs[i+1] + "</string>")
	}
	b.WriteString("</dict></plist>")
	return b.String()
}

// phoneHome makes a home directory with the placeholder of com.example.phone.
// The bundle or the Info.plist is left out if empty.
func phoneHome(t *testing.T, bundle, info string) string {
	t.Helper()
	home := t.TempDir()
	dir := mkdir(t, home, "Library/Daemon Containers/1111/Data/Library/Caches/Placeholders-v6.noindex/com.example.Phone-1.2", bundle)
	if info != "" {
		if err := os.WriteFile(filepath.Join(dir, "Info.plist"), []byte(info), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

// TestPhoneName checks the name of an iPhone app. Without a usable one, the
// app must still be found.
func TestPhoneName(t *testing.T) {
	t.Parallel()
	finder := mkdir(t, t.TempDir(), "Finder.app")
	found := map[string][]string{finderID: {finder}}
	tests := map[string]struct{ bundle, info, want string }{
		"display name":     {"Internal.app", infoPlist("CFBundleDisplayName", "Example Cam", "CFBundleName", "ExCam"), "Example Cam"},
		"only bundle name": {"Internal.app", infoPlist("CFBundleName", "ExCam"), "ExCam"},
		"blank name":       {"Internal.app", infoPlist("CFBundleDisplayName", "  "), "Internal"},
		"no name":          {"Internal.app", infoPlist(), "Internal"},
		"no Info.plist":    {"Internal.app", "", "Internal"},
		"damaged":          {"Internal.app", "bplist00 and nonsense", "Internal"},
		"too large":        {"Internal.app", infoPlist("CFBundleName", strings.Repeat("x", 1<<20)), "Internal"},
		"no bundle":        {"", "", ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := &services{launchServices: found, spotlight: found} // it records its calls, so one for each test
			res, err := locate.New(s.run, phoneHome(t, tt.bundle, tt.info)).Apps(t.Context(), []string{"com.example.phone"})
			if err != nil || res.PhoneErr != nil {
				t.Fatal(err, res.PhoneErr)
			}
			got := res.ByID["com.example.phone"]
			if got.PhoneName != tt.want || got.Phone.State != locate.Present {
				t.Errorf("name %q, state %v, want %q and present", got.PhoneName, got.Phone.State, tt.want)
			}
		})
	}
}

// FuzzPhoneName checks that no Info.plist can hide an iPhone app or leave it
// without a name.
func FuzzPhoneName(f *testing.F) {
	f.Add([]byte(infoPlist("CFBundleDisplayName", "Example Cam")))
	f.Add([]byte("bplist00"))
	finder := filepath.Join(f.TempDir(), "Finder.app")
	if err := os.Mkdir(finder, 0o700); err != nil {
		f.Fatal(err)
	}
	found := map[string][]string{finderID: {finder}}
	f.Fuzz(func(t *testing.T, info []byte) {
		s := &services{launchServices: found, spotlight: found}
		res, err := locate.New(s.run, phoneHome(t, "Internal.app", string(info))).Apps(t.Context(), []string{"com.example.phone"})
		if err != nil || res.PhoneErr != nil {
			t.Fatal(err, res.PhoneErr)
		}
		if got := res.ByID["com.example.phone"]; got.PhoneName == "" || got.Phone.State != locate.Present {
			t.Errorf("name %q, state %v", got.PhoneName, got.Phone.State)
		}
	})
}

// TestLive asks the real services. It changes nothing.
func TestLive(t *testing.T) {
	if os.Getenv("NOTIF_AUDIT_LIVE") != "1" {
		t.Skip("set NOTIF_AUDIT_LIVE=1 to ask the real services")
	}
	const nowhere = "com.example.notif-audit.nowhere"
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	res, err := locate.New(locate.Exec, home).Apps(t.Context(), []string{"COM.APPLE.Terminal", nowhere, "it's \"odd\" é\n"})
	if err != nil || res.SpotlightErr != nil || res.PhoneErr != nil {
		t.Fatal(err, res.SpotlightErr, res.PhoneErr)
	}
	if got := res.ByID["COM.APPLE.Terminal"]; got.State() != locate.Present {
		t.Errorf("Terminal = %+v", got)
	}
	if got := res.ByID[nowhere]; got.State() != locate.Missing {
		t.Errorf("unused id = %+v", got)
	}
}
