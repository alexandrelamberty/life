package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"life/core/model"
)

func newAttachment(owner, name, sum string) *model.Attachment {
	return &model.Attachment{ID: model.NewID(), OwnerID: owner, Filename: name, MIME: "image/png", Size: 3,
		SHA256: sum, Created: ts(0)}
}

func hash(c string) string { return strings.Repeat(c, 64) }

func putAttachment(t *testing.T, db *DB, a *model.Attachment) {
	t.Helper()
	fn := func(tx *Tx) error { return tx.PutAttachment(a) }
	var err error
	if db.Role() == RoleServer {
		err = db.ServerUpdate(ctx, fn)
	} else {
		err = db.Update(ctx, fn)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestClientAttachmentWritesUseTheOutbox(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	nb := newNotebook(t, db, "inbox")
	it := newItem(nb.ID, model.TypeNote, "With a photo")
	put(t, db, it)
	a := newAttachment(it.ID, "photo.png", hash("a"))
	putAttachment(t, db, a)
	if n := count(t, db, `SELECT count(*) FROM outbox WHERE entity = 'attachment' AND entity_id = ? AND op = 'put' AND base_rev = 0`, a.ID); n != 1 {
		t.Fatalf("outbox rows for the put = %d", n)
	}
	got, err := db.AttachmentsOf(ctx, it.ID)
	if err != nil || len(got) != 1 || *got[0] != *a {
		t.Fatalf("AttachmentsOf = %+v, %v", got, err)
	}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.DeleteAttachment(a.ID) }); err != nil {
		t.Fatal(err)
	}
	// The unsent put collapses into the delete (decision 0010).
	if n := count(t, db, `SELECT count(*) FROM outbox WHERE entity = 'attachment' AND entity_id = ?`, a.ID); n != 1 {
		t.Fatalf("outbox rows after delete = %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM outbox WHERE entity = 'attachment' AND op = 'delete'`); n != 1 {
		t.Fatal("no delete in the outbox")
	}
	if _, err := db.Attachment(ctx, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted attachment still live: %v", err)
	}
	if n := count(t, db, `SELECT count(*) FROM attachments WHERE id = ? AND deleted = 1`, a.ID); n != 1 {
		t.Fatal("no tombstone")
	}
}

func TestPutAttachmentRejects(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	a := newAttachment(model.NewID(), "a.png", hash("a"))
	putAttachment(t, db, a)
	cases := []struct {
		name   string
		mutate func(*model.Attachment)
	}{
		{"invalid", func(b *model.Attachment) { b.ID = model.NewID(); b.SHA256 = "x" }},
		{"changed content", func(b *model.Attachment) { b.SHA256 = hash("b") }},
		{"renamed", func(b *model.Attachment) { b.Filename = "b.png" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := *a
			c.mutate(&b)
			err := db.Update(ctx, func(tx *Tx) error { return tx.PutAttachment(&b) })
			var ve *model.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("PutAttachment = %v, want a validation error", err)
			}
		})
	}
	// The same row again is fine (a retry).
	b := *a
	putAttachment(t, db, &b)
}

func TestServerAttachmentWritesLogChanges(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	a := newAttachment(model.NewID(), "a.png", hash("a"))
	putAttachment(t, db, a)
	if a.Rev != 1 {
		t.Fatalf("rev = %d, want 1", a.Rev)
	}
	if n := count(t, db, `SELECT count(*) FROM changes WHERE rev = 1 AND entity = 'attachment' AND entity_id = ?
		AND collection_id IS NULL AND op = 'put'`, a.ID); n != 1 {
		t.Fatal("no changes row")
	}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.DeleteAttachment(a.ID) }); err != nil {
		t.Fatal(err)
	}
	var rev int64
	db.QueryRowContext(ctx, `SELECT rev FROM attachments WHERE id = ?`, a.ID).Scan(&rev)
	if rev != 2 {
		t.Fatalf("tombstone rev = %d, want 2", rev)
	}
	// A put on the tombstone revives it with a new rev.
	b := *a
	putAttachment(t, db, &b)
	if b.Rev != 3 {
		t.Fatalf("revived rev = %d, want 3", b.Rev)
	}
	if f := checkFailures(t, db); len(f) != 0 {
		t.Fatalf("check: %v", f)
	}
}

func TestApplyAttachmentWritesBaseNotOutbox(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	a := newAttachment(model.NewID(), "a.png", hash("a"))
	a.Rev = 7
	if err := db.Update(ctx, func(tx *Tx) error { return tx.ApplyAttachment(a) }); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM outbox`); n != 0 {
		t.Fatalf("outbox rows = %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM bases WHERE entity = 'attachment' AND entity_id = ? AND rev = 7`, a.ID); n != 1 {
		t.Fatal("no base")
	}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.ApplyDelete(model.EntityAttachment, a.ID, 9) }); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM attachments WHERE id = ? AND deleted = 1 AND rev = 9`, a.ID); n != 1 {
		t.Fatal("delete not applied")
	}
	err := db.Update(ctx, func(tx *Tx) error {
		ids, err := tx.LocalIDs(model.EntityAttachment)
		if err != nil || ids[a.ID] != 9 {
			t.Errorf("LocalIDs = %v, %v", ids, err)
		}
		return tx.SetRev(model.EntityAttachment, a.ID, 10)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPullAndSnapshotCarryAttachments(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	nb := serverNotebook(t, db, "inbox") // 1
	it := newItem(nb.ID, model.TypeNote, "x")
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.PutItem(it) }); err != nil { // 2
		t.Fatal(err)
	}
	c := serverCalendar(t, db, "cal")                                                       // 3
	if _, err := putDav(t, db, c, "e.ics", davEvent("e", "20261208T100000Z")); err != nil { // 4
		t.Fatal(err)
	}
	a := newAttachment(it.ID, "a.png", hash("a")) // 5
	putAttachment(t, db, a)
	objs, more, err := db.Changes(ctx, 4, 10)
	if err != nil || more || len(objs) != 1 || objs[0].Entity != model.EntityAttachment || objs[0].Rev != 5 {
		t.Fatalf("Changes = %+v, %v, %v", objs, more, err)
	}
	var order []model.Entity
	if _, err := db.Snapshot(ctx, func(o Object) error { order = append(order, o.Entity); return nil }); err != nil {
		t.Fatal(err)
	}
	want := []model.Entity{model.EntityCollection, model.EntityCollection, model.EntityItem, model.EntityAttachment, model.EntityDav}
	if len(order) != len(want) {
		t.Fatalf("snapshot order %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("snapshot order %v, want %v", order, want)
		}
	}
}

func TestPurgeAttachmentTombstonesAndBlobRefs(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	keep := newAttachment(model.NewID(), "keep.png", hash("a"))
	gone := newAttachment(model.NewID(), "gone.png", hash("b"))
	putAttachment(t, db, keep)
	putAttachment(t, db, gone)
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.DeleteAttachment(gone.ID) }); err != nil {
		t.Fatal(err)
	}
	refs, err := db.BlobRefs(ctx)
	if err != nil || !refs[hash("a")] || !refs[hash("b")] {
		t.Fatalf("before purge: a tombstone keeps its file: %v, %v", refs, err)
	}
	s, err := db.Purge(ctx, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if s.Attachments != 1 || s.Horizon != 3 {
		t.Fatalf("purge %+v", s)
	}
	refs, _ = db.BlobRefs(ctx)
	if !refs[hash("a")] || refs[hash("b")] {
		t.Fatalf("after purge: %v", refs)
	}
}

func TestOrphanAttachmentsAndPrefix(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	nb := newNotebook(t, db, "inbox")
	it := newItem(nb.ID, model.TypeNote, "x")
	put(t, db, it)
	owned := newAttachment(it.ID, "a.png", hash("a"))
	orphan := newAttachment(model.NewID(), "b.png", hash("b"))
	// Made in the same millisecond, two IDs share far more than the prefix
	// looked up below (monotonic ULIDs): give the orphan another time.
	orphan.ID = model.NewIDAt(time.Now().Add(-time.Hour))
	putAttachment(t, db, owned)
	putAttachment(t, db, orphan)
	got, err := db.OrphanAttachments(ctx)
	if err != nil || len(got) != 1 || got[0].ID != orphan.ID {
		t.Fatalf("OrphanAttachments = %+v, %v", got, err)
	}
	got, err = db.AttachmentsByPrefix(ctx, strings.ToLower(owned.ID[:20]))
	if err != nil || len(got) != 1 || got[0].ID != owned.ID {
		t.Fatalf("AttachmentsByPrefix = %+v, %v", got, err)
	}
	all, _ := db.Attachments(ctx)
	if len(all) != 2 {
		t.Fatalf("Attachments = %d", len(all))
	}
}

func TestCheckFindsAttachmentLogProblem(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	putAttachment(t, db, newAttachment(model.NewID(), "a.png", hash("a")))
	if _, err := db.Exec(`UPDATE attachments SET rev = rev + 5`); err != nil {
		t.Fatal(err)
	}
	f := checkFailures(t, db)
	if !strings.Contains(f["change log"], "attachment ") {
		t.Fatalf("failures %v", f)
	}
}
