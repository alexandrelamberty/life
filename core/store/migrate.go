package store

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
)

// migration is one forward-only schema step.
type migration struct {
	version int
	name    string
	sql     string
}

var migrationName = regexp.MustCompile(`^(\d{4})_([a-z0-9_]+)\.sql$`)

// loadMigrations reads NNNN_name.sql files from fsys. Versions must run from
// 1 without gaps or duplicates; any other file is an error.
func loadMigrations(fsys fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("store: read migrations: %w", err)
	}
	var migs []migration
	for _, e := range entries {
		m := migrationName.FindStringSubmatch(e.Name())
		if e.IsDir() || m == nil {
			return nil, fmt.Errorf("store: unexpected migration file %q", e.Name())
		}
		v, _ := strconv.Atoi(m[1])
		b, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, err
		}
		migs = append(migs, migration{version: v, name: e.Name(), sql: string(b)})
	}
	sort.Slice(migs, func(i, j int) bool { return migs[i].version < migs[j].version })
	for i, m := range migs {
		if m.version != i+1 {
			return nil, fmt.Errorf("store: migration %s: want version %04d (gap or duplicate)", m.name, i+1)
		}
	}
	return migs, nil
}

// migrate checks the database header and applies all pending migrations in
// one write transaction (BEGIN IMMEDIATE). Doing the check inside the
// transaction makes it safe for concurrent openers (CLI and desktop app):
// the second one waits, then sees the migrated header and does nothing.
// user_version and application_id live in the database header, so a failed
// migration rolls them back too, and a foreign or too-new file is never
// written to.
func migrate(ctx context.Context, db *sql.DB, role Role, fsys fs.FS) (err error) {
	migs, err := loadMigrations(fsys)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil) // BEGIN IMMEDIATE via _txlock
	if err != nil {
		return fmt.Errorf("store: begin migration: %w", err)
	}
	defer func() {
		if err != nil {
			tx.Rollback()
		}
	}()
	current, err := checkHeader(ctx, tx, role, len(migs))
	if err != nil {
		return err
	}
	if current == len(migs) {
		return tx.Rollback()
	}
	for _, m := range migs[current:] {
		if _, err = tx.ExecContext(ctx, m.sql); err != nil {
			return fmt.Errorf("store: migration %s: %w", m.name, err)
		}
	}
	// PRAGMA arguments cannot be bound; both values are integers we control.
	if _, err = tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, len(migs))); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA application_id = %d`, role.applicationID())); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("store: commit migrations: %w", err)
	}
	return nil
}

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// checkHeader validates application_id and user_version and returns the
// current version.
func checkHeader(ctx context.Context, q querier, role Role, known int) (int, error) {
	var appID int32
	var version, objects int
	if err := q.QueryRowContext(ctx, `PRAGMA application_id`).Scan(&appID); err != nil {
		return 0, err
	}
	if err := q.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return 0, err
	}
	switch appID {
	case role.applicationID():
	case 0:
		if err := q.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema`).Scan(&objects); err != nil {
			return 0, err
		}
		if version != 0 || objects != 0 {
			return 0, ErrNotLifeDB
		}
	case RoleClient.applicationID(), RoleServer.applicationID():
		return 0, fmt.Errorf("%w: opened as %v", ErrWrongRole, role)
	default:
		return 0, ErrNotLifeDB
	}
	if version > known {
		return 0, fmt.Errorf("%w: version %d, this build knows %d", ErrTooNew, version, known)
	}
	return version, nil
}
