package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/alain2sf/notif-audit/internal/locate"
)

const fixtureDir = "../../testdata/macos-26.7.3-25G342"

// nothing finds no application at all.
type nothing struct{}

func (nothing) Apps(_ context.Context, ids []string) (locate.Results, error) {
	res := locate.Results{ByID: map[string]locate.Result{}}
	missing := locate.Check{State: locate.Missing}
	for _, id := range ids {
		res.ByID[id] = locate.Result{LaunchServices: missing, Spotlight: missing, Phone: missing}
	}
	return res, nil
}

// run runs the command as on a Mac with this build, and returns what it prints.
func run(t *testing.T, build string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return runWith(t, t.Context(), build, nil, args...)
}

// runWith runs the command with this input, on a terminal if it is not nil.
func runWith(t *testing.T, ctx context.Context, build string, stdin io.Reader, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	p := program{
		build: func(context.Context) (string, error) {
			if build == "" {
				return "", errors.New("no build")
			}
			return build, nil
		},
		home:        t.TempDir(), // never the real one
		locator:     nothing{},
		restart:     func(context.Context) error { t.Error("restart of the live services"); return nil },
		stdin:       stdin,
		interactive: stdin != nil,
		stdout:      &out,
		stderr:      &errOut,
	}
	code = p.run(ctx, args)
	return code, out.String(), errOut.String()
}

func stores(t *testing.T) []string {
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
	for _, s := range []string{string(schema), `
		INSERT INTO dbinfo VALUES ('compatibleVersion', '17'), ('version', '19');
		INSERT INTO app (app_id, identifier) VALUES (1, 'com.example.editor'), (2, 'evil' || char(27) || '[2J' || char(10) || 'x');
		INSERT INTO record (app_id, data) VALUES (1, 'secret-text'), (1, 'secret-text')`} {
		if _, err := conn.ExecContext(t.Context(), s); err != nil {
			t.Fatal(err)
		}
	}
	return []string{"--ncprefs", filepath.Join(fixtureDir, "ncprefs-synthetic.plist"), "--db", path}
}

func TestArguments(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args           []string
		code           int
		stdout, stderr string
	}{
		"help":           {[]string{"--help"}, exitOK, "Usage: notif-audit", ""},
		"version":        {[]string{"--version"}, exitOK, "notif-audit " + Version, ""},
		"unknown option": {[]string{"--force"}, exitUsage, "", "not defined"},
		"both changes":   {[]string{"--prune", "--undo"}, exitUsage, "", "exclude each other"},
		"prune as JSON":  {[]string{"--prune", "--json"}, exitUsage, "", "for the report only"},
		"one live store": {[]string{"--prune", "--db", "x", "--backup-dir", "y"}, exitUsage, "", "never one copy and one live store"},
		"no backup dir":  {[]string{"--undo", "--db", "x", "--ncprefs", "y"}, exitUsage, "", "needs --backup-dir"},
		"no terminal":    {[]string{"--prune"}, exitError, "", "need a terminal"},
		"extra argument": {[]string{"x\x1b"}, exitUsage, "", `unexpected argument`},
		"missing value":  {[]string{"--db"}, exitUsage, "", "needs an argument"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			code, stdout, stderr := run(t, "25G342", tt.args...)
			if code != tt.code || !strings.Contains(stdout, tt.stdout) || !strings.Contains(stderr, tt.stderr) {
				t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if (stdout == "") == (stderr == "") {
				t.Errorf("want output on one stream only: stdout %q, stderr %q", stdout, stderr)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	t.Parallel()
	if code, _, stderr := run(t, "", stores(t)...); code != exitError || !strings.Contains(stderr, "no build") {
		t.Errorf("unknown build: exit %d, stderr %q", code, stderr)
	}
	none := filepath.Join(t.TempDir(), "none")
	if code, stdout, _ := run(t, "25G342", "--ncprefs", none, "--db", none); code != exitError || stdout != "" {
		t.Errorf("no readable store: exit %d, stdout %q", code, stdout)
	}
}

func TestText(t *testing.T) {
	t.Parallel()
	args := stores(t)
	code, out, stderr := run(t, "25G342", args...)
	if code != exitOK || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	for _, want := range []string{
		"Example Editor (com.example.editor)",
		"Removal would delete: 1 preferences entry, 1 database app, 2 stored notifications.",
		"this no longer exists: /opt/example/bin/removed-tool, /opt/example/bin/kept-tool.",
		"Removal would delete: 2 sources.",
		"Example Broken (no bundle id)",
		`evil\x1b[2J\nx`,
		"Formats verified for macOS build 25G342.",
		"Nothing was changed.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"\x1b", "secret-text", "_WEB_CENTER_", "Read-only"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("%q in:\n%s", unwanted, out)
		}
	}

	_, all, _ := run(t, "25G342", append(args, "--all")...)
	if !strings.Contains(all, "_WEB_CENTER_:web.com.example") {
		t.Errorf("--all leaves out system entries:\n%s", all)
	}
	_, other, _ := run(t, "99A1", args...)
	if !strings.Contains(other, "Read-only: ") || strings.Contains(other, "Formats verified") {
		t.Errorf("unverified build is not reported as read-only:\n%s", other)
	}
	_, noDB, _ := run(t, "25G342", args[0], args[1], "--db", args[3]+"-gone")
	if !strings.Contains(noDB, "Full Disk Access") || !strings.Contains(noDB, "Read-only: the database could not be read") {
		t.Errorf("unreadable database is not explained:\n%s", noDB)
	}
}

func TestJSON(t *testing.T) {
	t.Parallel()
	code, out, stderr := run(t, "25G342", append(stores(t), "--json")...)
	if code != exitOK || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if strings.Contains(out, "null") || strings.Contains(out, "secret-text") {
		t.Errorf("null or notification contents in:\n%s", out)
	}
	var report jsonReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if report.Format != jsonFormat || report.MacOSBuild != "25G342" || len(report.ReadOnly) != 0 ||
		report.Preferences.Count != 9 || report.Database.Count != 2 || len(report.Items) != 10 {
		t.Errorf("report = %+v", report)
	}
	for _, item := range report.Items {
		if item.BundleID != "com.example.editor" {
			continue
		}
		rm := item.Removal
		if item.Status != "missing" || rm == nil || rm.Notifications != 2 || len(rm.Entries) != 1 || len(rm.Apps) != 1 || rm.Apps[0] != 1 {
			t.Errorf("editor = %+v, removal %+v", item, rm)
		}
		return
	}
	t.Error("com.example.editor is not in the report")
}

func TestPrintable(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"Exämple 通知 (1) 'q'": "Exämple 通知 (1) 'q'",
		"a\x1b[31mb":         `a\x1b[31mb`,
		"a\r\nb\tc":          `a\r\nb\tc`,
		"a\u202eb":           `a\u202eb`, // right-to-left override
		"a\xffb":             `a` + "�" + `b`,
	}
	for in, want := range tests {
		if got := printable(in); got != want {
			t.Errorf("printable(%q) = %q, want %q", in, got, want)
		}
	}
}
