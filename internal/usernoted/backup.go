package usernoted

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Backup is a complete, checked copy of a database. Only Verified.Backup makes one.
type Backup struct {
	path   string
	source string
}

// Path returns where the copy is.
func (b *Backup) Path() string { return b.path }

// Backup writes a copy of the database to a new file that only the user can
// read, because it holds the contents of notifications. SQLite makes the copy
// in one read transaction: copying the files of a database in use could mix
// two states. The copy is checked before Backup returns.
func (v *Verified) Backup(ctx context.Context, path string) (*Backup, error) {
	b, err := v.backup(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("back up usernoted database: %w", err)
	}
	return b, nil
}

func (v *Verified) backup(ctx context.Context, path string) (_ *Backup, err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// VACUUM INTO accepts an existing file if it is empty. Creating it here
	// sets its permissions and refuses to replace anything.
	f, err := os.OpenFile(abs, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304 -- the caller chooses the path, and O_EXCL never opens an existing file
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(abs))
		}
	}()
	if err := f.Close(); err != nil {
		return nil, err
	}
	if _, err := v.db.sql.ExecContext(ctx, "VACUUM INTO ?", abs); err != nil {
		return nil, err
	}
	if err := v.checkCopy(ctx, abs); err != nil {
		return nil, fmt.Errorf("check the copy: %w", err)
	}
	return &Backup{path: abs, source: v.db.path}, nil
}

func (v *Verified) checkCopy(ctx context.Context, abs string) error {
	conn, err := connect(ctx, abs, "ro")
	if err != nil {
		return err
	}
	defer conn.Close()
	var result string
	if err := conn.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("integrity check: %s", result)
	}
	return v.layout.check(ctx, conn)
}
