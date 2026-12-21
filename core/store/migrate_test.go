package store

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"

	"life/core/model"
	"life/migrations"
)

// firstMigrations is the role's migration set cut after version n: a
// database as an older build left it.
func firstMigrations(t *testing.T, role Role, n int) fs.FS {
	t.Helper()
	src := migrations.Client()
	if role == RoleServer {
		src = migrations.Server()
	}
	migs, err := loadMigrations(src)
	if err != nil {
		t.Fatal(err)
	}
	out := fstest.MapFS{}
	for _, m := range migs[:n] {
		out[m.name] = &fstest.MapFile{Data: []byte(m.sql)}
	}
	return out
}

// Migration 0007 rebuilds items for the bookmark and feed types (decision
// 0112): rows, tombstones and indexes survive, and the new types fit.
func TestMigration0007KeepsItems(t *testing.T) {
	for _, role := range []Role{RoleClient, RoleServer} {
		t.Run(role.String(), func(t *testing.T) {
			ctx := context.Background()
			path := tempPath(t)
			old, err := open(ctx, path, role, firstMigrations(t, role, 6))
			if err != nil {
				t.Fatal(err)
			}
			now := model.FormatTime(model.Now().Time)
			coll, note, gone := model.NewID(), model.NewID(), model.NewID()
			mustExec(t, old, `INSERT INTO collections(id, kind, slug, display_name, created, updated) VALUES (?,?,?,?,?,?)`,
				coll, "notebook", "inbox", "Inbox", now, now)
			mustExec(t, old, `INSERT INTO items(id, collection_id, type, title, tags, meta, body, created, updated, rev)
				VALUES (?,?,?,?,?,?,?,?,?,?)`, note, coll, "note", "Go", `["dev"]`, `{"category":"Dev"}`, "body", now, now, 7)
			mustExec(t, old, `INSERT INTO items(id, collection_id, type, created, updated, rev, deleted) VALUES (?,?,?,?,?,?,1)`,
				gone, coll, "memo", now, now, 8)
			if _, err := old.Exec(`INSERT INTO items(id, collection_id, type, created, updated) VALUES (?,?,?,?,?)`,
				model.NewID(), coll, "bookmark", now, now); err == nil {
				t.Fatal("version 6 took a bookmark")
			}
			old.Close()

			db := mustOpen(t, path, role)
			var title, tags, meta, body string
			var rev int
			if err := db.QueryRow(`SELECT title, tags, meta, body, rev FROM items WHERE id = ?`, note).
				Scan(&title, &tags, &meta, &body, &rev); err != nil {
				t.Fatal(err)
			}
			if title != "Go" || tags != `["dev"]` || meta != `{"category":"Dev"}` || body != "body" || rev != 7 {
				t.Errorf("note after 0007 = %q %s %s %q rev %d", title, tags, meta, body, rev)
			}
			var deleted int
			if err := db.QueryRow(`SELECT deleted FROM items WHERE id = ?`, gone).Scan(&deleted); err != nil || deleted != 1 {
				t.Errorf("tombstone after 0007: deleted = %d, %v", deleted, err)
			}
			for _, typ := range []string{"bookmark", "feed"} {
				mustExec(t, db, `INSERT INTO items(id, collection_id, type, created, updated) VALUES (?,?,?,?,?)`,
					model.NewID(), coll, typ, now, now)
			}
			for _, idx := range []string{"items_type", "items_collection"} {
				var n int
				db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE type = 'index' AND name = ? AND tbl_name = 'items'`, idx).Scan(&n)
				if n != 1 {
					t.Errorf("index %s missing after 0007", idx)
				}
			}
			var fk int
			db.QueryRow(`SELECT count(*) FROM pragma_foreign_key_check`).Scan(&fk)
			if fk != 0 {
				t.Errorf("%d foreign key violations after 0007", fk)
			}
		})
	}
}

func mustExec(t *testing.T, db *DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// The website migration (client 0011, server 0009) rebuilds items for the
// types page, news, work and gallery (decision 0127): an article of schema
// 1 is kept byte for byte, and reads as a draft.
func TestMigrationWebsiteTypesKeepsItems(t *testing.T) {
	for _, role := range []Role{RoleClient, RoleServer} {
		t.Run(role.String(), func(t *testing.T) {
			ctx := context.Background()
			path := tempPath(t)
			before := 10
			if role == RoleServer {
				before = 8
			}
			old, err := open(ctx, path, role, firstMigrations(t, role, before))
			if err != nil {
				t.Fatal(err)
			}
			now := model.FormatTime(model.Now().Time)
			coll, art, gone := model.NewID(), model.NewID(), model.NewID()
			const meta = `{"author":"Ann","published":"2026-12-07","read_status":"unread"}`
			mustExec(t, old, `INSERT INTO collections(id, kind, slug, display_name, created, updated) VALUES (?,?,?,?,?,?)`,
				coll, "notebook", "inbox", "Inbox", now, now)
			mustExec(t, old, `INSERT INTO items(id, collection_id, type, title, tags, meta, extra, body, created, updated, rev)
				VALUES (?,?,?,?,?,?,?,?,?,?,?)`, art, coll, "article", "Runners", `["dev"]`, meta, `{"publish":true}`, "body", now, now, 7)
			mustExec(t, old, `INSERT INTO items(id, collection_id, type, created, updated, rev, deleted) VALUES (?,?,?,?,?,?,1)`,
				gone, coll, "memo", now, now, 8)
			if _, err := old.Exec(`INSERT INTO items(id, collection_id, type, created, updated) VALUES (?,?,?,?,?)`,
				model.NewID(), coll, "page", now, now); err == nil {
				t.Fatal("the old schema took a page")
			}
			old.Close()

			db := mustOpen(t, path, role)
			var title, tags, gotMeta, extra, body string
			var rev, ver int
			if err := db.QueryRow(`SELECT title, tags, meta, extra, body, rev, schema_ver FROM items WHERE id = ?`, art).
				Scan(&title, &tags, &gotMeta, &extra, &body, &rev, &ver); err != nil {
				t.Fatal(err)
			}
			if title != "Runners" || tags != `["dev"]` || gotMeta != meta || extra != `{"publish":true}` || body != "body" || rev != 7 || ver != 1 {
				t.Errorf("article after the migration = %q %s %s %s %q rev %d ver %d", title, tags, gotMeta, extra, body, rev, ver)
			}
			it, err := db.Item(ctx, art)
			if err != nil {
				t.Fatal(err)
			}
			if m := it.Meta.(*model.ArticleMeta); m.Status != model.WebDraft || m.Author != "Ann" || m.Published != "2026-12-07" {
				t.Errorf("article reads as %+v", m)
			}
			var deleted int
			if err := db.QueryRow(`SELECT deleted FROM items WHERE id = ?`, gone).Scan(&deleted); err != nil || deleted != 1 {
				t.Errorf("tombstone after the migration: deleted = %d, %v", deleted, err)
			}
			for _, typ := range []string{"page", "news", "work", "gallery"} {
				mustExec(t, db, `INSERT INTO items(id, collection_id, type, created, updated) VALUES (?,?,?,?,?)`,
					model.NewID(), coll, typ, now, now)
			}
			if _, err := db.Exec(`INSERT INTO items(id, collection_id, type, created, updated) VALUES (?,?,?,?,?)`,
				model.NewID(), coll, "photo", now, now); err == nil {
				t.Error("an unknown type was taken")
			}
			for _, idx := range []string{"items_type", "items_collection"} {
				var n int
				db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE type = 'index' AND name = ? AND tbl_name = 'items'`, idx).Scan(&n)
				if n != 1 {
					t.Errorf("index %s missing after the migration", idx)
				}
			}
			var fk int
			db.QueryRow(`SELECT count(*) FROM pragma_foreign_key_check`).Scan(&fk)
			if fk != 0 {
				t.Errorf("%d foreign key violations after the migration", fk)
			}
		})
	}
}
