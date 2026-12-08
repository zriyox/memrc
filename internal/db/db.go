// Package db opens, upgrades and backs up the SQLite file.
package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var (
	// ErrNewerDB means a newer memrc wrote this file. Opening it could ruin it.
	ErrNewerDB = errors.New("this data was written by a newer memrc; please update memrc")
	// ErrBusy means another process held the database for too long.
	ErrBusy = errors.New("another program is writing; try again in a moment")
	// ErrDamaged means SQLite can't make sense of the file.
	ErrDamaged = errors.New("the database is damaged")
	// ErrReadOnly means we may look but not write, usually inside a sandbox.
	ErrReadOnly = errors.New("the database can't be written from here")
	// ErrNeedsUpgrade means the file is old and we aren't allowed to upgrade it.
	ErrNeedsUpgrade = errors.New("the database needs an upgrade; run any memrc command outside the sandbox once")
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Q is what both *sql.DB and *sql.Tx can do.
type Q interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// DB is an open memrc database.
type DB struct {
	sql      *sql.DB
	path     string
	readOnly bool
}

// Open opens the database at path, creating or upgrading it if needed. Where
// writing isn't allowed it opens for reading only; see ReadOnly.
func Open(path string) (*DB, error) { return OpenWith(path, migrationFiles) }

// OpenWith is Open for a database with tables of its own. files has its
// migrations, in a folder called migrations.
func OpenWith(path string, files fs.FS) (*DB, error) {
	steps, err := migrations(files)
	if err != nil {
		return nil, err
	}
	return open(path, steps)
}

func open(path string, steps []string) (*DB, error) {
	readOnly, err := prepare(path)
	if err != nil {
		return nil, err
	}
	// The default rollback journal stays on purpose. WAL needs a second file
	// next to the database, so a sandboxed agent couldn't even read it.
	// Big sorts stay in memory for the same reason: they'd need a temporary file.
	query := url.Values{
		"_pragma": {"busy_timeout(3000)", "foreign_keys(1)", "temp_store(2)"},
		"_txlock": {"immediate"},
	}
	if readOnly {
		query.Set("mode", "ro")
	}
	at := filepath.ToSlash(path)
	if !strings.HasPrefix(at, "/") {
		at = "/" + at // C:/Users, on Windows
	}
	dsn := (&url.URL{Scheme: "file", Path: at, RawQuery: query.Encode()}).String()
	handle, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	d := &DB{sql: handle, path: path, readOnly: readOnly}
	if err := d.upgrade(context.Background(), steps); err != nil {
		handle.Close()
		return nil, err
	}
	return d, nil
}

// prepare makes sure the file exists and reports whether it can only be read.
func prepare(path string) (readOnly bool, err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return false, fmt.Errorf("create memrc folder: %w", err)
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err == nil {
		return false, f.Close()
	}
	_, statErr := os.Stat(path)
	if statErr == nil && (errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS)) {
		return true, nil
	}
	return false, fmt.Errorf("open database: %w", err)
}

func migrations(files fs.FS) ([]string, error) {
	names, err := fs.Glob(files, "migrations/*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var steps []string
	for _, name := range names {
		// macOS leaves "._name" files on some drives, and the glob matches them.
		if strings.HasPrefix(filepath.Base(name), ".") {
			continue
		}
		body, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		steps = append(steps, string(body))
	}
	return steps, nil
}

func (d *DB) upgrade(ctx context.Context, steps []string) error {
	have, err := version(ctx, d.sql)
	if err != nil {
		return err
	}
	switch {
	case have == len(steps):
		return nil
	case have > len(steps):
		return ErrNewerDB
	case d.readOnly:
		return ErrNeedsUpgrade
	}
	if have > 0 {
		name := fmt.Sprintf("before-upgrade-from-%d.db", have)
		if err := d.backupTo(ctx, filepath.Join(filepath.Dir(d.path), "backup", name)); err != nil {
			return fmt.Errorf("back up before upgrading: %w", err)
		}
	}
	return d.Tx(ctx, func(tx *sql.Tx) error {
		// Another process may have upgraded while we waited for the lock.
		have, err := version(ctx, tx)
		if err != nil {
			return err
		}
		if have > len(steps) {
			return ErrNewerDB
		}
		for _, step := range steps[have:] {
			if _, err := tx.ExecContext(ctx, step); err != nil {
				return fmt.Errorf("upgrade database: %w", err)
			}
		}
		_, err = tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", len(steps)))
		return err
	})
}

func version(ctx context.Context, q Q) (int, error) {
	var v int
	err := q.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	return v, Explain(err)
}

// ReadOnly reports whether this database can be read but not written.
func (d *DB) ReadOnly() bool { return d.readOnly }

// Path is where the database file is.
func (d *DB) Path() string { return d.path }

// Read is for queries outside a transaction. Writes go through Tx.
func (d *DB) Read() Q { return d.sql }

// Limit caps how many connections are open at once. Each takes memory.
func (d *DB) Limit(n int) { d.sql.SetMaxOpenConns(n) }

// Close releases the file.
func (d *DB) Close() error { return d.sql.Close() }

// Tx runs fn in a write transaction. Only one runs at a time across every
// process, so what fn reads can't change before it writes.
func (d *DB) Tx(ctx context.Context, fn func(*sql.Tx) error) error {
	if d.readOnly {
		return ErrReadOnly
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return Explain(err)
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return Explain(err)
	}
	return Explain(tx.Commit())
}

// Explain turns SQLite's own errors into ones people can act on.
func Explain(err error) error {
	var e *sqlite.Error
	if !errors.As(err, &e) {
		return err
	}
	switch e.Code() & 0xff {
	case sqlite3.SQLITE_BUSY, sqlite3.SQLITE_LOCKED:
		return fmt.Errorf("%w (%v)", ErrBusy, err)
	case sqlite3.SQLITE_READONLY:
		return fmt.Errorf("%w (%v)", ErrReadOnly, err)
	case sqlite3.SQLITE_CORRUPT, sqlite3.SQLITE_NOTADB:
		return fmt.Errorf("%w (%v)", ErrDamaged, err)
	}
	return err
}

// IsDuplicate reports whether err is a UNIQUE constraint refusing a row.
func IsDuplicate(err error) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && e.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE
}
