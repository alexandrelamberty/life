package store

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"life/core/model"
)

func checkFailures(t *testing.T, db *DB) map[string]string {
	t.Helper()
	rs, err := db.Check(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 6 {
		t.Fatalf("checks: %+v", rs)
	}
	out := map[string]string{}
	for _, r := range rs {
		if !r.OK {
			out[r.Name] = r.Detail
		}
	}
	return out
}

func TestCheck(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	c := serverCalendar(t, db, "personal")
	a, err := putDav(t, db, c, "a.ics", davEvent("a", "20261208T100000Z"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := putDav(t, db, c, "b.ics", davEvent("b", "20261209T100000Z")); err != nil {
		t.Fatal(err)
	}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.DeleteDav(a.ID) }); err != nil {
		t.Fatal(err)
	}
	if f := checkFailures(t, db); len(f) != 0 {
		t.Fatalf("clean database: %v", f)
	}
	if _, err := db.Check(ctx); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, sql, check, want string
	}{
		{"etag", `UPDATE dav_objects SET etag = '"x"' WHERE href = 'b.ics'`, "dav objects", "does not match"},
		{"uid", `UPDATE dav_objects SET uid = 'z' WHERE href = 'b.ics'`, "dav objects", "the text says"},
		{"raw", `UPDATE dav_objects SET raw = 'garbage' WHERE href = 'b.ics'`, "dav objects", "b.ics"},
		{"rev", `UPDATE dav_objects SET rev = rev + 100 WHERE href = 'b.ics'`, "change log", "dav "},
		{"lost change", `DELETE FROM changes WHERE entity = 'collection'`, "change log", "(rev 1, log none)"},
		{"collection", `UPDATE collections SET kind = 'addressbook', components = NULL`, "collections", "b.ics"},
		{"search", `DELETE FROM search_fts`, "search index", "missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := mustOpen(t, tempPath(t), RoleServer)
			c := serverCalendar(t, db, "personal")
			if _, err := putDav(t, db, c, "b.ics", davEvent("b", "20261209T100000Z")); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(tc.sql); err != nil {
				t.Fatal(err)
			}
			f := checkFailures(t, db)
			if len(f) != 1 || !strings.Contains(f[tc.check], tc.want) {
				t.Errorf("failures %v, want %s: …%s…", f, tc.check, tc.want)
			}
		})
	}
	if _, err := mustOpen(t, tempPath(t), RoleClient).Check(ctx); err == nil {
		t.Error("check ran on a client database")
	}
}

func TestBackupAndNewEpoch(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	c := serverCalendar(t, db, "personal")
	if _, err := putDav(t, db, c, "b.ics", davEvent("b", "20261209T100000Z")); err != nil {
		t.Fatal(err)
	}
	epoch, _ := db.Epoch(ctx)
	path := filepath.Join(t.TempDir(), "backup.db")
	if err := db.BackupTo(ctx, path); err != nil {
		t.Fatal(err)
	}
	if err := db.BackupTo(ctx, path); err == nil {
		t.Error("backup overwrote a file")
	}
	if fi, err := os.Stat(path); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) { // Windows has no Unix modes
		t.Errorf("backup file: %v %v", fi, err)
	}
	copyDB := mustOpen(t, path, RoleServer)
	objs, err := copyDB.DavObjects(ctx, c.ID)
	if err != nil || len(objs) != 1 {
		t.Fatalf("backup holds %d objects: %v", len(objs), err)
	}
	if e, _ := copyDB.Epoch(ctx); e != epoch {
		t.Errorf("backup epoch %s, want %s", e, epoch)
	}
	if f := checkFailures(t, copyDB); len(f) != 0 {
		t.Errorf("backup: %v", f)
	}
	ne, err := copyDB.NewEpoch(ctx)
	if got, _ := copyDB.Epoch(ctx); err != nil || got != ne || ne == epoch || !model.IsID(ne) {
		t.Errorf("new epoch %s, got %s: %v", ne, got, err)
	}
}
