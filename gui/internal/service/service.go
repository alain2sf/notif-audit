// Package service is what the interface of the application can call.
//
// The interface is not trusted with anything that could damage the stores: it
// refers to the items of a scan by key, and never sends paths or positions.
package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
	"sync"

	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/locate"
	"github.com/alain2sf/notif-audit/internal/prune"
	"github.com/alain2sf/notif-audit/internal/view"
)

// ErrOldScan means that the interface refers to a scan that is not the last one.
var ErrOldScan = errors.New("this list is out of date: choose Rescan, then try again")

// Icons returns the icons of applications as PNG, in the order of the paths.
type Icons func(ctx context.Context, paths []string) ([][]byte, error)

// Service keeps the last report. Its methods may be called at the same time.
type Service struct {
	system *prune.System
	copies bool
	icons  Icons

	mu       sync.Mutex // guards the fields below
	busy     bool       // a change is running
	scanID   int
	report   *audit.Report // of the last scan; nil after a change
	reviews  int
	review   *review // nil once applied
	removals int
	last     *lastRemoval
}

// New returns a service for a system, whose Progress it takes over. copies
// tells whether its stores are copies, which the interface shows. progress is
// called for each step of a change.
func New(system *prune.System, copies bool, icons Icons, progress func(Step)) *Service {
	system.Progress = func(step prune.Step) {
		progress(Step{ID: string(step.ID), Text: view.Printable(step.Text)})
	}
	return &Service{system: system, copies: copies, icons: icons}
}

// Busy tells whether a change is running, so that the application must not quit.
func Busy(s *Service) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy
}

// Scan reads both stores and looks up every application. It changes nothing.
func (s *Service) Scan(ctx context.Context) (*Scan, error) {
	if Busy(s) {
		return nil, ErrBusy
	}
	report, err := s.system.Audit(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy { // a change began meanwhile, so the report is already old
		return nil, ErrBusy
	}
	s.scanID++
	s.report = report
	return newScan(s.scanID, s.copies, report), nil
}

// LoadIcons returns the icons of the items of a scan whose application exists,
// as data URLs by item key.
func (s *Service) LoadIcons(ctx context.Context, scanID int) (map[string]string, error) {
	report, err := s.reportOf(scanID)
	if err != nil {
		return nil, err
	}
	keys := make(map[string][]string) // path → items
	var paths []string
	for i, item := range report.Items {
		path := existingPath(item)
		if path == "" {
			continue
		}
		if _, seen := keys[path]; !seen {
			paths = append(paths, path)
		}
		keys[path] = append(keys[path], itemKey(i))
	}
	icons, err := s.icons(ctx, paths)
	if err != nil {
		return nil, err
	}
	if len(icons) != len(paths) {
		return nil, fmt.Errorf("%d icons for %d paths", len(icons), len(paths))
	}
	out := make(map[string]string)
	for i, path := range paths {
		url := "data:image/png;base64," + base64.StdEncoding.EncodeToString(icons[i])
		for _, key := range keys[path] {
			out[key] = url
		}
	}
	return out, nil
}

// OpenPrivacySettings opens the place in System Settings where Full Disk
// Access is granted.
func (s *Service) OpenPrivacySettings(ctx context.Context) error {
	return openSettings(ctx, "com.apple.preference.security?Privacy_AllFiles")
}

// OpenNotificationSettings opens System Settings → Notifications.
func (s *Service) OpenNotificationSettings(ctx context.Context) error {
	return openSettings(ctx, "com.apple.Notifications-Settings.extension")
}

// openSettings opens a page of System Settings. Apple does not document the
// names of the pages. These were checked on macOS 26.7.3.
func openSettings(ctx context.Context, page string) error {
	if err := exec.CommandContext(ctx, "/usr/bin/open", "x-apple.systempreferences:"+page).Run(); err != nil { // #nosec G204 -- fixed program and pages, no shell
		return fmt.Errorf("open System Settings: %w", err)
	}
	return nil
}

func (s *Service) reportOf(scanID int) (*audit.Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.report == nil || scanID != s.scanID {
		return nil, ErrOldScan
	}
	return s.report, nil
}

// existingPath returns where the application of an item is, if it exists.
func existingPath(item audit.Item) string {
	for _, c := range []locate.Check{item.Location.LaunchServices, item.Location.Spotlight} {
		if len(c.Paths) > 0 {
			return c.Paths[0]
		}
	}
	for _, e := range item.Entries {
		if locate.CheckPath(e.Path) == locate.Present {
			return e.Path
		}
	}
	return ""
}
