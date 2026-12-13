package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"modernc.org/sqlite"

	"life/core/ical"
	"life/core/model"
)

// CheckResult is one line of `lifed check` (decision 0027).
type CheckResult struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// Check verifies a server database beyond what SQLite knows: the change log
// covers every object at its current rev, every DAV object parses with the
// ETag and UID it was stored with, live objects sit in live collections that
// take them, and the search index and links match the data. It only reads.
func (db *DB) Check(ctx context.Context) ([]CheckResult, error) {
	if err := db.mustBeServer("Check"); err != nil {
		return nil, err
	}
	var out []CheckResult
	add := func(name string, problems []string, okDetail string) {
		r := CheckResult{Name: name, OK: len(problems) == 0, Detail: okDetail}
		if !r.OK {
			if len(problems) > 10 {
				problems = append(problems[:10], fmt.Sprintf("… and %d more", len(problems)-10))
			}
			r.Detail = strings.Join(problems, "; ")
		}
		out = append(out, r)
	}

	// SQLite's own checks.
	base, err := db.CheckSQLite(ctx)
	if err != nil {
		return nil, err
	}
	out = append(out, base...)

	// The change log: every object's rev is the latest change of that object.
	var logProblems []string
	for _, t := range []struct {
		entity model.Entity
		table  string
	}{
		{model.EntityCollection, "collections"}, {model.EntityItem, "items"}, {model.EntityDav, "dav_objects"},
		{model.EntityAttachment, "attachments"},
	} {
		bad, err := strings1(ctx, db, `SELECT o.id || ' (rev ' || o.rev || ', log ' || coalesce(c.rev, 'none') || ')'
			FROM `+t.table+` o LEFT JOIN (SELECT entity_id, max(rev) AS rev FROM changes WHERE entity = ? GROUP BY entity_id) c
			ON c.entity_id = o.id WHERE c.rev IS NULL OR c.rev != o.rev ORDER BY o.id`, t.entity)
		if err != nil {
			return nil, err
		}
		for _, b := range bad {
			logProblems = append(logProblems, string(t.entity)+" "+b)
		}
	}
	var maxRev, changes int64
	if err := db.QueryRowContext(ctx, `SELECT coalesce(max(rev), 0), count(*) FROM changes`).Scan(&maxRev, &changes); err != nil {
		return nil, err
	}
	add("change log", logProblems, fmt.Sprintf("%d changes, every object at its latest (rev %d)", changes, maxRev))

	// DAV objects: they parse, and their ETag, UID and component are what
	// the raw text says.
	var davProblems []string
	n := 0
	err = db.forEachDav(ctx, func(id, href, uid, comp, etag, raw string) {
		n++
		obj, err := ical.Parse([]byte(raw), strings.TrimSuffix(strings.TrimSuffix(href, ".ics"), ".vcf"))
		switch {
		case err != nil:
			davProblems = append(davProblems, fmt.Sprintf("%s %s: %v", id, href, err))
		case ical.ETag([]byte(raw)) != etag:
			davProblems = append(davProblems, fmt.Sprintf("%s %s: etag %s does not match its text", id, href, etag))
		case obj.UID != uid || string(obj.Component) != comp:
			davProblems = append(davProblems, fmt.Sprintf("%s %s: stored as %s %s, the text says %s %s", id, href, comp, uid, obj.Component, obj.UID))
		}
	})
	if err != nil {
		return nil, err
	}
	add("dav objects", davProblems, fmt.Sprintf("%d live objects parse, etags match", n))

	// Live objects in live collections of the right kind. A calendar may hold
	// objects of a kind it no longer takes: they stay editable (decision 0033).
	homeless, err := strings1(ctx, db, `
		SELECT 'item ' || i.id FROM items i LEFT JOIN collections c ON c.id = i.collection_id
			WHERE i.deleted = 0 AND (c.id IS NULL OR c.deleted = 1 OR c.kind != 'notebook')
		UNION ALL
		SELECT 'dav ' || d.id || ' ' || d.href FROM dav_objects d LEFT JOIN collections c ON c.id = d.collection_id
			WHERE d.deleted = 0 AND (c.id IS NULL OR c.deleted = 1
				OR (c.kind = 'addressbook') != (d.component = 'VCARD')
				OR c.kind = 'notebook')`)
	if err != nil {
		return nil, err
	}
	add("collections", homeless, "every live object is in a live collection of its kind")

	// The derived tables.
	s, err := db.CheckIndex(ctx)
	if err != nil {
		return nil, err
	}
	var idx []string
	if s.MissingSearch > 0 || s.SearchRows != s.Items+s.DavObjects {
		idx = append(idx, fmt.Sprintf("%d items and %d objects, %d search rows, %d missing", s.Items, s.DavObjects, s.SearchRows, s.MissingSearch))
	}
	if s.StaleLinks > 0 {
		idx = append(idx, fmt.Sprintf("%d links from deleted objects", s.StaleLinks))
	}
	add("search index", idx, fmt.Sprintf("%d search rows, %d links", s.SearchRows, s.Links))
	return out, nil
}

func (db *DB) forEachDav(ctx context.Context, fn func(id, href, uid, comp, etag, raw string)) error {
	rows, err := db.QueryContext(ctx, `SELECT id, href, uid, component, etag, raw FROM dav_objects WHERE deleted = 0 ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, href, uid, comp, etag, raw string
		if err := rows.Scan(&id, &href, &uid, &comp, &etag, &raw); err != nil {
			return err
		}
		fn(id, href, uid, comp, etag, raw)
	}
	return rows.Err()
}

// strings1 returns the first column of every row as text.
func strings1(ctx context.Context, db *DB, query string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s sql.NullString
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s.String)
	}
	return out, rows.Err()
}

// CheckSQLite runs SQLite's own checks (integrity, foreign keys), on a
// database of either role: what a client backup is checked with.
func (db *DB) CheckSQLite(ctx context.Context) ([]CheckResult, error) {
	rows, err := strings1(ctx, db, `PRAGMA integrity_check`)
	if err != nil {
		return nil, err
	}
	r := CheckResult{Name: "sqlite", OK: len(rows) == 1 && rows[0] == "ok", Detail: "integrity_check ok"}
	if !r.OK {
		r.Detail = strings.Join(rows, "; ")
	}
	fk, err := strings1(ctx, db, `SELECT "table" || ' row ' || rowid || ' → ' || parent FROM pragma_foreign_key_check`)
	if err != nil {
		return nil, err
	}
	f := CheckResult{Name: "foreign keys", OK: len(fk) == 0, Detail: "none dangling"}
	if !f.OK {
		if len(fk) > 10 {
			fk = append(fk[:10], fmt.Sprintf("… and %d more", len(fk)-10))
		}
		f.Detail = strings.Join(fk, "; ")
	}
	return []CheckResult{r, f}, nil
}

// RestoreFrom replaces the whole content of the database with the database
// file at path, in place, with SQLite's online backup API: the file stays,
// other connections and processes see the new content as after any write.
// The source must be of the same role and fully migrated (store.Open it
// first); it is read, not changed.
func (db *DB) RestoreFrom(ctx context.Context, path string) error {
	src, err := Open(ctx, path, db.role)
	if err != nil {
		return err
	}
	src.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(dc any) error {
		r, ok := dc.(interface {
			NewRestore(string) (*sqlite.Backup, error)
		})
		if !ok {
			return errors.New("store: the SQLite driver cannot restore")
		}
		b, err := r.NewRestore(path)
		if err != nil {
			return err
		}
		if _, err := b.Step(-1); err != nil {
			b.Finish()
			return fmt.Errorf("restore: %w", err)
		}
		return b.Finish()
	})
}

// BackupTo writes a consistent copy of the database to path with SQLite's
// VACUUM INTO, which reads one snapshot and so works while the server runs.
// path must not exist; the copy is written next to it and renamed, mode
// 0600.
func (db *DB) BackupTo(ctx context.Context, path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	os.Remove(tmp)
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, tmp); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("backup: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// NewEpoch gives the server a new epoch, after a restore: every client then
// runs a snapshot resync and pushes its outbox again (section 14).
func (db *DB) NewEpoch(ctx context.Context) (string, error) {
	if err := db.mustBeServer("NewEpoch"); err != nil {
		return "", err
	}
	e := model.NewID()
	_, err := db.ExecContext(ctx, `INSERT INTO server_meta(key, value) VALUES ('epoch', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, e)
	return e, err
}
