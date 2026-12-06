package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"life/core/blobs"
	"life/core/model"
	"life/core/store"
	lsync "life/core/sync"
)

const testEvent = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:%s\r\nDTSTAMP:20240101T000000Z\r\nDTSTART:20261208T100000Z\r\nSUMMARY:%s\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

// putEvent writes an event into a calendar as a DAV PUT would.
func putEvent(t *testing.T, dataDir, slug, uid string) {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(dataDir, "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c, err := db.CollectionBySlug(context.Background(), model.KindCalendar, slug)
	if err != nil {
		t.Fatal(err)
	}
	o := &model.DavObject{CollectionID: c.ID, Href: uid + ".ics", Raw: strings.ReplaceAll(strings.Replace(testEvent, "%s", uid, 1), "%s", "Event "+uid)}
	if err := db.ServerUpdate(context.Background(), func(tx *store.Tx) error { return tx.PutDavObject(o) }); err != nil {
		t.Fatal(err)
	}
}

func TestMaintenanceCommands(t *testing.T) {
	dataDir := t.TempDir()
	vars := map[string]string{"LIFED_DATA_DIR": dataDir, "LIFED_CONFIG": ""}
	ok := func(args ...string) string {
		t.Helper()
		out, errOut, code := lifed(t, vars, args...)
		if code != 0 {
			t.Fatalf("lifed %v: %d %s", args, code, errOut)
		}
		return out
	}
	fails := func(want string, args ...string) {
		t.Helper()
		_, errOut, code := lifed(t, vars, args...)
		if code == 0 || !strings.Contains(errOut, want) {
			t.Fatalf("lifed %v: code %d, stderr %q, want %q", args, code, errOut, want)
		}
	}

	ok("collections", "new", "personal", "--kind", "calendar", "--name", "Personal")
	ok("collections", "new", "people", "--kind", "addressbook")
	fails("--kind is required", "collections", "new", "x")
	fails("--components", "collections", "new", "x", "--kind", "calendar", "--components", "VALARM")
	putEvent(t, dataDir, "personal", "a")
	var cols []struct {
		Slug       string   `json:"slug"`
		Objects    int      `json:"objects"`
		Components []string `json:"components"`
		SyncRev    int64    `json:"sync_rev"`
	}
	json.Unmarshal([]byte(ok("collections", "list", "--json")), &cols)
	if len(cols) != 2 || cols[1].Slug != "personal" || cols[1].Objects != 1 || len(cols[1].Components) != 3 || cols[1].SyncRev == 0 {
		t.Fatalf("list: %+v", cols)
	}
	ok("collections", "rename", "people", "contacts")
	fails("no collection", "collections", "rm", "people")

	if out := ok("check"); strings.Contains(out, "FAIL") || !strings.Contains(out, "change log") {
		t.Errorf("check:\n%s", out)
	}

	exp := filepath.Join(t.TempDir(), "export")
	if out := ok("export", exp); !strings.Contains(out, "1 dav objects") {
		t.Errorf("export: %s", out)
	}
	if b, err := os.ReadFile(filepath.Join(exp, "calendars", "personal", "a.ics")); err != nil || !strings.Contains(string(b), "SUMMARY:Event a") {
		t.Errorf("exported event: %v", err)
	}
	var m struct {
		ServerEpoch string `json:"server_epoch"`
		Cursor      int64  `json:"cursor"`
	}
	b, _ := os.ReadFile(filepath.Join(exp, "manifest.json"))
	json.Unmarshal(b, &m)
	if !model.IsID(m.ServerEpoch) || m.Cursor == 0 {
		t.Errorf("manifest: %s", b)
	}

	// Backup, change, restore: the change is gone, the epoch is new.
	epochOut := ok("migrate")
	backup := filepath.Join(t.TempDir(), "lifed-backup.db")
	ok("backup", backup)
	fails("already exists", "backup", backup)
	putEvent(t, dataDir, "personal", "b")
	fails("--yes", "restore", backup)
	lock, err := lsync.TryLock(filepath.Join(dataDir, "lifed.lock")) // as `lifed serve` holds it
	if err != nil {
		t.Fatal(err)
	}
	fails("lifed is running", "restore", backup, "--yes")
	lock.Unlock()
	out := ok("restore", backup, "--yes")
	if !strings.Contains(out, "new epoch") || !strings.Contains(out, "before-restore-") {
		t.Errorf("restore: %s", out)
	}
	after := ok("migrate")
	if e1, e2 := epochRe.FindStringSubmatch(epochOut), epochRe.FindStringSubmatch(after); e1 == nil || e2 == nil || e1[1] == e2[1] {
		t.Errorf("epoch not renewed: %q / %q", epochOut, after)
	}
	json.Unmarshal([]byte(ok("collections", "list", "--json")), &cols)
	if cols[1].Objects != 1 {
		t.Errorf("after restore: %+v", cols)
	}
	if kept, _ := filepath.Glob(filepath.Join(dataDir, "lifed.db.before-restore-*")); len(kept) != 1 {
		t.Errorf("previous database kept as %v", kept)
	}
	if left, _ := filepath.Glob(filepath.Join(dataDir, "*.restoring*")); len(left) != 0 {
		t.Errorf("staging files left: %v", left)
	}

	// A backup that fails the check is refused unless --force.
	bad := filepath.Join(t.TempDir(), "bad.db")
	ok("backup", bad)
	db, err := store.Open(context.Background(), bad, store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`UPDATE dav_objects SET etag = '"x"'`)
	db.Close()
	fails("dav objects check", "restore", bad, "--yes")
	if _, _, code := lifed(t, vars, "check"); code != 0 {
		t.Error("a refused restore changed the database")
	}
	ok("restore", bad, "--yes", "--force")
	if out, _, code := lifed(t, vars, "check"); code != 1 || !strings.Contains(out, "FAIL") {
		t.Errorf("check after a forced bad restore: %d\n%s", code, out)
	}

	ok("collections", "rm", "contacts")
	fails("--yes", "collections", "rm", "personal")
	ok("collections", "rm", "personal", "--yes")
}

func TestCheckAndExportAttachmentFiles(t *testing.T) {
	dataDir := t.TempDir()
	vars := map[string]string{"LIFED_DATA_DIR": dataDir, "LIFED_CONFIG": ""}
	if _, errOut, code := lifed(t, vars, "migrate"); code != 0 {
		t.Fatal(errOut)
	}
	db, err := store.Open(context.Background(), filepath.Join(dataDir, "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	bs := blobs.New(filepath.Join(dataDir, "blobs"), 0)
	sum, size, err := bs.Put(strings.NewReader("PNG bytes"), "")
	if err != nil {
		t.Fatal(err)
	}
	a := &model.Attachment{ID: model.NewID(), OwnerID: model.NewID(), Filename: "a.png", MIME: "image/png", Size: size, SHA256: sum, Created: model.Now()}
	if err := db.ServerUpdate(context.Background(), func(tx *store.Tx) error { return tx.PutAttachment(a) }); err != nil {
		t.Fatal(err)
	}
	db.Close()

	out, errOut, code := lifed(t, vars, "check", "--blobs")
	if code != 0 || !strings.Contains(out, "1 files present, SHA-256 checked") {
		t.Fatalf("check: %d\n%s%s", code, out, errOut)
	}
	exp := filepath.Join(t.TempDir(), "export")
	if out, _, code := lifed(t, vars, "export", exp); code != 0 || !strings.Contains(out, "1 attachments") {
		t.Fatalf("export: %s", out)
	}
	if b, err := os.ReadFile(filepath.Join(exp, "attachments", sum)); err != nil || string(b) != "PNG bytes" {
		t.Fatalf("exported file: %q %v", b, err)
	}

	// A damaged file fails only the hash check; a missing one fails both.
	os.WriteFile(bs.Path(sum), []byte("png bytes"), 0o600)
	if out, _, code := lifed(t, vars, "check"); code != 0 {
		t.Fatalf("check without --blobs: %s", out)
	}
	if out, _, code := lifed(t, vars, "check", "--blobs"); code == 0 || !strings.Contains(out, "damaged") {
		t.Fatalf("check --blobs: %d %s", code, out)
	}
	os.Remove(bs.Path(sum))
	if out, _, code := lifed(t, vars, "check"); code == 0 || !strings.Contains(out, "missing") {
		t.Fatalf("check: %d %s", code, out)
	}
	// A backup copy is checked away from its blob folder (deploy/lifed-backup.sh).
	if out, _, code := lifed(t, vars, "check", "--no-files"); code != 0 || strings.Contains(out, "attachment files") {
		t.Fatalf("check --no-files: %d %s", code, out)
	}
	if _, _, code := lifed(t, vars, "check", "--no-files", "--blobs"); code == 0 {
		t.Fatal("--no-files with --blobs accepted")
	}
	out, errOut, code = lifed(t, vars, "export", filepath.Join(t.TempDir(), "export"))
	if code != 0 || !strings.Contains(errOut, "1 attachment files are missing") {
		t.Fatalf("export with a missing file: %d %s %s", code, out, errOut)
	}
}
