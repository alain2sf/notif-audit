package usernoted

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// ErrChanged means that an application is no longer as it was reported.
var ErrChanged = errors.New("usernoted database changed since the report")

// Counts is a number of rows per table that refers to applications.
type Counts struct {
	App, Record, Requests, Delivered, Displayed, Snoozed, Categories int64
}

func (c Counts) plus(o Counts) Counts {
	return Counts{
		App:        c.App + o.App,
		Record:     c.Record + o.Record,
		Requests:   c.Requests + o.Requests,
		Delivered:  c.Delivered + o.Delivered,
		Displayed:  c.Displayed + o.Displayed,
		Snoozed:    c.Snoozed + o.Snoozed,
		Categories: c.Categories + o.Categories,
	}
}

const countAll = `
SELECT (SELECT count(*) FROM app),
       (SELECT count(*) FROM record),
       (SELECT count(*) FROM requests),
       (SELECT count(*) FROM delivered),
       (SELECT count(*) FROM displayed),
       (SELECT count(*) FROM snoozed),
       (SELECT count(*) FROM categories)`

const countOfApp = `
SELECT (SELECT count(*) FROM app        WHERE app_id = ?1),
       (SELECT count(*) FROM record     WHERE app_id = ?1),
       (SELECT count(*) FROM requests   WHERE app_id = ?1),
       (SELECT count(*) FROM delivered  WHERE app_id = ?1),
       (SELECT count(*) FROM displayed  WHERE app_id = ?1),
       (SELECT count(*) FROM snoozed    WHERE app_id = ?1),
       (SELECT count(*) FROM categories WHERE app_id = ?1)`

func count(ctx context.Context, q querier, query string, args ...any) (Counts, error) {
	var c Counts
	err := q.QueryRowContext(ctx, query, args...).Scan(
		&c.App, &c.Record, &c.Requests, &c.Delivered, &c.Displayed, &c.Snoozed, &c.Categories)
	return c, err
}

// Delete removes the applications, as returned by DB.Apps, with everything
// stored for them, and returns the number of rows deleted. It is all or
// nothing: one transaction checks the schema again, checks that each
// application is still exactly as given (else ErrChanged), deletes, and
// commits only if every table lost the expected rows and no others.
//
// The backup must come from the same database.
func (v *Verified) Delete(ctx context.Context, backup *Backup, apps []App) (Counts, error) {
	if backup == nil || backup.source != v.db.path {
		return Counts{}, errors.New("delete from usernoted database: no backup of this database")
	}
	if len(apps) == 0 {
		return Counts{}, errors.New("delete from usernoted database: nothing selected")
	}
	deleted, err := v.delete(ctx, apps)
	if err != nil {
		return Counts{}, fmt.Errorf("delete from usernoted database: %w", err)
	}
	return deleted, nil
}

func (v *Verified) delete(ctx context.Context, apps []App) (Counts, error) {
	conn, err := connect(ctx, v.db.path, "rw")
	if err != nil {
		return Counts{}, err
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return Counts{}, err
	}
	defer func() { _ = tx.Rollback() }() // does nothing after a commit

	if err := v.layout.check(ctx, tx); err != nil {
		return Counts{}, err
	}
	current, err := readApps(ctx, tx)
	if err != nil {
		return Counts{}, err
	}
	before, err := count(ctx, tx, countAll)
	if err != nil {
		return Counts{}, err
	}

	var deleted Counts
	for _, app := range apps {
		if !slices.Contains(current, app) {
			return Counts{}, fmt.Errorf("%w: app %d (%q)", ErrChanged, app.ID, app.Identifier)
		}
		rows, err := count(ctx, tx, countOfApp, app.ID)
		if err != nil {
			return Counts{}, err
		}
		// The trigger app_deleted, part of the verified schema, deletes the
		// rows of the other tables. An app given twice deletes no row here.
		res, err := tx.ExecContext(ctx, "DELETE FROM app WHERE app_id = ?", app.ID)
		if err != nil {
			return Counts{}, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return Counts{}, err
		}
		if n != 1 {
			return Counts{}, fmt.Errorf("app %d: deleted %d rows, want 1", app.ID, n)
		}
		left, err := count(ctx, tx, countOfApp, app.ID)
		if err != nil {
			return Counts{}, err
		}
		if left != (Counts{}) {
			return Counts{}, fmt.Errorf("app %d: rows left after deletion: %+v", app.ID, left)
		}
		deleted = deleted.plus(rows)
	}

	after, err := count(ctx, tx, countAll)
	if err != nil {
		return Counts{}, err
	}
	if after.plus(deleted) != before {
		return Counts{}, fmt.Errorf("unexpected row counts: before %+v, after %+v, deleted %+v", before, after, deleted)
	}
	if err := tx.Commit(); err != nil {
		return Counts{}, err
	}
	return deleted, nil
}
