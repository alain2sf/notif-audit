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
)

// ErrOldScan means that the interface refers to a scan that is not the last one.
var ErrOldScan = errors.New("the list was refreshed meanwhile, try again")

// Icons returns the icons of applications as PNG, in the order of the paths.
type Icons func(ctx context.Context, paths []string) ([][]byte, error)

// Service keeps the last report. Its methods may be called at the same time.
type Service struct {
	system *prune.System
	copies bool
	icons  Icons

	mu     sync.Mutex // guards the fields below
	scanID int
	report *audit.Report
}

// New returns a service for a system. copies tells whether its stores are
// copies, which the interface shows.
func New(system *prune.System, copies bool, icons Icons) *Service {
	return &Service{system: system, copies: copies, icons: icons}
}

// Scan reads both stores and looks up every application. It changes nothing.
func (s *Service) Scan(ctx context.Context) (*Scan, error) {
	report, err := s.system.Audit(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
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
	const url = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"
	if err := exec.CommandContext(ctx, "/usr/bin/open", url).Run(); err != nil {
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
