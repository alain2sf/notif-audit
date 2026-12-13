package prune

import (
	"context"
	"fmt"

	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/usernoted"
)

// Result tells what a completed removal did.
type Result struct {
	Backup  string // directory with the backup and the manifest
	Deleted usernoted.Counts
	// Returned names what was there again when the result was checked. Entries
	// also return by themselves when their program posts a notification.
	Returned []string
	// CheckErr tells why the services could not be restarted or the result not
	// checked. The removal itself is complete.
	CheckErr error
}

// Apply removes the planned items. An error means that both stores are as they
// were, unless it is a *Failure that says otherwise.
func (s *System) Apply(ctx context.Context, p *Plan) (*Result, error) {
	if s.refuse != nil {
		return nil, s.refuse
	}
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()

	s.progress(StepCheck, "Checking again that nothing has changed")
	report, err := s.Audit(ctx)
	if err != nil {
		return nil, err
	}
	if err := p.check(report); err != nil {
		return nil, err
	}
	before, err := ncprefs.Verify(s.Build, report.Document)
	if err != nil {
		return nil, err
	}
	entries, err := report.Document.Entries()
	if err != nil {
		return nil, err
	}
	db, verified, err := s.openDatabase(ctx, s.DatabasePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()

	rm := p.Removal()
	res := &Result{}
	c := change{
		manifest: &Manifest{Kind: kindRemoval},
		before:   before,
		original: report.Document,
		database: verified,
	}
	c.manifest.describe(rm, entries)
	if len(rm.Preferences.Entries)+len(rm.Preferences.Sources) > 0 {
		if c.after, err = before.Remove(rm.Preferences); err != nil {
			return nil, err
		}
	}
	if len(rm.Apps) > 0 {
		c.changeDatabase = func(ctx context.Context, backup *usernoted.Backup) (err error) {
			res.Deleted, err = verified.Delete(ctx, backup, rm.Apps)
			return err
		}
	}
	if res.Backup, err = s.run(ctx, c); err != nil {
		return nil, fmt.Errorf("remove: %w", err)
	}
	res.Returned, _, res.CheckErr = s.settle(ctx, c.manifest)
	return res, nil
}
