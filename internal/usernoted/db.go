package usernoted

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // registers the pure Go "sqlite" driver
)

// DB is a read-only connection to a usernoted database.
type DB struct {
	path string
	sql  *sql.DB
}

// App is one registered application.
type App struct {
	ID         int64
	Identifier string // lowercased bundle id, empty if none is recorded
	Records    int64  // stored notifications
}

// DefaultPath returns where macOS keeps the database of the user with this
// home directory.
func DefaultPath(home string) string {
	return filepath.Join(home, "Library/Group Containers/group.com.apple.usernoted/db2/db")
}

// Open opens an existing database read-only. For the live database, the
// calling program or its terminal needs Full Disk Access; without it, the error
// is fs.ErrPermission.
func Open(ctx context.Context, path string) (*DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("open usernoted database: %w", err)
	}
	conn, err := connect(ctx, abs, "ro")
	if err != nil {
		return nil, fmt.Errorf("open usernoted database: %w", explain(abs, err))
	}
	return &DB{path: abs, sql: conn}, nil
}

// explain replaces an error of SQLite, which only says that it cannot open the
// file, by the reason that the system gives. It is called only after a failure:
// closing a file that SQLite has open elsewhere in this process would drop
// SQLite's locks on it.
func explain(abs string, err error) error {
	f, openErr := os.Open(abs) // #nosec G304 -- the caller names the database
	if openErr != nil {
		return openErr
	}
	_ = f.Close()
	return err
}

// Close releases the connection.
func (db *DB) Close() error {
	return db.sql.Close()
}

// connect opens an existing file in SQLite mode "ro" or "rw"; neither creates
// one. Transactions take the write lock at once, so that what they check
// cannot change before they write.
func connect(ctx context.Context, abs, mode string) (*sql.DB, error) {
	dsn := url.URL{
		Scheme: "file",
		Path:   abs,
		RawQuery: url.Values{
			"mode":    {mode},
			"_txlock": {"immediate"},
			"_pragma": {"busy_timeout(5000)"},
		}.Encode(),
	}
	conn, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	// The file is opened lazily: read the schema to find problems now.
	var n int
	if err := conn.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master").Scan(&n); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

const selectApps = `
SELECT a.app_id, COALESCE(a.identifier, ''),
       (SELECT count(*) FROM record r WHERE r.app_id = a.app_id)
FROM app a
ORDER BY a.app_id`

// Apps lists the registered applications for reporting. It does not need a
// verified schema, and fails if the columns it reads do not exist.
func (db *DB) Apps(ctx context.Context) ([]App, error) {
	apps, err := readApps(ctx, db.sql)
	if err != nil {
		return nil, fmt.Errorf("list usernoted apps: %w", err)
	}
	return apps, nil
}

// querier is what *sql.DB and *sql.Tx have in common here.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func readApps(ctx context.Context, q querier) ([]App, error) {
	rows, err := q.QueryContext(ctx, selectApps)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var apps []App
	for rows.Next() {
		var a App
		if err := rows.Scan(&a.ID, &a.Identifier, &a.Records); err != nil {
			return nil, err
		}
		apps = append(apps, a)
	}
	return apps, rows.Err()
}
