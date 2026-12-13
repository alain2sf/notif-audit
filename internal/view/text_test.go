package view_test

import (
	"testing"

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
