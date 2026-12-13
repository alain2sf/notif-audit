package service

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/prune"
	"github.com/alain2sf/notif-audit/internal/view"
)

var (
	// ErrOldReview means that a review was used already, or is not the last one.
	ErrOldReview = errors.New("this review is no longer valid, review the changes again")
	// ErrBusy means that a removal or an undo is running.
	ErrBusy = errors.New("another change is still running")
)

// Review is what a removal would do, for the user to confirm.
type Review struct {
	ID       int          `json:"id"` // can be applied once
	Items    []ReviewItem `json:"items"`
	Total    []string     `json:"total"`
	Backups  string       `json:"backups"`  // directory
	Restarts bool         `json:"restarts"` // the notification services
}

// ReviewItem is one entry to remove.
type ReviewItem struct {
	Name     string   `json:"name"`
	BundleID string   `json:"bundleId"`
	Deletes  []string `json:"deletes"`
	Gone     []string `json:"gone"` // sources; the entry itself is kept
}

// Removal is the last removal, which can be undone.
type Removal struct {
	ID          int      `json:"id"`
	When        string   `json:"when"`
	Parts       []string `json:"parts"`
	Interrupted bool     `json:"interrupted"`
	Restarts    bool     `json:"restarts"`
}

// Outcome is how a removal or an undo ended.
type Outcome struct {
	// Error tells why it failed. The stores are then as they were before,
	// unless Command is set.
	Error string `json:"error"`
	// Command restores the preferences by hand. It is set only if they could
	// not be put back automatically.
	Command string `json:"command"`
	// CheckError tells why the result could not be checked. The change itself
	// is complete.
	CheckError string `json:"checkError"`
	// Notes lists what is not as expected although the change is complete:
	// entries that returned, or that an undo left alone.
	Notes  []string `json:"notes"`
	Backup string   `json:"backup"` // name of its folder
}

// Step is the progress of a change.
type Step struct {
	ID   string `json:"id"` // a prune.StepID
	Text string `json:"text"`
}

type review struct {
	id   int
	plan *prune.Plan
}

type lastRemoval struct {
	id      int
	removal *prune.Removal
}

// Review prepares the removal of items of a scan. Nothing is changed yet.
func (s *Service) Review(scanID int, keys []string) (*Review, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.report == nil || scanID != s.scanID {
		return nil, ErrOldScan
	}
	var items []audit.Item
	for i, item := range s.report.Items {
		if slices.Contains(keys, itemKey(i)) {
			items = append(items, item)
		}
	}
	if len(items) != len(keys) {
		return nil, errors.New("the selection does not match the list")
	}
	plan, err := prune.NewPlan(s.report, items)
	if err != nil {
		return nil, err
	}
	s.reviews++
	s.review = &review{id: s.reviews, plan: plan}
	out := &Review{
		ID:       s.reviews,
		Items:    make([]ReviewItem, 0, len(items)),
		Total:    safe(view.RemovalParts(plan.Removal())),
		Backups:  view.Printable(s.system.BackupDir),
		Restarts: s.system.Restart != nil,
	}
	for i, item := range items {
		shown := newItem(i, item)
		out.Items = append(out.Items, ReviewItem{Name: shown.Name, BundleID: shown.BundleID, Deletes: shown.Deletes, Gone: shown.Gone})
	}
	return out, nil
}

// Apply removes what a review showed. A review can be applied once, whatever
// the outcome. The last scan is no longer valid afterwards.
func (s *Service) Apply(ctx context.Context, reviewID int) (*Outcome, error) {
	s.mu.Lock()
	r := s.review
	if r == nil || r.id != reviewID {
		s.mu.Unlock()
		return nil, ErrOldReview
	}
	if err := s.begin(); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	s.mu.Unlock()
	defer s.end()

	res, err := s.system.Apply(ctx, r.plan)
	if err != nil {
		return failed(err), nil
	}
	out := completed(res.Backup, res.CheckErr)
	for _, name := range res.Returned {
		out.Notes = append(out.Notes, "There again already: "+view.Printable(name))
	}
	return out, nil
}

// LastRemoval describes what Undo would put back. It is nil if there is
// nothing to undo.
func (s *Service) LastRemoval() (*Removal, error) {
	last, err := s.system.LastRemoval()
	if errors.Is(err, prune.ErrNothingToUndo) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removals++
	s.last = &lastRemoval{id: s.removals, removal: last}
	out := &Removal{
		ID:          s.removals,
		When:        last.Created.Local().Format("2 January 2006, 15:04"),
		Parts:       []string{},
		Interrupted: last.State == prune.StatePrepared,
		Restarts:    s.system.Restart != nil,
	}
	for _, e := range last.Entries {
		out.Parts = append(out.Parts, "Preferences: "+view.BundleID(e.BundleID))
	}
	for _, src := range last.Sources {
		out.Parts = append(out.Parts, "Source: "+view.Printable(src.Path)+" in "+view.BundleID(src.BundleID))
	}
	for _, a := range last.Apps {
		part := "Database: " + view.BundleID(a.Identifier)
		if a.Notifications > 0 {
			part += ", " + view.Plural(int(a.Notifications), "stored notification")
		}
		out.Parts = append(out.Parts, part)
	}
	return out, nil
}

// Undo puts back the removal that LastRemoval described.
func (s *Service) Undo(ctx context.Context, removalID int) (*Outcome, error) {
	s.mu.Lock()
	last := s.last
	if last == nil || last.id != removalID {
		s.mu.Unlock()
		return nil, ErrOldReview
	}
	if err := s.begin(); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	s.mu.Unlock()
	defer s.end()

	res, err := s.system.Undo(ctx, last.removal)
	if err != nil {
		return failed(err), nil
	}
	out := completed(res.Backup, res.CheckErr)
	for _, name := range res.Skipped {
		out.Notes = append(out.Notes, "Left alone, because it is there again or has no entry to return to: "+view.Printable(name))
	}
	for _, name := range res.Missing {
		out.Notes = append(out.Notes, "Put back, but gone again: "+view.Printable(name))
	}
	return out, nil
}

// ShowBackups opens the folder with the backups in Finder.
func (s *Service) ShowBackups(ctx context.Context) error {
	if err := exec.CommandContext(ctx, "/usr/bin/open", s.system.BackupDir).Run(); err != nil { // #nosec G204 -- fixed program, no shell
		return fmt.Errorf("open the backups: %w", err)
	}
	return nil
}

// begin marks a change as running and makes everything that was shown before
// invalid. The caller holds the lock.
func (s *Service) begin() error {
	if s.busy {
		return ErrBusy
	}
	s.busy = true
	s.report, s.review, s.last = nil, nil, nil
	return nil
}

func (s *Service) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.busy = false
}

func completed(backup string, checkErr error) *Outcome {
	out := &Outcome{Notes: []string{}, Backup: view.Printable(filepath.Base(backup))}
	if checkErr != nil {
		out.CheckError = view.Printable(checkErr.Error())
	}
	return out
}

func failed(err error) *Outcome {
	out := &Outcome{Error: view.Printable(err.Error()), Notes: []string{}}
	var f *prune.Failure
	if errors.As(err, &f) && f.PutBackErr != nil {
		out.Command = view.Printable(f.Command)
	}
	return out
}
