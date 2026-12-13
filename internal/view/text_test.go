package view_test

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/alain2sf/notif-audit/internal/view"
)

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
		if got := view.Printable(in); got != want {
			t.Errorf("view.Printable(%q) = %q, want %q", in, got, want)
		}
	}
}

// FuzzPrintable checks that nothing that could control a terminal gets
// through, and that ordinary text stays as it is.
func FuzzPrintable(f *testing.F) {
	for _, s := range []string{"Exämple 通知", "a\x1b[31mb", "a\u202eb", "a\xffb", "\u009b31m", ""} {
		f.Add(s)
	}
	special := func(r rune) bool { return !unicode.IsPrint(r) }
	f.Fuzz(func(t *testing.T, in string) {
		got := view.Printable(in)
		if !utf8.ValidString(got) || strings.ContainsFunc(got, special) {
			t.Errorf("view.Printable(%q) = %q, which is not safe to print", in, got)
		}
		if utf8.ValidString(in) && !strings.ContainsFunc(in, special) && got != in {
			t.Errorf("view.Printable(%q) = %q, want it unchanged", in, got)
		}
	})
}
