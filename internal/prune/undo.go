package prune

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/usernoted"
)

// ErrNothingToUndo means that there is no removal, or that the last one was
// undone already.
var ErrNothingToUndo = errors.New("there is no removal to undo")

// Removal is an earlier removal that can be undone.
type Removal struct {
	Dir string
	Manifest
}

// LastRemoval returns the last removal from these stores. An interrupted one
// counts: undoing it puts back what it had removed.
func (s *System) LastRemoval() (*Removal, error) {
	dirs, err := s.changes()
	if err != nil {
		return nil, fmt.Errorf("find the last removal: %w", err)
	}
	for _, dir := range dirs {
		m, err := loadManifest(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue // interrupted during the backup, before any change
		}
		if err != nil {
			// Skipping it could undo an older removal by mistake.
			return nil, fmt.Errorf("find the last removal: %w", err)
		}
		if m.Kind != kindRemoval || m.State == StateCancelled ||
			m.Preferences != s.Preferences.Name() || m.Database != s.DatabasePath {
			continue
		}
		if m.State == StateUndone {
			break
		}
		return &Removal{Dir: dir, Manifest: *m}, nil
	}
	return nil, ErrNothingToUndo
}

// UndoResult tells what a completed undo did.
type UndoResult struct {
	Backup   string // directory with the backup made before the undo
	Added    usernoted.Counts
	Skipped  []string // was there again already, or has no place to return to
	Missing  []string // was put back, but is gone again
	CheckErr error    // as in Result
}

// Undo puts back what the last removal removed, and keeps everything that
// changed since. Errors are as for Apply.
func (s *System) Undo(ctx context.Context, r *Removal) (*UndoResult, error) {
	if s.refuse != nil {
		return nil, s.refuse
	}
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	last, err := s.LastRemoval()
	if err != nil {
		return nil, err
	}
	if last.Dir != r.Dir {
		return nil, ErrChanged
	}

	original, err := s.Preferences.Load(ctx)
	if err != nil {
		return nil, err
	}
	before, err := ncprefs.Verify(s.Build, original)
	if err != nil {
		return nil, err
	}
	savedDoc, err := ncprefs.NewFile(filepath.Join(last.Dir, prefsFile)).Load(ctx)
	if err != nil {
		return nil, err
	}
	saved, err := ncprefs.Verify(s.Build, savedDoc)
	if err != nil {
		return nil, err
	}
	db, verified, err := s.openDatabase(ctx, s.DatabasePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	savedDB, savedVerified, err := s.openDatabase(ctx, filepath.Join(last.Dir, databaseFile))
	if err != nil {
		return nil, err
	}
	defer func() { _ = savedDB.Close() }()

	res := &UndoResult{}
	c := change{
		manifest: &Manifest{Kind: kindUndo, Entries: last.Entries, Sources: last.Sources, Apps: last.Apps},
		before:   before,
		original: original,
		database: verified,
	}
	if sel := last.selection(); len(sel.Entries)+len(sel.Sources) > 0 {
		if c.after, res.Skipped, err = before.Restore(saved, sel); err != nil {
			return nil, err
		}
	}
	if apps := last.apps(); len(apps) > 0 {
		c.changeDatabase = func(ctx context.Context, backup *usernoted.Backup) error {
			added, skipped, err := verified.Restore(ctx, backup, savedVerified, apps)
			if err != nil {
				return err
			}
			res.Added = added
			for _, a := range skipped {
				res.Skipped = append(res.Skipped, "database app "+idLabel(a.Identifier))
			}
			return nil
		}
	}
	if res.Backup, err = s.run(ctx, c); err != nil {
		return nil, fmt.Errorf("undo: %w", err)
	}
	last.State = StateUndone
	if err := last.save(last.Dir); err != nil {
		s.progress(StepWarning, "Warning: the undo is complete, but its record could not be updated: %v", err)
	}
	_, res.Missing, res.CheckErr = s.settle(ctx, &last.Manifest)
	return res, nil
}
