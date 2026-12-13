package locate_test

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"testing"

	"github.com/alain2sf/notif-audit/internal/locate"
)

// TestIcons uses the real program: it only reads icons.
func TestIcons(t *testing.T) {
	t.Parallel()
	l := locate.New(locate.Exec, t.TempDir())
	icons, err := l.Icons(t.Context(), []string{"/System/Library/CoreServices/Finder.app", "/nowhere/it's \"gone\".app"})
	if err != nil {
		t.Fatal(err)
	}
	if len(icons) != 2 {
		t.Fatalf("%d icons, want 2", len(icons))
	}
	for i, data := range icons {
		if c, err := png.DecodeConfig(bytes.NewReader(data)); err != nil || c.Width != 64 || c.Height != 64 {
			t.Errorf("icon %d: %+v, %v, want a 64 × 64 PNG", i, c, err)
		}
	}
	if icons, err := l.Icons(t.Context(), nil); icons != nil || err != nil {
		t.Errorf("no paths: %v, %v", icons, err)
	}
}

func TestIconsBadAnswer(t *testing.T) {
	t.Parallel()
	for out, fail := range map[string]error{"": nil, "[]": nil, `["%"]`: nil, `["AA=="]`: errors.New("no")} {
		run := func(context.Context, []byte, string, ...string) ([]byte, error) { return []byte(out), fail }
		if icons, err := locate.New(run, "").Icons(t.Context(), []string{"/x"}); err == nil {
			t.Errorf("%q: accepted as %v", out, icons)
		}
	}
}
