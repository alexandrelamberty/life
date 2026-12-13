package store

import (
	"errors"
	"testing"
)

func TestRestoreFrom(t *testing.T) {
	livePath, backupPath := tempPath(t), tempPath(t)
	live := mustOpen(t, livePath, RoleClient)
	other := mustOpen(t, livePath, RoleClient) // another process on the same file
	backup := mustOpen(t, backupPath, RoleClient)

	nb := newNotebook(t, backup, "kept")
	kept := newItem(nb.ID, "note", "From the backup")
	put(t, backup, kept)
	backup.Close()

	nb2 := newNotebook(t, live, "now")
	gone := newItem(nb2.ID, "note", "Made after the backup")
	put(t, live, gone)
	if _, err := other.Item(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	// Both have read the search index before the restore.
	for _, db := range []*DB{live, other} {
		var n int
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM search_fts WHERE search_fts MATCH 'after'`).Scan(&n); err != nil || n != 1 {
			t.Fatalf("search before: %d %v", n, err)
		}
	}

	if err := live.RestoreFrom(ctx, backupPath); err != nil {
		t.Fatal(err)
	}
	for name, db := range map[string]*DB{"live": live, "other": other} {
		if _, err := db.Item(ctx, kept.ID); err != nil {
			t.Errorf("%s: item from the backup: %v", name, err)
		}
		if _, err := db.Item(ctx, gone.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: item made after the backup: %v", name, err)
		}
		var hits int
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM search_fts WHERE search_fts MATCH 'backup'`).Scan(&hits); err != nil || hits != 1 {
			t.Errorf("%s: search after restore: %d %v", name, hits, err)
		}
	}
	if rs, err := live.CheckSQLite(ctx); err != nil || !rs[0].OK {
		t.Errorf("check right after restore: %+v %v", rs, err)
	}
	// Still writable, by both.
	put(t, other, newItem(nb.ID, "note", "After the restore"))
	// Searches by both see the write; a fresh connection checks the index
	// (one that read it before another wrote reports a false mismatch).
	for name, db := range map[string]*DB{"live": live, "other": other} {
		var hits int
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM search_fts WHERE search_fts MATCH 'restore'`).Scan(&hits); err != nil || hits != 1 {
			t.Errorf("%s: search after a write: %d %v", name, hits, err)
		}
	}
	put(t, live, newItem(nb.ID, "note", "Second write"))
	fresh := mustOpen(t, livePath, RoleClient)
	if rs, err := fresh.CheckSQLite(ctx); err != nil || !rs[0].OK || !rs[1].OK {
		t.Errorf("check after restore: %+v %v", rs, err)
	}

	srv := mustOpen(t, tempPath(t), RoleServer)
	if err := srv.RestoreFrom(ctx, backupPath); !errors.Is(err, ErrWrongRole) {
		t.Errorf("client backup into a server database: %v", err)
	}
}
