package usernoted

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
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
	var deleted Counts
	err := v.change(ctx, "", func(tx *sql.Tx) error {
		current, err := readApps(ctx, tx)
		if err != nil {
			return err
		}
		before, err := count(ctx, tx, countAll)
		if err != nil {
			return err
		}
		for _, app := range apps {
			if !slices.Contains(current, app) {
				return fmt.Errorf("%w: app %d (%q)", ErrChanged, app.ID, app.Identifier)
			}
			rows, err := deleteApp(ctx, tx, app.ID)
			if err != nil {
				return fmt.Errorf("app %d: %w", app.ID, err)
			}
			deleted = deleted.plus(rows)
		}
		after, err := count(ctx, tx, countAll)
		if err != nil {
			return err
		}
		if after.plus(deleted) != before {
			return fmt.Errorf("unexpected row counts: before %+v, after %+v, deleted %+v", before, after, deleted)
		}
		return nil
	})
	if err != nil {
		return Counts{}, err
	}
	return deleted, nil
}

// deleteApp deletes one app and returns the rows that went with it.
func deleteApp(ctx context.Context, tx *sql.Tx, id int64) (Counts, error) {
	rows, err := count(ctx, tx, countOfApp, id)
	if err != nil {
		return Counts{}, err
	}
	// The trigger app_deleted, part of the verified schema, deletes the rows of
	// the other tables. An app given twice deletes no row here.
	res, err := tx.ExecContext(ctx, "DELETE FROM app WHERE app_id = ?", id)
	if err != nil {
		return Counts{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Counts{}, err
	}
	if n != 1 {
		return Counts{}, fmt.Errorf("deleted %d rows, want 1", n)
	}
	left, err := count(ctx, tx, countOfApp, id)
	if err != nil {
		return Counts{}, err
	}
	if left != (Counts{}) {
		return Counts{}, fmt.Errorf("rows left after deletion: %+v", left)
	}
	return rows, nil
}

// change runs fn in a transaction on the live file, after checking the schema
// again inside it, and commits if fn succeeds. A saved database can be attached
// read-only under the name "saved".
func (v *Verified) change(ctx context.Context, saved string, fn func(*sql.Tx) error) error {
	conn, err := connect(ctx, v.db.path, "rw") // one connection, so ATTACH stays in force
	if err != nil {
		return err
	}
	// An error on closing is ignored: after a commit it must not look as if
	// nothing had changed.
	defer func() { _ = conn.Close() }()
	if saved != "" {
		uri := url.URL{Scheme: "file", Path: saved, RawQuery: "mode=ro"}
		if _, err := conn.ExecContext(ctx, "ATTACH ? AS saved", uri.String()); err != nil {
			return err
		}
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // does nothing after a commit
	if err := v.layout.check(ctx, tx); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
