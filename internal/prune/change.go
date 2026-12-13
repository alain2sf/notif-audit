package prune

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/alain2sf/notif-audit/internal/ncprefs"
	"github.com/alain2sf/notif-audit/internal/usernoted"
)

// writeTimeout limits a change once it has begun to write. From then on it
// does not listen to the caller's context: it finishes or puts back.
const writeTimeout = 2 * time.Minute

// Failure is a change that failed after it began to write.
type Failure struct {
	Err error
	// PutBackErr tells why the preferences could not be put back. If it is nil,
	// both stores are as they were.
	PutBackErr error
	Backup     string // directory with the backup of both stores
	Command    string // restores the preferences by hand
}

func (f *Failure) Error() string {
	if f.PutBackErr == nil {
		return fmt.Sprintf("%v. Both stores are as they were before", f.Err)
	}
	return fmt.Sprintf("%v. The database is unchanged, but the preferences could not be put back: %v. "+
		"To restore them by hand, run: %s", f.Err, f.PutBackErr, f.Command)
}

func (f *Failure) Unwrap() []error { return []error{f.Err, f.PutBackErr} }

// change is one removal or undo, checked and ready to run.
type change struct {
	manifest *Manifest
	before   *ncprefs.Verified // what the preferences must hold now
	original *ncprefs.Document // the same, as a document
	after    *ncprefs.Document // what they must hold afterwards, nil to leave them
	database *usernoted.Verified
	// changeDatabase makes the change in one transaction, or none at all.
	changeDatabase func(context.Context, *usernoted.Backup) error
}

// run makes the backup, then writes both stores. It returns the directory of
// the backup. The caller holds the lock.
func (s *System) run(ctx context.Context, c change) (string, error) {
	var after *ncprefs.Verified
	if c.after != nil {
		var err error
		if after, err = ncprefs.Verify(s.Build, c.after); err != nil {
			return "", fmt.Errorf("check the new preferences: %w", err)
		}
	}

	c.manifest.Format = manifestFormat
	c.manifest.State = StatePrepared
	c.manifest.Created = time.Now()
	c.manifest.Version = s.Version
	c.manifest.MacOSBuild = s.Build
	c.manifest.Preferences = s.Preferences.Name()
	c.manifest.Database = s.DatabasePath
	dir, err := s.newBackupDir(c.manifest.Created)
	if err != nil {
		return "", fmt.Errorf("back up: %w", err)
	}
	// cancel marks a change that left both stores as they were. An error here
	// is less important than the one that led to it.
	cancel := func() {
		c.manifest.State = StateCancelled
		_ = c.manifest.save(dir)
	}
	backup, err := s.backUp(ctx, dir, c)
	if err != nil {
		cancel()
		return "", fmt.Errorf("back up: %w", err)
	}
	s.progress(StepBackup, "Backup made in %s", dir)

	// The last look before writing: the shorter the time until the write, the
	// smaller the risk of losing a change by another program.
	now, err := s.Preferences.Load(ctx)
	if err == nil && !now.Equal(c.original) {
		err = ErrChanged
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		cancel()
		return "", err
	}

	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer stop()
	if err := s.write(ctx, c, after, backup); err != nil {
		f := &Failure{Err: err, Backup: dir, Command: s.Preferences.RestoreCommand(filepath.Join(dir, prefsFile))}
		if after != nil {
			f.PutBackErr = s.writePreferences(ctx, c.before, c.original)
		}
		if f.PutBackErr == nil {
			cancel()
		}
		return "", f
	}
	c.manifest.State = StateApplied
	if err := c.manifest.save(dir); err != nil {
		s.progress(StepWarning, "Warning: the change is complete, but its record could not be updated: %v", err)
	}
	return dir, nil
}

// backUp saves both stores and the manifest, and reads the copies back.
func (s *System) backUp(ctx context.Context, dir string, c change) (*usernoted.Backup, error) {
	path := filepath.Join(dir, prefsFile)
	if err := c.original.Save(path); err != nil {
		return nil, err
	}
	saved, err := ncprefs.NewFile(path).Load(ctx)
	if err != nil {
		return nil, err
	}
	if !saved.Equal(c.original) {
		return nil, errors.New("the copy of the preferences differs from the original")
	}
	backup, err := c.database.Backup(ctx, filepath.Join(dir, databaseFile)) // checks the copy
	if err != nil {
		return nil, err
	}
	return backup, c.manifest.save(dir)
}

func (s *System) write(ctx context.Context, c change, after *ncprefs.Verified, backup *usernoted.Backup) error {
	if after != nil {
		if err := s.writePreferences(ctx, after, c.after); err != nil {
			return fmt.Errorf("change the preferences: %w", err)
		}
		s.progress(StepPreferences, "Preferences written, and read back as expected")
	}
	if c.changeDatabase != nil {
		if err := c.changeDatabase(ctx, backup); err != nil {
			return err
		}
		s.progress(StepDatabase, "Database changed, and all row counts are as expected")
	}
	return nil
}

// writePreferences writes and then reads back what was written.
func (s *System) writePreferences(ctx context.Context, v *ncprefs.Verified, want *ncprefs.Document) error {
	if err := s.Preferences.Write(ctx, v); err != nil {
		return err
	}
	got, err := s.Preferences.Load(ctx)
	if err != nil {
		return fmt.Errorf("read back: %w", err)
	}
	if !got.Equal(want) {
		return errors.New("read back: the preferences are not as written")
	}
	return nil
}

// settle restarts the services and then compares the stores with the manifest.
// The change is complete by now, so a problem here is only reported.
func (s *System) settle(ctx context.Context, m *Manifest) (present, absent []string, err error) {
	if s.Restart != nil {
		if err := s.Restart(ctx); err != nil {
			return nil, nil, fmt.Errorf("restart the notification services: %w", err)
		}
		s.progress(StepRestart, "Notification services restarted; waiting %v to check the result", s.Settle)
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(s.Settle):
		}
	}
	doc, err := s.Preferences.Load(ctx)
	if err != nil {
		return nil, nil, err
	}
	entries, err := doc.Entries()
	if err != nil {
		return nil, nil, err
	}
	db, err := usernoted.Open(ctx, s.DatabasePath)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = db.Close() }()
	apps, err := db.Apps(ctx)
	if err != nil {
		return nil, nil, err
	}
	present, absent = m.compare(entries, apps)
	return present, absent, nil
}
