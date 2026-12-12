package usernoted

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// ErrConflict means that an id that a restore needs is in use again.
var ErrConflict = errors.New("an id in the usernoted database is in use again")

// insertApp copies one app from the attached database. The order matters only
// for reading; nothing in the schema connects the tables on insert.
var insertApp = []string{
	"INSERT INTO main.app        SELECT * FROM saved.app        WHERE app_id = ?",
	"INSERT INTO main.record     SELECT * FROM saved.record     WHERE app_id = ?",
	"INSERT INTO main.requests   SELECT * FROM saved.requests   WHERE app_id = ?",
	"INSERT INTO main.delivered  SELECT * FROM saved.delivered  WHERE app_id = ?",
	"INSERT INTO main.displayed  SELECT * FROM saved.displayed  WHERE app_id = ?",
	"INSERT INTO main.snoozed    SELECT * FROM saved.snoozed    WHERE app_id = ?",
	"INSERT INTO main.categories SELECT * FROM saved.categories WHERE app_id = ?",
}

const countOfSavedApp = `
SELECT (SELECT count(*) FROM saved.app        WHERE app_id = ?1),
       (SELECT count(*) FROM saved.record     WHERE app_id = ?1),
       (SELECT count(*) FROM saved.requests   WHERE app_id = ?1),
       (SELECT count(*) FROM saved.delivered  WHERE app_id = ?1),
       (SELECT count(*) FROM saved.displayed  WHERE app_id = ?1),
       (SELECT count(*) FROM saved.snoozed    WHERE app_id = ?1),
       (SELECT count(*) FROM saved.categories WHERE app_id = ?1)`

// Restore copies deleted applications back from an earlier backup, opened and
// verified like any database, and returns the number of rows added. Everything
// else in the database stays as it is. An application whose identifier is
// registered again is skipped and returned. If an app or record id is in use by
// something else, nothing is restored (ErrConflict).
//
// Like Delete it is all or nothing, checks the schema again and compares all
// row counts before it commits, and needs a fresh backup of this database.
func (v *Verified) Restore(ctx context.Context, backup *Backup, saved *Verified, apps []App) (Counts, []App, error) {
	if backup == nil || backup.source != v.db.path {
		return Counts{}, nil, errors.New("restore usernoted database: no backup of this database")
	}
	added, skipped, err := v.restore(ctx, saved.db.path, apps)
	if err != nil {
		return Counts{}, nil, fmt.Errorf("restore usernoted database: %w", err)
	}
	return added, skipped, nil
}

func (v *Verified) restore(ctx context.Context, saved string, apps []App) (added Counts, skipped []App, err error) {
	err = v.change(ctx, saved, func(tx *sql.Tx) error {
		before, err := count(ctx, tx, countAll)
		if err != nil {
			return err
		}
		current, err := readApps(ctx, tx)
		if err != nil {
			return err
		}
		registered := make(map[string]bool, len(current))
		for _, a := range current {
			registered[strings.ToLower(a.Identifier)] = true
		}
		for _, app := range apps {
			if registered[strings.ToLower(app.Identifier)] {
				skipped = append(skipped, app)
				continue
			}
			rows, err := restoreApp(ctx, tx, app)
			if err != nil {
				return fmt.Errorf("app %d (%q): %w", app.ID, app.Identifier, err)
			}
			added = added.plus(rows)
		}
		after, err := count(ctx, tx, countAll)
		if err != nil {
			return err
		}
		if before.plus(added) != after {
			return fmt.Errorf("unexpected row counts: before %+v, after %+v, added %+v", before, after, added)
		}
		return nil
	})
	return added, skipped, err
}

func restoreApp(ctx context.Context, tx *sql.Tx, app App) (Counts, error) {
	var identifier string
	err := tx.QueryRowContext(ctx, "SELECT COALESCE(identifier, '') FROM saved.app WHERE app_id = ?", app.ID).Scan(&identifier)
	if err != nil {
		return Counts{}, fmt.Errorf("find it in the backup: %w", err)
	}
	rows, err := count(ctx, tx, countOfSavedApp, app.ID)
	if err != nil {
		return Counts{}, err
	}
	if identifier != app.Identifier || rows.Record != app.Records {
		return Counts{}, errors.New("the backup holds something else under this id")
	}

	inUse, err := count(ctx, tx, countOfApp, app.ID)
	if err != nil {
		return Counts{}, err
	}
	var records int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM main.record
		WHERE rec_id IN (SELECT rec_id FROM saved.record WHERE app_id = ?)`, app.ID).Scan(&records); err != nil {
		return Counts{}, err
	}
	if inUse != (Counts{}) || records > 0 {
		return Counts{}, ErrConflict
	}
	for _, insert := range insertApp {
		if _, err := tx.ExecContext(ctx, insert, app.ID); err != nil {
			return Counts{}, err
		}
	}
	return rows, nil
}
