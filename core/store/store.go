// Package store opens and migrates Life Suite SQLite databases, for both the
// server and clients (D10: modernc.org/sqlite, no CGO).
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"modernc.org/sqlite" // also registers the "sqlite" driver

	"life/core/model"
	"life/migrations"
)

// Role selects the schema: the server owns the change log, clients own the
// outbox and base snapshots.
type Role int

const (
	RoleClient Role = iota + 1
	RoleServer
)

func (r Role) String() string {
	switch r {
	case RoleClient:
		return "client"
	case RoleServer:
		return "server"
	}
	return fmt.Sprintf("Role(%d)", int(r))
}

// applicationID is written to PRAGMA application_id so a database cannot be
// opened with the wrong role. The values spell "LIFC" and "LIFS".
func (r Role) applicationID() int32 {
	switch r {
	case RoleClient:
		return 0x4C494643
	case RoleServer:
		return 0x4C494653
	}
	return 0
}

// busyWait is how long a connection waits for another one's write lock
// before failing with SQLITE_BUSY. Clients wait longer: on one device the
// app, its sync (on a phone in the same process, applying a snapshot in one
// transaction) and the CLI share the database, and SQLite's polling busy
// handler can let a writer that writes back to back starve a waiting one.
// A failed write is worse than a slow one there (decision 0034). The server
// keeps short transactions and answers clients, which retry.
func (r Role) busyWait() time.Duration {
	if r == RoleClient {
		return 30 * time.Second
	}
	return 5 * time.Second
}

func (r Role) migrations() fs.FS {
	switch r {
	case RoleClient:
		return migrations.Client()
	case RoleServer:
		return migrations.Server()
	}
	return nil
}

var (
	ErrWrongRole   = errors.New("store: database belongs to another role")
	ErrNotLifeDB   = errors.New("store: not a Life Suite database")
	ErrTooNew      = errors.New("store: database schema is newer than this build")
	ErrInvalidPath = errors.New("store: invalid database path")
)

// DB is an open, migrated database.
type DB struct {
	*sql.DB
	role Role
}

// Role returns the role the database was opened with.
func (db *DB) Role() Role { return db.role }

// Open opens (creating if needed) the database at path and applies pending
// migrations for role.
func Open(ctx context.Context, path string, role Role) (*DB, error) {
	return open(ctx, path, role, role.migrations())
}

func open(ctx context.Context, path string, role Role, migs fs.FS) (*DB, error) {
	if role.applicationID() == 0 {
		return nil, fmt.Errorf("store: unknown role %v", role)
	}
	// The driver splits the DSN at the first '?'; ':memory:' would give every
	// pooled connection its own database.
	if path == "" || strings.ContainsRune(path, '?') || path == ":memory:" {
		return nil, fmt.Errorf("%w: %q", ErrInvalidPath, path)
	}
	// Per-connection pragmas. journal_mode is not here: it is persistent and
	// set once by enableWAL after the header check, so a foreign file is
	// never modified.
	dsn := path + "?" + strings.Join([]string{
		fmt.Sprintf("_pragma=busy_timeout(%d)", role.busyWait().Milliseconds()),
		"_pragma=foreign_keys(1)",
		"_pragma=synchronous(NORMAL)",
		// Temporary tables, sorts and statement journals stay in memory:
		// Android has no writable temporary directory, and a statement
		// journal over 64 KiB (a large DAV object) would fail there with
		// SQLITE_IOERR_GETTEMPPATH (6410).
		"_pragma=temp_store(MEMORY)",
		"_txlock=immediate", // writers queue on BEGIN, not on first write
	}, "&")
	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db := &DB{DB: sqldb, role: role}
	if err := migrate(ctx, sqldb, role, migs); err != nil {
		sqldb.Close()
		return nil, err
	}
	if err := enableWAL(ctx, sqldb, role.busyWait()); err != nil {
		sqldb.Close()
		return nil, err
	}
	if role == RoleServer {
		if err := ensureEpoch(ctx, sqldb); err != nil {
			sqldb.Close()
			return nil, err
		}
	}
	return db, nil
}

// enableWAL switches the database to WAL mode (persistent in the file).
// Changing the journal mode needs an exclusive lock, and SQLite reports
// SQLITE_BUSY without waiting when another connection holds a shared lock, so
// the switch is retried until wait expires.
func enableWAL(ctx context.Context, db *sql.DB, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		var mode string
		err := db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode)
		if err == nil && mode == "wal" {
			return nil
		}
		if err == nil {
			err = db.QueryRowContext(ctx, `PRAGMA journal_mode = WAL`).Scan(&mode)
			if err == nil && mode != "wal" {
				return fmt.Errorf("store: journal_mode is %q after switching to WAL", mode)
			}
			if err == nil {
				return nil
			}
		}
		if !isBusy(err) || time.Now().After(deadline) {
			return fmt.Errorf("store: enable WAL: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// isBusy reports SQLITE_BUSY (5), including extended codes.
func isBusy(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code()&0xff == 5
}

// ensureEpoch creates the server epoch on first open. It is server metadata,
// not data, so it writes no changes row.
func ensureEpoch(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx,
		`INSERT INTO server_meta(key, value) VALUES ('epoch', ?) ON CONFLICT(key) DO NOTHING`,
		model.NewID())
	if err != nil {
		return fmt.Errorf("store: create epoch: %w", err)
	}
	return nil
}

// Epoch returns the server epoch (server role only).
func (db *DB) Epoch(ctx context.Context) (string, error) {
	if db.role != RoleServer {
		return "", fmt.Errorf("store: epoch is server-only")
	}
	var e string
	err := db.QueryRowContext(ctx, `SELECT value FROM server_meta WHERE key = 'epoch'`).Scan(&e)
	return e, err
}

// SchemaVersion returns PRAGMA user_version.
func (db *DB) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&v)
	return v, err
}

// WithTx runs fn in a write transaction (BEGIN IMMEDIATE). It commits when fn
// returns nil and rolls back on error or panic.
func (db *DB) WithTx(ctx context.Context, fn func(*sql.Tx) error) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
		if err != nil {
			tx.Rollback()
		}
	}()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// LatestVersion returns the schema version a database of role r has after
// Open: the number of embedded migrations.
func LatestVersion(r Role) int {
	migs, err := loadMigrations(r.migrations())
	if err != nil {
		panic(err) // embedded files are checked by the tests
	}
	return len(migs)
}
