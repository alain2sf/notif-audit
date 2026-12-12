package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/usernoted"
)

// copies returns the options for a pair of stores that may be changed, and a
// function that reads how many entries, database apps and backups there are.
func copies(t *testing.T) (args []string, count func() [3]int) {
	t.Helper()
	report := stores(t) // --ncprefs FILE --db FILE
	data, err := os.ReadFile(report[1])
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	prefs, backups := filepath.Join(dir, "prefs.plist"), filepath.Join(dir, "backups")
	if err := os.WriteFile(prefs, data, 0o600); err != nil {
		t.Fatal(err)
	}
	count = func() [3]int {
		t.Helper()
		doc, err := ncprefs.NewFile(prefs).Load(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		entries, err := doc.Entries()
		if err != nil {
			t.Fatal(err)
		}
		db, err := usernoted.Open(t.Context(), report[3])
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		apps, err := db.Apps(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		made, _ := filepath.Glob(filepath.Join(backups, "*Z"))
		return [3]int{len(entries), len(apps), len(made)}
	}
	return []string{"--ncprefs", prefs, "--db", report[3], "--backup-dir", backups}, count
}

// TestPruneAnswers checks what each way of answering changes. The stores hold
// 9 entries and 2 apps; 7 items are offered, and the first two have one entry
// each, or one app.
func TestPruneAnswers(t *testing.T) {
	t.Parallel()
	all := strings.Repeat("y\n", 7)
	tests := map[string]struct {
		input string
		want  [3]int
		says  string
	}{
		"all, confirmed":       {all + "yes\n", [3]int{4, 0, 1}, "To put them back"},
		"all, upper case":      {strings.ToUpper(all) + " YES \n", [3]int{4, 0, 1}, "To put them back"},
		"all, only y":          {all + "y\n", [3]int{9, 2, 0}, unchanged},
		"all, not confirmed":   {all + "no\n", [3]int{9, 2, 0}, unchanged},
		"all, end of input":    {all, [3]int{9, 2, 0}, unchanged},
		"default is no":        {strings.Repeat("\n", 7), [3]int{9, 2, 0}, "Nothing selected"},
		"end of input":         {"", [3]int{9, 2, 0}, "Nothing selected"},
		"one, then stop":       {"y\nq\nyes\n", [3]int{8, 2, 1}, "1 preferences entry."},
		"asks again if unsure": {"what\nyes\ny\nq\nyes\n", [3]int{8, 2, 1}, "1 preferences entry."},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args, count := copies(t)
			code, out, stderr := runWith(t, t.Context(), "25G342", strings.NewReader(tt.input), append(args, "--prune")...)
			if code != exitOK || stderr != "" || !strings.Contains(out, tt.says) {
				t.Errorf("exit %d, stderr %q, no %q in:\n%s", code, stderr, tt.says, out)
			}
			if got := count(); got != tt.want {
				t.Errorf("entries, apps, backups = %v, want %v:\n%s", got, tt.want, out)
			}
			if strings.ContainsAny(out, "\x1b\r") || strings.Contains(out, "secret-text") {
				t.Errorf("unsafe output: %q", out)
			}
		})
	}
}

func TestPruneReadOnly(t *testing.T) {
	t.Parallel()
	args, count := copies(t)
	code, _, stderr := runWith(t, t.Context(), "99A1", strings.NewReader(strings.Repeat("y\n", 9)+"yes\n"), append(args, "--prune")...)
	if code != exitError || !strings.Contains(stderr, "nothing may be changed") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
	if got := count(); got != [3]int{9, 2, 0} {
		t.Errorf("changed: %v", got)
	}
}

func TestUndoCommand(t *testing.T) {
	t.Parallel()
	args, count := copies(t)
	undo := append(args, "--undo")
	if code, _, stderr := runWith(t, t.Context(), "25G342", strings.NewReader("yes\n"), undo...); code != exitError || !strings.Contains(stderr, "no removal to undo") {
		t.Errorf("nothing to undo: exit %d, stderr %q", code, stderr)
	}
	runWith(t, t.Context(), "25G342", strings.NewReader(strings.Repeat("y\n", 7)+"yes\n"), append(args, "--prune")...)

	code, out, _ := runWith(t, t.Context(), "25G342", strings.NewReader("no\n"), undo...)
	if got := count(); code != exitOK || got != [3]int{4, 0, 1} || !strings.Contains(out, unchanged) {
		t.Errorf("refused: exit %d, %v:\n%s", code, got, out)
	}
	for _, want := range []string{"preferences entry  com.example.editor", "preferences entry  (no bundle id)",
		"/opt/example/bin/removed-tool of com.apple.finder", `evil\x1b[2J\nx, 0 stored notifications`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	code, out, _ = runWith(t, t.Context(), "25G342", strings.NewReader("yes\n"), undo...)
	if got := count(); code != exitOK || got != [3]int{9, 2, 2} || !strings.Contains(out, "The removal is undone.") {
		t.Errorf("confirmed: exit %d, %v:\n%s", code, got, out)
	}
}

// TestInterrupt checks that Ctrl-C works while a question waits for an answer.
func TestInterrupt(t *testing.T) {
	t.Parallel()
	args, count := copies(t)
	ctx, cancel := context.WithCancel(t.Context())
	stdin, keyboard := io.Pipe()
	t.Cleanup(func() { _ = keyboard.Close() })
	go func() {
		_, _ = keyboard.Write([]byte("y\n")) // returns once it is read, at the first question
		cancel()
	}()
	code, _, stderr := runWith(t, ctx, "25G342", stdin, append(args, "--prune")...)
	if code != exitError || !strings.Contains(stderr, "nothing was changed") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
	if got := count(); got != [3]int{9, 2, 0} {
		t.Errorf("changed: %v", got)
	}
}
