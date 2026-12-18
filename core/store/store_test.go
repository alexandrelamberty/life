package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"life/core/model"
)

func tempPath(t *testing.T) string { return filepath.Join(t.TempDir(), "life.db") }

func mustOpen(t *testing.T, path string, role Role) *DB {
	t.Helper()
	db, err := Open(context.Background(), path, role)
	if err != nil {
		t.Fatalf("Open(%v): %v", role, err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// schemaObjects returns name -> normalized SQL for every table and index.
func schemaObjects(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	rows, err := db.Query(`SELECT type || ':' || name, coalesce(sql, '') FROM sqlite_schema`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, s string
		if err := rows.Scan(&name, &s); err != nil {
			t.Fatal(err)
		}
		out[name] = strings.Join(strings.Fields(s), " ")
	}
	return out
}

func tables(t *testing.T, db *sql.DB) []string {
	var names []string
	for k := range schemaObjects(t, db) {
		if n, ok := strings.CutPrefix(k, "table:"); ok && !strings.HasPrefix(n, "search_fts_") && n != "sqlite_sequence" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return names
}

var (
	sharedTables = []string{"attachments", "collections", "conflicts", "dav_objects", "feed_entries", "items", "links", "search_fts"}
	serverOnly   = []string{"applied_ops", "changes", "devices", "feed_state", "pairing_codes", "server_meta"}
	clientOnly   = []string{"bases", "bookmark_state", "browser_pairs", "browser_targets", "outbox", "settings", "sync_state"}
)

func sorted(lists ...[]string) []string {
	var out []string
	for _, l := range lists {
		out = append(out, l...)
	}
	sort.Strings(out)
	return out
}

func TestOpenCreatesSchema(t *testing.T) {
	cases := []struct {
		role  Role
		want  []string
		appID int32
	}{
		{RoleClient, sorted(sharedTables, clientOnly), 0x4C494643},
		{RoleServer, sorted(sharedTables, serverOnly), 0x4C494653},
	}
	for _, c := range cases {
		t.Run(c.role.String(), func(t *testing.T) {
			db := mustOpen(t, tempPath(t), c.role)
			if got := tables(t, db.DB); !reflect.DeepEqual(got, c.want) {
				t.Errorf("tables = %v\nwant     %v", got, c.want)
			}
			v, err := db.SchemaVersion(context.Background())
			if want := LatestVersion(c.role); err != nil || v != want {
				t.Errorf("user_version = %d, %v; want %d", v, err, want)
			}
			var appID int32
			db.QueryRow(`PRAGMA application_id`).Scan(&appID)
			if appID != c.appID {
				t.Errorf("application_id = %#x, want %#x", appID, c.appID)
			}
		})
	}
}

func TestPragmas(t *testing.T) {
	for _, c := range []struct {
		role Role
		busy int
	}{{RoleClient, 30000}, {RoleServer, 5000}} {
		t.Run(c.role.String(), func(t *testing.T) { testPragmas(t, c.role, c.busy) })
	}
}

func testPragmas(t *testing.T, role Role, wantBusy int) {
	db := mustOpen(t, tempPath(t), role)
	db.SetMaxOpenConns(3) // check pragmas hold on every pooled connection
	conns := make([]*sql.Conn, 3)
	for i := range conns {
		c, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		conns[i] = c
	}
	for i, c := range conns {
		var mode string
		var fk, busy, syncMode, temp int
		c.QueryRowContext(context.Background(), `PRAGMA journal_mode`).Scan(&mode)
		c.QueryRowContext(context.Background(), `PRAGMA foreign_keys`).Scan(&fk)
		c.QueryRowContext(context.Background(), `PRAGMA busy_timeout`).Scan(&busy)
		c.QueryRowContext(context.Background(), `PRAGMA synchronous`).Scan(&syncMode)
		c.QueryRowContext(context.Background(), `PRAGMA temp_store`).Scan(&temp)
		if mode != "wal" || fk != 1 || busy != wantBusy || syncMode != 1 || temp != 2 {
			t.Errorf("conn %d: journal_mode=%s foreign_keys=%d busy_timeout=%d synchronous=%d temp_store=%d",
				i, mode, fk, busy, syncMode, temp)
		}
	}
}

func TestReopenIsIdempotent(t *testing.T) {
	for _, role := range []Role{RoleClient, RoleServer} {
		t.Run(role.String(), func(t *testing.T) {
			path := tempPath(t)
			db := mustOpen(t, path, role)
			before := schemaObjects(t, db.DB)
			db.Close()
			db2 := mustOpen(t, path, role)
			if after := schemaObjects(t, db2.DB); !reflect.DeepEqual(before, after) {
				t.Fatal("schema changed on reopen")
			}
		})
	}
}

func TestEpoch(t *testing.T) {
	path := tempPath(t)
	db := mustOpen(t, path, RoleServer)
	e1, err := db.Epoch(context.Background())
	if err != nil || !model.IsID(e1) {
		t.Fatalf("epoch = %q, %v", e1, err)
	}
	db.Close()
	e2, _ := mustOpen(t, path, RoleServer).Epoch(context.Background())
	if e1 != e2 {
		t.Fatalf("epoch changed on reopen: %s -> %s", e1, e2)
	}
	if _, err := mustOpen(t, tempPath(t), RoleClient).Epoch(context.Background()); err == nil {
		t.Fatal("client Epoch: want error")
	}
}

// The shared tables are written twice (server and client migrations); they
// must not drift.
func TestSharedSchemaIdentical(t *testing.T) {
	srv := schemaObjects(t, mustOpen(t, tempPath(t), RoleServer).DB)
	cli := schemaObjects(t, mustOpen(t, tempPath(t), RoleClient).DB)
	roleOnly := map[string]bool{"sqlite_sequence": true, "changes_coll": true, "sqlite_autoindex_applied_ops_1": true,
		"sqlite_autoindex_devices_1": true, "sqlite_autoindex_server_meta_1": true, "sqlite_autoindex_pairing_codes_1": true,
		"sqlite_autoindex_outbox_1": true, "sqlite_autoindex_bases_1": true, "sqlite_autoindex_sync_state_1": true,
		"sqlite_autoindex_settings_1": true, "sqlite_autoindex_browser_targets_1": true,
		"sqlite_autoindex_browser_pairs_1": true, "sqlite_autoindex_browser_pairs_2": true,
		"sqlite_autoindex_bookmark_state_1": true, "bookmark_state_checked": true}
	for _, n := range sorted(serverOnly, clientOnly) {
		roleOnly[n] = true
	}
	shared := func(m map[string]string) map[string]string {
		out := map[string]string{}
		for k, v := range m {
			_, name, _ := strings.Cut(k, ":")
			if !roleOnly[name] {
				out[k] = v
			}
		}
		return out
	}
	s, c := shared(srv), shared(cli)
	if len(s) == 0 {
		t.Fatal("no shared objects found")
	}
	for k := range s {
		if s[k] != c[k] {
			t.Errorf("%s differs:\nserver: %s\nclient: %s", k, s[k], c[k])
		}
	}
	for k := range c {
		if _, ok := s[k]; !ok {
			t.Errorf("%s only in client schema", k)
		}
	}
}

func TestFTS5(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	_, err := db.Exec(`INSERT INTO search_fts(ref, kind, title, body, tags) VALUES ('x', 'item', 'Café notes', 'Crème brûlée recipe', 'food')`)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"cafe", "CAFÉ", "creme", "brulee", "food"} {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM search_fts WHERE search_fts MATCH ?`, q).Scan(&n); err != nil || n != 1 {
			t.Errorf("MATCH %q: n=%d err=%v", q, n, err)
		}
	}
}

func TestConstraints(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	now := model.FormatTime(model.Now().Time)
	coll := func(id, kind, slug string) error {
		_, err := db.Exec(`INSERT INTO collections(id, kind, slug, display_name, created, updated) VALUES (?,?,?,?,?,?)`,
			id, kind, slug, "X", now, now)
		return err
	}
	calID := model.NewID()
	cases := []struct {
		name string
		run  func() error
		ok   bool
	}{
		{"calendar", func() error { return coll(calID, "calendar", "work") }, true},
		{"same slug other kind", func() error { return coll(model.NewID(), "addressbook", "work") }, true},
		{"same slug notebook", func() error { return coll(model.NewID(), "notebook", "work") }, true},
		{"same slug same kind", func() error { return coll(model.NewID(), "calendar", "work") }, false},
		{"bad kind", func() error { return coll(model.NewID(), "folder", "x") }, false},
		{"item bad type", func() error {
			_, err := db.Exec(`INSERT INTO items(id, collection_id, type, created, updated) VALUES (?,?,?,?,?)`, model.NewID(), calID, "task", now, now)
			return err
		}, false},
		{"item missing collection", func() error {
			_, err := db.Exec(`INSERT INTO items(id, collection_id, type, created, updated) VALUES (?,?,?,?,?)`, model.NewID(), model.NewID(), "note", now, now)
			return err
		}, false},
		{"change bad op", func() error {
			_, err := db.Exec(`INSERT INTO changes(entity, entity_id, op, at) VALUES ('item', 'x', 'patch', ?)`, now)
			return err
		}, false},
	}
	for _, c := range cases {
		if err := c.run(); (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok=%v", c.name, err, c.ok)
		}
	}
}

// Concurrent writers get strictly increasing revs and no lost inserts.
func TestChangesRevOrdered(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	const workers, per = 4, 25
	var wg sync.WaitGroup
	errs := make(chan error, workers*per)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range per {
				errs <- db.WithTx(context.Background(), func(tx *sql.Tx) error {
					_, err := tx.Exec(`INSERT INTO changes(entity, entity_id, op, at) VALUES ('item', ?, 'put', ?)`,
						model.NewID(), model.FormatTime(model.Now().Time))
					return err
				})
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var n, max int
	db.QueryRow(`SELECT count(*), max(rev) FROM changes`).Scan(&n, &max)
	if n != workers*per || max != n {
		t.Fatalf("count=%d max(rev)=%d, want %d", n, max, workers*per)
	}
}

func TestWithTxRollback(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	ins := func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO sync_state(key, value) VALUES ('k', 'v')`)
		return err
	}
	boom := errors.New("boom")
	if err := db.WithTx(context.Background(), func(tx *sql.Tx) error { ins(tx); return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	func() {
		defer func() { recover() }()
		db.WithTx(context.Background(), func(tx *sql.Tx) error { ins(tx); panic("x") })
	}()
	var n int
	db.QueryRow(`SELECT count(*) FROM sync_state`).Scan(&n)
	if n != 0 {
		t.Fatalf("rows after rollback = %d", n)
	}
	if err := db.WithTx(context.Background(), ins); err != nil {
		t.Fatal(err)
	}
	db.QueryRow(`SELECT count(*) FROM sync_state`).Scan(&n)
	if n != 1 {
		t.Fatalf("rows after commit = %d", n)
	}
}

func TestOpenRefuses(t *testing.T) {
	ctx := context.Background()

	t.Run("wrong role", func(t *testing.T) {
		path := tempPath(t)
		mustOpen(t, path, RoleServer).Close()
		if _, err := Open(ctx, path, RoleClient); !errors.Is(err, ErrWrongRole) {
			t.Fatalf("err = %v, want ErrWrongRole", err)
		}
	})

	t.Run("foreign database", func(t *testing.T) {
		path := tempPath(t)
		raw, _ := sql.Open("sqlite", path)
		raw.Exec(`CREATE TABLE other(x)`)
		raw.Close()
		if _, err := Open(ctx, path, RoleClient); !errors.Is(err, ErrNotLifeDB) {
			t.Fatalf("err = %v, want ErrNotLifeDB", err)
		}
		raw, _ = sql.Open("sqlite", path)
		defer raw.Close()
		var mode string
		var appID int32
		raw.QueryRow(`PRAGMA journal_mode`).Scan(&mode)
		raw.QueryRow(`PRAGMA application_id`).Scan(&appID)
		if mode != "delete" || appID != 0 {
			t.Fatalf("foreign file modified: journal_mode=%s application_id=%d", mode, appID)
		}
	})

	t.Run("newer schema", func(t *testing.T) {
		path := tempPath(t)
		db := mustOpen(t, path, RoleClient)
		db.Exec(`PRAGMA user_version = 99`)
		db.Close()
		if _, err := Open(ctx, path, RoleClient); !errors.Is(err, ErrTooNew) {
			t.Fatalf("err = %v, want ErrTooNew", err)
		}
	})

	t.Run("bad paths", func(t *testing.T) {
		for _, p := range []string{"", ":memory:", filepath.Join(t.TempDir(), "a?b.db")} {
			if _, err := Open(ctx, p, RoleClient); !errors.Is(err, ErrInvalidPath) {
				t.Errorf("Open(%q) err = %v, want ErrInvalidPath", p, err)
			}
		}
	})

	t.Run("unknown role", func(t *testing.T) {
		if _, err := Open(ctx, tempPath(t), Role(7)); err == nil {
			t.Fatal("want error")
		}
	})
}

func TestLoadMigrations(t *testing.T) {
	f := func(names ...string) fstest.MapFS {
		m := fstest.MapFS{}
		for _, n := range names {
			m[n] = &fstest.MapFile{Data: []byte("SELECT 1;")}
		}
		return m
	}
	cases := []struct {
		name string
		fs   fstest.MapFS
		want []int
		ok   bool
	}{
		{"ordered", f("0002_b.sql", "0001_a.sql"), []int{1, 2}, true},
		{"empty", f(), nil, true},
		{"gap", f("0001_a.sql", "0003_c.sql"), nil, false},
		{"duplicate", f("0001_a.sql", "0001_b.sql"), nil, false},
		{"starts at 2", f("0002_a.sql"), nil, false},
		{"bad name", f("0001_a.sql", "2_b.sql"), nil, false},
		{"upper case", f("0001_Init.sql"), nil, false},
		{"stray file", f("0001_a.sql", "README.md"), nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			migs, err := loadMigrations(c.fs)
			if (err == nil) != c.ok {
				t.Fatalf("err = %v, want ok=%v", err, c.ok)
			}
			var got []int
			for _, m := range migs {
				got = append(got, m.version)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("versions = %v, want %v", got, c.want)
			}
		})
	}
}

func TestFailedMigrationRollsBack(t *testing.T) {
	ctx := context.Background()
	path := tempPath(t)
	good := fstest.MapFS{"0001_init.sql": {Data: []byte(`CREATE TABLE a(x);`)}}
	db, err := open(ctx, path, RoleClient, good)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	bad := fstest.MapFS{
		"0001_init.sql": good["0001_init.sql"],
		"0002_bad.sql":  {Data: []byte(`CREATE TABLE b(x); INSERT INTO nope VALUES (1);`)},
	}
	if _, err := open(ctx, path, RoleClient, bad); err == nil || !strings.Contains(err.Error(), "0002_bad.sql") {
		t.Fatalf("err = %v, want failure naming 0002_bad.sql", err)
	}

	db, err = open(ctx, path, RoleClient, good)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if v, _ := db.SchemaVersion(ctx); v != 1 {
		t.Fatalf("user_version = %d after failed migration, want 1", v)
	}
	var n int
	db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name = 'b'`).Scan(&n)
	if n != 0 {
		t.Fatal("table b survived the rolled-back migration")
	}
}

// Two processes (CLI and desktop app) may open a fresh database at once.
func TestConcurrentOpen(t *testing.T) {
	path := tempPath(t)
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			db, err := Open(context.Background(), path, RoleServer)
			if err == nil {
				db.Close()
			}
			errs[i] = err
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("opener %d: %v", i, err)
		}
	}
	db := mustOpen(t, path, RoleServer)
	var n int
	db.QueryRow(`SELECT count(*) FROM server_meta`).Scan(&n)
	if n != 1 {
		t.Fatalf("server_meta rows = %d, want 1", n)
	}
}
