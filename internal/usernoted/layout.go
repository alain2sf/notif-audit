package usernoted

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

var (
	// ErrUnverifiedBuild means that no schema has been verified for a macOS build.
	ErrUnverifiedBuild = errors.New("usernoted schema not verified for this macOS build")
	// ErrLayout means that the database differs from the schema verified for
	// its macOS build.
	ErrLayout = errors.New("usernoted database does not have the verified schema")
)

// layout identifies one verified schema.
type layout struct {
	fingerprint       string // see fingerprint
	version           string // dbinfo "version"
	compatibleVersion string // dbinfo "compatibleVersion"
}

// layouts maps a macOS build to its verified schema. Add a build only after
// comparing its real schema with the statements in this package, and keep the
// schema in testdata/<version>-<build>/.
var layouts = map[string]layout{
	"25G342": { // macOS 26.7.3
		fingerprint:       "683b15189af8635171b231c8fbc02e94594bae0efc3c20acf2dac7d869cab78b",
		version:           "19",
		compatibleVersion: "17",
	},
}

// Verified is a database whose schema matched completely. Only Verify makes one.
type Verified struct {
	db     *DB
	layout layout
}

// Verify compares the schema with the one verified for the macOS build (as
// printed by sw_vers -buildVersion). A difference is ErrLayout, and an unknown
// build is ErrUnverifiedBuild.
func (db *DB) Verify(ctx context.Context, build string) (*Verified, error) {
	l, ok := layouts[build]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnverifiedBuild, build)
	}
	if err := l.check(ctx, db.sql); err != nil {
		return nil, fmt.Errorf("verify usernoted schema for build %s: %w", build, err)
	}
	return &Verified{db: db, layout: l}, nil
}

func (l layout) check(ctx context.Context, q querier) error {
	got, err := fingerprint(ctx, q)
	if err != nil {
		return err
	}
	if got != l.fingerprint {
		return fmt.Errorf("%w: schema fingerprint is %s, want %s", ErrLayout, got, l.fingerprint)
	}
	return l.checkInfo(ctx, q)
}

// checkInfo checks the version numbers Apple keeps in dbinfo. The "build" key
// is allowed but not compared: it is not the build of the running system.
func (l layout) checkInfo(ctx context.Context, q querier) error {
	rows, err := q.QueryContext(ctx, "SELECT COALESCE(key, ''), COALESCE(value, '') FROM dbinfo")
	if err != nil {
		return err
	}
	defer rows.Close()
	info := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return err
		}
		if _, dup := info[key]; dup {
			return fmt.Errorf("%w: dbinfo has key %q twice", ErrLayout, key)
		}
		switch key {
		case "version", "compatibleVersion", "build":
			info[key] = value
		default:
			return fmt.Errorf("%w: dbinfo has unknown key %q", ErrLayout, key)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if info["version"] != l.version || info["compatibleVersion"] != l.compatibleVersion {
		return fmt.Errorf("%w: dbinfo version %q, compatible %q, want %q and %q", ErrLayout,
			info["version"], info["compatibleVersion"], l.version, l.compatibleVersion)
	}
	return nil
}

// fingerprint hashes every object of the schema: tables, indexes, triggers and
// views. Triggers matter as much as tables, because Delete relies on one.
func fingerprint(ctx context.Context, q querier) (string, error) {
	rows, err := q.QueryContext(ctx,
		"SELECT type, name, tbl_name, COALESCE(sql, '') FROM sqlite_master ORDER BY type, name")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	h := sha256.New()
	for rows.Next() {
		var kind, name, table, statement string
		if err := rows.Scan(&kind, &name, &table, &statement); err != nil {
			return "", err
		}
		for _, s := range []string{kind, name, table, normalise(statement)} {
			// The length prefix keeps neighbouring fields apart.
			fmt.Fprintf(h, "%d:", len(s))
			_, _ = io.WriteString(h, s) // a hash never returns an error
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// normalise collapses white space, except in a statement with quotes or
// comments, where white space can carry meaning.
func normalise(statement string) string {
	if strings.ContainsAny(statement, "'\"`[") || strings.Contains(statement, "--") {
		return statement
	}
	return strings.Join(strings.Fields(statement), " ")
}
