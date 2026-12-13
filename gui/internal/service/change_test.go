package service_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alain2sf/notif-audit/gui/internal/service"
	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/prune"
	"github.com/alain2sf/notif-audit/internal/usernoted"
)

func mustScan(t *testing.T, s *service.Service) *service.Scan {
	t.Helper()
	scan, err := s.Scan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return scan
}

// removable returns the keys of everything that can be removed.
func removable(scan *service.Scan) []string {
	keys := []string{}
	for _, item := range scan.Items {
		if len(item.Deletes) > 0 {
			keys = append(keys, item.Key)
		}
	}
	return keys
}

func mustReview(t *testing.T, s *service.Service) *service.Review {
	t.Helper()
	scan := mustScan(t, s)
	r, err := s.Review(scan.ID, removable(scan))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// contents reads what both stores hold.
func contents(t *testing.T, stores prune.Stores) (*ncprefs.Document, []usernoted.App) {
	t.Helper()
	doc, err := ncprefs.NewFile(stores.Preferences).Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	db, err := usernoted.Open(t.Context(), stores.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	apps, err := db.Apps(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return doc, apps
}

func TestReviewApplyUndo(t *testing.T) {
	t.Parallel()
	s, stores, steps := newServiceWithSteps(t, "25G342")
	doc, apps := contents(t, stores)
	if last, err := s.LastRemoval(); last != nil || err != nil {
		t.Errorf("before a removal: %+v, %v, want nothing", last, err)
	}

	r := mustReview(t, s)
	want := []string{"5 preferences entries", "2 sources", "2 database apps", "1 stored notification"}
	if !slices.Equal(r.Total, want) || r.Restarts || r.Backups != stores.BackupDir {
		t.Errorf("review = %+v, want total %q", r, want)
	}
	if nowDoc, nowApps := contents(t, stores); !nowDoc.Equal(doc) || !slices.Equal(nowApps, apps) {
		t.Error("a review changed the stores")
	}
	out, err := s.Apply(t.Context(), r.ID)
	if err != nil || out.Error != "" || out.CheckError != "" || len(out.Notes) != 0 || out.Backup == "" {
		t.Fatalf("apply = %+v, %v", out, err)
	}
	if got := *steps; !slices.Equal(got, []string{"check", "backup", "preferences", "database"}) {
		t.Errorf("steps = %q", got)
	}
	if scan := mustScan(t, s); len(removable(scan)) != 0 || scan.Preferences.Count != 4 || scan.Database.Count != 1 {
		t.Errorf("after the removal: %+v", scan)
	}

	last, err := s.LastRemoval()
	if err != nil || last == nil || len(last.Parts) != 9 || last.Interrupted {
		t.Fatalf("last removal = %+v, %v", last, err)
	}
	out, err = s.Undo(t.Context(), last.ID)
	if err != nil || out.Error != "" || len(out.Notes) != 0 {
		t.Fatalf("undo = %+v, %v", out, err)
	}
	if nowDoc, nowApps := contents(t, stores); !nowDoc.Equal(doc) || !slices.Equal(nowApps, apps) {
		t.Error("the undo did not restore the stores")
	}
	if last, err := s.LastRemoval(); last != nil || err != nil {
		t.Errorf("after the undo: %+v, %v, want nothing", last, err)
	}
}

// TestRefused checks that the interface cannot change anything without a valid
// review of the current list.
func TestRefused(t *testing.T) {
	t.Parallel()
	s, stores := newService(t, "25G342")
	doc, apps := contents(t, stores)
	if _, err := s.Review(0, []string{"0"}); !errors.Is(err, service.ErrOldScan) {
		t.Errorf("review without a scan: %v", err)
	}
	if _, err := s.Apply(t.Context(), 0); !errors.Is(err, service.ErrOldReview) {
		t.Errorf("apply without a review: %v", err)
	}
	if _, err := s.Undo(t.Context(), 0); !errors.Is(err, service.ErrOldReview) {
		t.Errorf("undo without a removal: %v", err)
	}

	old := mustScan(t, s)
	scan := mustScan(t, s)
	keys := removable(scan)
	ok := find(t, scan, "_WEB_CENTER_:web.com.example").Key
	for name, try := range map[string]struct {
		scan int
		keys []string
	}{
		"old scan":          {old.ID, keys},
		"nothing selected":  {scan.ID, nil},
		"unknown key":       {scan.ID, []string{keys[0], "999"}},
		"key twice":         {scan.ID, []string{keys[0], keys[0]}},
		"nothing to remove": {scan.ID, []string{keys[0], ok}},
		"not a key":         {scan.ID, []string{"../../x"}},
	} {
		if r, err := s.Review(try.scan, try.keys); err == nil {
			t.Errorf("%s: accepted as %+v", name, r)
		}
	}

	first, err := s.Review(scan.ID, keys[:1])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Review(scan.ID, keys[:2]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(t.Context(), first.ID); !errors.Is(err, service.ErrOldReview) {
		t.Errorf("apply of an older review: %v", err)
	}
	if nowDoc, nowApps := contents(t, stores); !nowDoc.Equal(doc) || !slices.Equal(nowApps, apps) {
		t.Error("the stores changed")
	}
}

func TestApplyOnce(t *testing.T) {
	t.Parallel()
	s, _ := newService(t, "25G342")
	r := mustReview(t, s)
	if out, err := s.Apply(t.Context(), r.ID); err != nil || out.Error != "" {
		t.Fatalf("apply = %+v, %v", out, err)
	}
	if _, err := s.Apply(t.Context(), r.ID); !errors.Is(err, service.ErrOldReview) {
		t.Errorf("second apply: %v", err)
	}
}

func TestReviewReadOnly(t *testing.T) {
	t.Parallel()
	s, _ := newService(t, "99A1")
	scan := mustScan(t, s)
	if _, err := s.Review(scan.ID, removable(scan)); err == nil {
		t.Error("a review was accepted on an unverified build")
	}
}

// TestApplyAfterChange checks that a change by another program between review
// and apply is reported and leaves everything alone.
func TestApplyAfterChange(t *testing.T) {
	t.Parallel()
	s, stores := newService(t, "25G342")
	r := mustReview(t, s)
	data, err := os.ReadFile(stores.Preferences)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte("<string>/Applications/Example Editor.app</string>"), []byte("<string>/Applications/Other.app</string>"), 1)
	if err := os.WriteFile(stores.Preferences, data, 0o600); err != nil {
		t.Fatal(err)
	}
	doc, apps := contents(t, stores)
	out, err := s.Apply(t.Context(), r.ID)
	if err != nil || !strings.Contains(out.Error, "changed since the report") || out.Command != "" {
		t.Errorf("apply = %+v, %v", out, err)
	}
	if nowDoc, nowApps := contents(t, stores); !nowDoc.Equal(doc) || !slices.Equal(nowApps, apps) {
		t.Error("the stores changed")
	}
	if made, _ := filepath.Glob(filepath.Join(stores.BackupDir, "*Z")); len(made) != 0 {
		t.Errorf("backups made: %q", made)
	}
}

// TestBusy checks that nothing else starts while a change runs, and that the
// application is told not to quit.
func TestBusy(t *testing.T) {
	t.Parallel()
	var s *service.Service
	var during []error
	asked := false
	s, _ = newServiceWith(t, "25G342", func(step service.Step) {
		if step.ID != "backup" || asked {
			return
		}
		asked = true
		if !service.Busy(s) {
			t.Error("not busy during a change")
		}
		_, err := s.Scan(context.Background())
		during = append(during, err)
		_, err = s.Review(1, []string{"0"})
		during = append(during, err)
	})
	r := mustReview(t, s)
	if _, err := s.Apply(t.Context(), r.ID); err != nil {
		t.Fatal(err)
	}
	if len(during) != 2 || !errors.Is(during[0], service.ErrBusy) || !errors.Is(during[1], service.ErrOldScan) {
		t.Errorf("during the change: %v", during)
	}
	if service.Busy(s) {
		t.Error("still busy afterwards")
	}
}
