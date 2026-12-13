package store

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"

	"life/core/model"
	"life/migrations"
)

func serverNotebook(t *testing.T, db *DB, slug string) *model.Collection {
	t.Helper()
	c := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: slug, DisplayName: slug, Created: ts(0), Updated: ts(0)}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.PutCollection(c) }); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestUpdateRoles(t *testing.T) {
	srv := mustOpen(t, tempPath(t), RoleServer)
	cli := mustOpen(t, tempPath(t), RoleClient)
	noop := func(*Tx) error { return nil }
	if srv.Update(ctx, noop) == nil {
		t.Error("Update on server database succeeded")
	}
	if cli.ServerUpdate(ctx, noop) == nil {
		t.Error("ServerUpdate on client database succeeded")
	}
	err := srv.ServerUpdate(ctx, func(tx *Tx) error { return tx.ApplyItem(newItem(model.NewID(), model.TypeNote, "x")) })
	if err == nil {
		t.Error("ApplyItem on server succeeded")
	}
}

// Server writes log a change, take its rev, and record origin; no outbox.
func TestServerWritesLogChanges(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	nb := serverNotebook(t, db, "inbox")
	if nb.Rev != 1 {
		t.Fatalf("collection rev = %d, want 1", nb.Rev)
	}
	it := newItem(nb.ID, model.TypeNote, "Hello")
	it.Rev = 99 // ignored: the server assigns revs
	err := db.ServerUpdate(ctx, func(tx *Tx) error {
		tx.SetOrigin(Origin{DeviceID: "dev1", OpID: "op1"})
		return tx.PutItem(it)
	})
	if err != nil {
		t.Fatal(err)
	}
	if it.Rev != 2 {
		t.Fatalf("item rev = %d, want 2", it.Rev)
	}
	got, _ := db.Item(ctx, it.ID)
	if got.Rev != 2 {
		t.Errorf("stored rev = %d", got.Rev)
	}
	if n := count(t, db, `SELECT count(*) FROM changes WHERE rev = 2 AND entity = 'item' AND entity_id = ?
		AND collection_id = ? AND op = 'put' AND device_id = 'dev1' AND op_id = 'op1'`, it.ID, nb.ID); n != 1 {
		t.Error("changes row missing or wrong")
	}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.DeleteItem(it.ID, ts(5)) }); err != nil {
		t.Fatal(err)
	}
	tomb, err := db.ItemAny(ctx, it.ID)
	if err != nil || !tomb.Deleted || tomb.Rev != 3 {
		t.Fatalf("tombstone %+v, %v", tomb, err)
	}
	if n := count(t, db, `SELECT count(*) FROM search_fts WHERE ref = ?`, it.ID); n != 0 {
		t.Error("tombstone still indexed")
	}
}

// A failed server transaction leaves neither the object nor its changes row.
func TestServerRollbackLeavesNoChange(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	nb := serverNotebook(t, db, "inbox")
	boom := errors.New("boom")
	err := db.ServerUpdate(ctx, func(tx *Tx) error {
		if err := tx.PutItem(newItem(nb.ID, model.TypeNote, "x")); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if count(t, db, `SELECT count(*) FROM changes`) != 1 || count(t, db, `SELECT count(*) FROM items`) != 0 {
		t.Error("rolled-back write left rows")
	}
}

// On the server a tombstone gives up its slug; the new collection keeps the
// ID the client chose. A live holder is ErrSlugTaken.
func TestServerSlugReuse(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	old := serverNotebook(t, db, "work")
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.DeleteCollection(old.ID, ts(2)) }); err != nil {
		t.Fatal(err)
	}
	nb := serverNotebook(t, db, "work")
	if nb.ID == old.ID {
		t.Fatal("server reused the tombstone's ID")
	}
	tomb, _ := getCollection(ctx, db, `id = ?`, old.ID)
	if tomb.Slug != "work~"+old.ID {
		t.Errorf("tombstone slug %q", tomb.Slug)
	}
	dup := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "work", DisplayName: "w", Created: ts(0), Updated: ts(0)}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.PutCollection(dup) }); !errors.Is(err, ErrSlugTaken) {
		t.Errorf("err = %v, want ErrSlugTaken", err)
	}
}

// Reviving a notebook on a client makes the change on top of the tombstone's rev.
func TestClientSlugRevivalKeepsBaseRev(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	c := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "work", DisplayName: "w", Created: ts(0), Updated: ts(0), Rev: 7, Deleted: true}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.ApplyCollection(c) }); err != nil {
		t.Fatal(err)
	}
	n := newNotebook(t, db, "work")
	if n.ID != c.ID || n.Rev != 7 {
		t.Errorf("revived %s rev %d, want %s rev 7", n.ID, n.Rev, c.ID)
	}
}

func TestApplyItemWritesBaseNotOutbox(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	c := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "inbox", DisplayName: "inbox", Created: ts(0), Updated: ts(0), Rev: 1}
	it := newItem(c.ID, model.TypeNote, "Remote")
	it.Rev = 2
	err := db.Update(ctx, func(tx *Tx) error {
		if err := tx.ApplyCollection(c); err != nil {
			return err
		}
		return tx.ApplyItem(it)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM outbox`); n != 0 {
		t.Errorf("outbox rows = %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM bases WHERE entity = 'item' AND entity_id = ? AND rev = 2`, it.ID); n != 1 {
		t.Error("no base for item")
	}
	if n := count(t, db, `SELECT count(*) FROM search_fts WHERE ref = ?`, it.ID); n != 1 {
		t.Error("applied item not indexed")
	}
	it.Deleted, it.Rev = true, 3
	if err := db.Update(ctx, func(tx *Tx) error { return tx.ApplyItem(it) }); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Item(ctx, it.ID); !errors.Is(err, ErrNotFound) {
		t.Error("applied tombstone still live")
	}
	if n := count(t, db, `SELECT count(*) FROM search_fts WHERE ref = ?`, it.ID); n != 0 {
		t.Error("applied tombstone still indexed")
	}
}

// Two devices each create the default notebook: the one the server has
// wins, and the local items move to it with new outbox rows.
func TestApplyCollectionAdoptsUnsyncedSlug(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	local := newNotebook(t, db, "inbox")
	it := newItem(local.ID, model.TypeMemo, "")
	it.Body = "hello"
	put(t, db, it)
	gone := newItem(local.ID, model.TypeMemo, "")
	gone.Body = "bye"
	put(t, db, gone)
	if err := db.Update(ctx, func(tx *Tx) error { return tx.DeleteItem(gone.ID, ts(3)) }); err != nil {
		t.Fatal(err)
	}

	remote := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "inbox", DisplayName: "Inbox", Created: ts(0), Updated: ts(0), Rev: 4}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.ApplyCollection(remote) }); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM collections WHERE id = ?`, local.ID); n != 0 {
		t.Error("local notebook still there")
	}
	got, err := db.Item(ctx, it.ID)
	if err != nil || got.CollectionID != remote.ID {
		t.Fatalf("item %+v, %v", got, err)
	}
	if n := count(t, db, `SELECT count(*) FROM outbox WHERE entity = 'collection'`); n != 0 {
		t.Errorf("collection outbox rows = %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM outbox WHERE entity_id = ? AND json_extract(payload, '$.collection_id') = ?`, it.ID, remote.ID); n != 1 {
		t.Error("item outbox row not rewritten")
	}
	tomb, _ := db.ItemAny(ctx, gone.ID)
	if tomb.CollectionID != remote.ID {
		t.Error("tombstone not moved")
	}
}

// A live local collection the server knows gives up its slug to a remote
// one; its own change later in the pull renames it.
func TestApplyCollectionMovesSyncedHolder(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	q := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "b", DisplayName: "q", Created: ts(0), Updated: ts(0), Rev: 1}
	p := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "b", DisplayName: "p", Created: ts(0), Updated: ts(0), Rev: 4}
	err := db.Update(ctx, func(tx *Tx) error {
		if err := tx.ApplyCollection(q); err != nil {
			return err
		}
		if err := tx.ApplyCollection(p); err != nil {
			return err
		}
		q.Slug, q.Rev = "c", 5
		return tx.ApplyCollection(q)
	})
	if err != nil {
		t.Fatal(err)
	}
	for id, slug := range map[string]string{p.ID: "b", q.ID: "c"} {
		c, _ := db.Collection(ctx, id)
		if c.Slug != slug {
			t.Errorf("%s slug %q, want %q", id, c.Slug, slug)
		}
	}
}

func TestOutboxHelpers(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	nb := newNotebook(t, db, "inbox")
	it := newItem(nb.ID, model.TypeNote, "A")
	put(t, db, it)
	ob, _ := db.Outbox(ctx)
	first := ob[len(ob)-1]
	if err := db.MarkAttempt(ctx, []string{first.OpID}); err != nil {
		t.Fatal(err)
	}
	it.Title = "B"
	put(t, db, it) // the attempted row stays; a new row follows
	if n := count(t, db, `SELECT count(*) FROM outbox WHERE entity_id = ?`, it.ID); n != 2 {
		t.Fatalf("rows = %d, want 2", n)
	}
	err := db.Update(ctx, func(tx *Tx) error {
		if err := tx.RebaseOutbox(model.EntityItem, it.ID, first.Seq, 12); err != nil {
			return err
		}
		return tx.DropOutbox(first.OpID)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM outbox WHERE entity_id = ? AND base_rev = 12`, it.ID); n != 1 {
		t.Error("rebase failed")
	}
	ob, _ = db.Outbox(ctx)
	last := ob[len(ob)-1]
	db.MarkAttempt(ctx, []string{last.OpID})
	if err := db.Update(ctx, func(tx *Tx) error { return tx.RejectOutbox(last.OpID, "invalid: x") }); err != nil {
		t.Fatal(err)
	}
	st, _ := db.OutboxStats(ctx)
	if st.Rejected != 1 {
		t.Errorf("stats %+v", st)
	}
	if n, err := db.RetryRejected(ctx); err != nil || n != 1 {
		t.Errorf("RetryRejected = %d, %v", n, err)
	}
	if st, _ := db.OutboxStats(ctx); st.Rejected != 0 || st.Pending == 0 {
		t.Errorf("after retry: %+v", st)
	}
	if n, _ := db.RetryRejected(ctx); n != 0 {
		t.Errorf("RetryRejected again = %d", n)
	}
	db.Update(ctx, func(tx *Tx) error { return tx.RejectOutbox(last.OpID, "invalid: x") })
	it.Title = "C"
	put(t, db, it) // a rejected row collapses even though it was attempted
	if n := count(t, db, `SELECT count(*) FROM outbox WHERE entity_id = ?`, it.ID); n != 1 {
		t.Errorf("rows = %d, want 1", n)
	}
}

func TestSyncStateAndConflicts(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	err := db.Update(ctx, func(tx *Tx) error {
		if c, err := tx.Cursor(); err != nil || c != 0 {
			t.Errorf("cursor %d %v", c, err)
		}
		if err := tx.SetCursor(42); err != nil {
			return err
		}
		_, err := tx.AddConflict(model.EntityItem, "X", map[string]any{"fields": []string{"title"}}, "dev")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := db.SyncState(ctx, StateCursor); v != "42" {
		t.Errorf("cursor %q", v)
	}
	db.SetSyncState(ctx, StateCursor, "")
	if v, _ := db.SyncState(ctx, StateCursor); v != "" {
		t.Errorf("cursor after delete %q", v)
	}
	cs, _ := db.Conflicts(ctx, false)
	if len(cs) != 1 || cs[0].EntityID != "X" {
		t.Fatalf("conflicts %+v", cs)
	}
	if err := db.ResolveConflict(ctx, cs[0].ID); err != nil {
		t.Fatal(err)
	}
	if cs, _ := db.Conflicts(ctx, false); len(cs) != 0 {
		t.Error("resolved conflict still open")
	}
	if !errors.Is(db.ResolveConflict(ctx, "nope"), ErrNotFound) {
		t.Error("resolving unknown conflict")
	}
}

func TestAppliedOpsAndDevices(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	var dev *Device
	err := db.ServerUpdate(ctx, func(tx *Tx) error {
		var err error
		if dev, err = tx.CreateDevice("laptop", "hash1", "app"); err != nil {
			return err
		}
		return tx.RecordOp("op1", dev.ID, `{"status":"applied"}`)
	})
	if err != nil {
		t.Fatal(err)
	}
	db.ServerUpdate(ctx, func(tx *Tx) error {
		if r, ok, err := tx.AppliedOp("op1", dev.ID); !ok || err != nil || r != `{"status":"applied"}` {
			t.Errorf("AppliedOp = %q %v %v", r, ok, err)
		}
		if _, ok, _ := tx.AppliedOp("op1", "other"); ok {
			t.Error("op found for another device")
		}
		return nil
	})
	if d, err := db.DeviceByToken(ctx, "hash1", "app"); err != nil || d.ID != dev.ID {
		t.Fatalf("DeviceByToken %v", err)
	}
	if _, err := db.DeviceByToken(ctx, "hash1", "dav"); !errors.Is(err, ErrNotFound) {
		t.Error("token found with wrong scope")
	}
	if err := db.TouchDevice(ctx, dev.ID, 17); err != nil {
		t.Fatal(err)
	}
	ds, _ := db.Devices(ctx)
	if len(ds) != 1 || ds[0].LastCursor != 17 || ds[0].LastSeen == nil {
		t.Errorf("devices %+v", ds[0])
	}
	if _, err := db.RevokeDevice(ctx, dev.ID[:6]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DeviceByToken(ctx, "hash1", "app"); !errors.Is(err, ErrNotFound) {
		t.Error("revoked device still authenticates")
	}
	if _, err := db.RevokeDevice(ctx, "ZZZZZZ"); !errors.Is(err, ErrNotFound) {
		t.Errorf("revoke unknown: %v", err)
	}
}

func TestPairingCodes(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	db.AddPairingCode(ctx, "good", time.Minute)
	db.AddPairingCode(ctx, "old", -time.Minute)
	use := func(h string) bool {
		var ok bool
		if err := db.ServerUpdate(ctx, func(tx *Tx) error {
			var err error
			ok, err = tx.UsePairingCode(h)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if use("old") {
		t.Error("expired code accepted")
	}
	if !use("good") {
		t.Error("valid code refused")
	}
	if use("good") {
		t.Error("code accepted twice")
	}
	if n := count(t, db, `SELECT count(*) FROM pairing_codes`); n != 0 {
		t.Errorf("codes left: %d", n)
	}
}

func TestAdminPairingAndDevices(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	db.AddPairingCode(ctx, "plain", time.Minute)
	db.AddAdminPairingCode(ctx, "admin", time.Minute)
	db.AddAdminPairingCode(ctx, "old-admin", -time.Minute)
	pair := func(h, name string) (*Device, bool) {
		var d *Device
		var ok bool
		if err := db.ServerUpdate(ctx, func(tx *Tx) error {
			var admin bool
			var err error
			if ok, admin, err = tx.UsePairing(h); err != nil || !ok {
				return err
			}
			if d, err = tx.CreateDevice(name, "tok-"+name, "app"); err != nil {
				return err
			}
			if admin {
				return tx.SetAdmin(d.ID)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return d, ok
	}
	if _, ok := pair("old-admin", "x"); ok {
		t.Error("expired admin code accepted")
	}
	phone, _ := pair("plain", "phone")
	laptop, _ := pair("admin", "laptop")
	for _, tc := range []struct {
		tok   string
		admin bool
	}{{"tok-phone", false}, {"tok-laptop", true}} {
		d, err := db.DeviceByToken(ctx, tc.tok, "app")
		if err != nil || d.Admin != tc.admin {
			t.Errorf("%s: admin = %v, err %v; want %v", tc.tok, d.Admin, err, tc.admin)
		}
	}

	if d, err := db.SetDeviceAdmin(ctx, phone.ID, true); err != nil || !d.Admin {
		t.Fatalf("SetDeviceAdmin(phone, true) = %+v, %v", d, err)
	}
	if d, err := db.SetDeviceAdmin(ctx, laptop.ID, false); err != nil || d.Admin {
		t.Fatalf("SetDeviceAdmin(laptop, false) = %+v, %v", d, err)
	}
	ds, _ := db.Devices(ctx)
	got := map[string]bool{}
	for _, d := range ds {
		got[d.Name] = d.Admin
	}
	if !got["phone"] || got["laptop"] {
		t.Errorf("admins after the change: %v", got)
	}

	var dav *Device
	db.ServerUpdate(ctx, func(tx *Tx) error {
		var err error
		dav, err = tx.CreateDevice("thunderbird", "pw", "dav")
		return err
	})
	if _, err := db.SetDeviceAdmin(ctx, dav.ID, true); err == nil {
		t.Error("a DAV app password became an admin")
	}
	if _, err := db.SetDeviceAdmin(ctx, "ZZZZZZ", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown device: %v", err)
	}
}

func TestServerMeta(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	if v, err := db.Meta(ctx, "backup_at"); v != "" || err != nil {
		t.Fatalf("unset: %q %v", v, err)
	}
	if err := db.SetMeta(ctx, map[string]string{"backup_at": "03:00", "backup_keep_days": "14", "other": "x"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMeta(ctx, map[string]string{"backup_keep_days": ""}); err != nil {
		t.Fatal(err)
	}
	got, err := db.MetaPrefix(ctx, "backup_")
	if err != nil || len(got) != 1 || got["backup_at"] != "03:00" {
		t.Errorf("MetaPrefix = %v, %v", got, err)
	}
	if err := db.SetMeta(ctx, map[string]string{"epoch": "x"}); err == nil {
		t.Error("epoch was settable")
	}
	if e, _ := db.Epoch(ctx); e == "x" || e == "" {
		t.Errorf("epoch %q", e)
	}
}

func TestCopyDevicesFrom(t *testing.T) {
	oldPath := tempPath(t)
	old := mustOpen(t, oldPath, RoleServer)
	restored := mustOpen(t, tempPath(t), RoleServer)
	mk := func(db *DB, name, tok string) *Device {
		var d *Device
		if err := db.ServerUpdate(ctx, func(tx *Tx) error {
			var err error
			d, err = tx.CreateDevice(name, tok, "app")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return d
	}
	// The backup knew a phone that the running server revoked since, and
	// not the tablet paired after it.
	mk(restored, "phone", "tok-phone")
	phone := mk(old, "phone", "tok-phone")
	mk(old, "tablet", "tok-tablet")
	old.RevokeDevice(ctx, phone.ID)
	old.SetDeviceAdmin(ctx, phone.ID, false)
	old.AddAdminPairingCode(ctx, "code", time.Minute)
	old.Close()

	if err := restored.CopyDevicesFrom(ctx, oldPath); err != nil {
		t.Fatal(err)
	}
	if _, err := restored.DeviceByToken(ctx, "tok-phone", "app"); !errors.Is(err, ErrNotFound) {
		t.Errorf("revoked phone authenticates after the restore: %v", err)
	}
	if _, err := restored.DeviceByToken(ctx, "tok-tablet", "app"); err != nil {
		t.Errorf("tablet: %v", err)
	}
	if n := count(t, restored, `SELECT count(*) FROM pairing_codes WHERE admin = 1`); n != 1 {
		t.Errorf("pairing codes: %d", n)
	}
	if n := count(t, restored, `SELECT count(*) FROM pragma_database_list WHERE name = 'old'`); n != 0 {
		t.Error("old still attached")
	}
}

func TestMigration0005KeepsDevices(t *testing.T) {
	path := tempPath(t)
	m4 := fstest.MapFS{}
	for _, name := range []string{"0001_init.sql", "0002_link_indexes.sql", "0003_sync.sql", "0004_attachments.sql"} {
		b, err := fs.ReadFile(migrations.Server(), name)
		if err != nil {
			t.Fatal(err)
		}
		m4[name] = &fstest.MapFile{Data: b}
	}
	db, err := open(ctx, path, RoleServer, m4)
	if err != nil {
		t.Fatal(err)
	}
	db.ServerUpdate(ctx, func(tx *Tx) error { _, err := tx.CreateDevice("old", "h", "app"); return err })
	db.Close()
	db = mustOpen(t, path, RoleServer)
	d, err := db.DeviceByToken(ctx, "h", "app")
	if err != nil || d.Admin {
		t.Errorf("device after migration: %+v, %v (want not admin)", d, err)
	}
}

func TestChangesLatestStateOnce(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	nb := serverNotebook(t, db, "inbox") // rev 1
	a := newItem(nb.ID, model.TypeNote, "A")
	b := newItem(nb.ID, model.TypeNote, "B")
	srvPut := func(it *model.Item, op string) {
		t.Helper()
		if err := db.ServerUpdate(ctx, func(tx *Tx) error {
			tx.SetOrigin(Origin{DeviceID: "d", OpID: op})
			return tx.PutItem(it)
		}); err != nil {
			t.Fatal(err)
		}
	}
	srvPut(a, "o2") // 2
	srvPut(b, "o3") // 3
	a.Title = "A2"
	srvPut(a, "o4")                                                                // 4
	db.ServerUpdate(ctx, func(tx *Tx) error { return tx.DeleteItem(b.ID, ts(9)) }) // 5

	objs, more, err := db.Changes(ctx, 0, 10)
	if err != nil || more {
		t.Fatalf("Changes: %v more=%v", err, more)
	}
	var revs []int64
	for _, o := range objs {
		revs = append(revs, o.Rev)
	}
	if len(objs) != 3 || revs[0] != 1 || revs[1] != 4 || revs[2] != 5 {
		t.Fatalf("revs %v", revs)
	}
	if objs[1].OpID != "o4" || objs[1].Value.(*model.Item).Title != "A2" || !objs[2].Deleted || objs[2].OpID != "" {
		t.Errorf("objects %+v %+v", objs[1], objs[2])
	}
	objs, more, _ = db.Changes(ctx, 1, 1)
	if len(objs) != 1 || !more || objs[0].Rev != 4 {
		t.Errorf("page: %d objs more=%v", len(objs), more)
	}
	objs, more, _ = db.Changes(ctx, 5, 10)
	if len(objs) != 0 || more {
		t.Errorf("after end: %d more=%v", len(objs), more)
	}
	var n int
	cur, err := db.Snapshot(ctx, func(o Object) error {
		if n == 0 && o.Entity != model.EntityCollection {
			t.Error("snapshot does not start with collections")
		}
		n++
		return nil
	})
	if err != nil || cur != 5 || n != 3 {
		t.Errorf("snapshot cursor %d n %d err %v", cur, n, err)
	}
}

func TestPurge(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	nb := serverNotebook(t, db, "inbox")
	gone := serverNotebook(t, db, "old")
	it := newItem(nb.ID, model.TypeNote, "A")
	keep := newItem(nb.ID, model.TypeNote, "K")
	err := db.ServerUpdate(ctx, func(tx *Tx) error {
		if err := tx.PutItem(it); err != nil {
			return err
		}
		if err := tx.PutItem(keep); err != nil {
			return err
		}
		if err := tx.DeleteItem(it.ID, ts(3)); err != nil {
			return err
		}
		return tx.DeleteCollection(gone.ID, ts(3))
	})
	if err != nil {
		t.Fatal(err)
	}
	// Nothing is older than a cutoff in the past.
	if s, _ := db.Purge(ctx, time.Now().Add(-time.Hour)); s.Items != 0 || s.Horizon != 0 {
		t.Errorf("early purge %+v", s)
	}
	s, err := db.Purge(ctx, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if s.Items != 1 || s.Collections != 1 || s.Horizon != 6 {
		t.Errorf("purge %+v", s)
	}
	if _, _, err := db.Changes(ctx, 5, 10); !errors.Is(err, ErrGone) {
		t.Errorf("cursor below horizon: %v", err)
	}
	if _, _, err := db.Changes(ctx, 6, 10); err != nil {
		t.Errorf("cursor at horizon: %v", err)
	}
	if h, _ := db.PurgeHorizon(ctx); h != 6 {
		t.Errorf("horizon %d", h)
	}
}
