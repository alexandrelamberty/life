package synctest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"life/core/attachfiles"
	"life/core/blobs"
	"life/core/model"
	"life/core/store"
	lsync "life/core/sync"
	"life/server/api"
)

// An attachment's bytes reach the server before its row; another device
// gets the row at once and the bytes when it opens the file.
func TestAttachmentSyncsWithItsBytes(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	it := a.NewItem(t, model.TypeNote, "Trip", "")
	att := a.Attach(t, it.ID, "map.png", []byte("PNG map"))
	r := a.Sync(t)
	if r.Uploaded != 1 || r.Pushed != 3 { // notebook, item, attachment
		t.Fatalf("a: %+v", r)
	}
	if err := s.Blobs.Verify(att.SHA256); err != nil {
		t.Fatalf("server file: %v", err)
	}
	b.Sync(t)
	requireConverged(t, s, a, b)
	if ok, _ := b.Blobs.Has(att.SHA256); ok {
		t.Fatal("b downloaded the file before opening it")
	}
	if err := b.Engine.Fetch(ctx, att.SHA256); err != nil {
		t.Fatal(err)
	}
	if err := b.Blobs.Verify(att.SHA256); err != nil {
		t.Fatal(err)
	}

	// The same bytes attached again are not uploaded again.
	a.Attach(t, it.ID, "copy.png", []byte("PNG map"))
	if r := a.Sync(t); r.Uploaded != 0 || r.Pushed != 1 {
		t.Fatalf("second attach: %+v", r)
	}
}

func TestAttachmentDownloadAll(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	b.Engine.DownloadAll = true
	it := a.NewItem(t, model.TypeNote, "Trip", "")
	att := a.Attach(t, it.ID, "map.png", []byte("PNG map"))
	a.Sync(t)
	if r := b.Sync(t); r.Downloaded != 1 {
		t.Fatalf("b: %+v", r)
	}
	if err := b.Blobs.Verify(att.SHA256); err != nil {
		t.Fatal(err)
	}
	if r := b.Sync(t); r.Downloaded != 0 {
		t.Fatalf("second sync downloaded again: %+v", r)
	}
}

func TestAttachmentDeletes(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	it := a.NewItem(t, model.TypeNote, "Trip", "")
	one := a.Attach(t, it.ID, "one.png", []byte("1"))
	two := a.Attach(t, it.ID, "two.png", []byte("2"))
	syncAll(t, a, b)

	// Deleted on both devices offline, and deleted on one only.
	a.DeleteAttachment(t, one.ID)
	b.DeleteAttachment(t, one.ID)
	b.DeleteAttachment(t, two.ID)
	syncAll(t, a, b)
	requireConverged(t, s, a, b)
	if as, _ := a.DB.Attachments(ctx); len(as) != 0 {
		t.Fatalf("a still has %d attachments", len(as))
	}
	for _, c := range []*Client{a, b} {
		if st, _ := c.DB.OutboxStats(ctx); st.Rejected != 0 {
			t.Errorf("%s: %d rejected", c.Name, st.Rejected)
		}
	}
}

// A row whose bytes are not on this device waits in the outbox, with an
// error, until they are.
func TestAttachmentWithoutLocalFileWaits(t *testing.T) {
	s := NewServer(t)
	a := s.NewClient(t, "a", nil)
	it := a.NewItem(t, model.TypeNote, "Trip", "")
	att := a.Attach(t, it.ID, "map.png", []byte("PNG map"))
	if err := os.Remove(a.Blobs.Path(att.SHA256)); err != nil {
		t.Fatal(err)
	}
	r := a.Sync(t)
	if r.Pending != 1 || len(r.Notices) == 0 {
		t.Fatalf("report %+v", r)
	}
	ob, _ := a.DB.Outbox(ctx)
	if len(ob) != 1 || ob[0].Rejected || ob[0].LastError == "" {
		t.Fatalf("outbox %+v", ob)
	}
	if _, _, err := a.Blobs.Put(strings.NewReader("PNG map"), att.SHA256); err != nil {
		t.Fatal(err)
	}
	if r := a.Sync(t); r.Pending != 0 {
		t.Fatalf("after the file is back: %+v", r)
	}
	requireConverged(t, s, a)
}

// lyingTransport claims the server has bytes it does not have, once: the
// server then refuses the row with code "blob", and the engine uploads and
// pushes again in the same sync.
type lyingTransport struct {
	lsync.Transport
	lies int
}

func (l *lyingTransport) HasBlob(ctx context.Context, sum string) (bool, error) {
	if l.lies > 0 {
		l.lies--
		return true, nil
	}
	return l.Transport.HasBlob(ctx, sum)
}

func TestAttachmentRejectedForMissingBytesIsRetried(t *testing.T) {
	s := NewServer(t)
	a := s.NewClient(t, "a", nil)
	a.Engine.T = &lyingTransport{Transport: a.Engine.T, lies: 1}
	it := a.NewItem(t, model.TypeNote, "Trip", "")
	att := a.Attach(t, it.ID, "map.png", []byte("PNG map"))
	r := a.Sync(t)
	if r.Pending != 0 || r.Rejected != 0 || r.Uploaded != 1 {
		t.Fatalf("report %+v", r)
	}
	if err := s.Blobs.Verify(att.SHA256); err != nil {
		t.Fatal(err)
	}
	requireConverged(t, s, a)
}

// A server restored from a backup whose file folder is older than its
// database: clients upload the files it lacks (decision 0032).
func TestEpochChangeReuploadsFiles(t *testing.T) {
	s := NewServer(t)
	a := s.NewClient(t, "a", nil)
	it := a.NewItem(t, model.TypeNote, "Trip", "")
	att := a.Attach(t, it.ID, "map.png", []byte("PNG map"))
	a.Sync(t)
	backup := filepath.Join(t.TempDir(), "backup.db")
	if _, err := s.DB.Exec(`VACUUM INTO ?`, backup); err != nil {
		t.Fatal(err)
	}
	restored, err := store.Open(ctx, backup, store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	restored.Exec(`UPDATE server_meta SET value = ? WHERE key = 'epoch'`, model.NewID())
	bs := blobs.New(filepath.Join(t.TempDir(), "blobs"), 0) // the files were not restored
	s2 := &Server{DB: restored, Blobs: bs, API: api.New(restored, api.Options{Version: "test", Blobs: bs})}
	a2 := s2.adopt(t, a)
	a2.Blobs, a2.Engine.Blobs = a.Blobs, a.Blobs
	r := a2.Sync(t)
	if r.Resync != "epoch" || r.Uploaded != 1 {
		t.Fatalf("report %+v", r)
	}
	if err := bs.Verify(att.SHA256); err != nil {
		t.Fatal(err)
	}
	b := s2.NewClient(t, "b", nil)
	b.Sync(t)
	if err := b.Engine.Fetch(ctx, att.SHA256); err != nil {
		t.Fatal(err)
	}
	requireConverged(t, s2, a2, b)
}

func TestFetchUnknownFile(t *testing.T) {
	s := NewServer(t)
	a := s.NewClient(t, "a", nil)
	if err := a.Engine.Fetch(ctx, blobs.Sum([]byte("nobody has this"))); !errors.Is(err, lsync.ErrNoBlob) {
		t.Fatalf("Fetch = %v, want ErrNoBlob", err)
	}
	a.Faults = NewFaults(1)
	a.Faults.Offline = true
	a.Engine.T.(*lsync.HTTP).Client.Transport.(*roundTripper).faults = a.Faults
	if err := a.Engine.Fetch(ctx, blobs.Sum([]byte("x"))); !errors.Is(err, ErrNetwork) {
		t.Fatalf("offline Fetch = %v, want a network error", err)
	}
}

// Deleting or replacing an attachment removes its bytes everywhere
// (decision 0144): at once where it is done, on the other devices with
// their next sync, on the server with its daily cleanup.
func TestAttachmentDeleteRemovesTheBytes(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	b.Engine.DownloadAll = true
	b.Engine.OpenDir = t.TempDir()
	it := a.NewItem(t, model.TypeNote, "Vault", "")
	secret := a.Attach(t, it.ID, "db.json", []byte("hunter2"))
	drop := a.Attach(t, it.ID, "drop.txt", []byte("drop"))
	syncAll(t, a, b)
	opened := filepath.Join(b.Engine.OpenDir, secret.ID)
	os.MkdirAll(opened, 0o700)

	a.Items.Blobs = a.Blobs
	if _, err := a.Items.ReplaceAttachment(ctx, secret.ID, "db.json", strings.NewReader("dummy")); err != nil {
		t.Fatal(err)
	}
	if err := a.Items.RemoveAttachment(ctx, drop.ID, true); err != nil {
		t.Fatal(err)
	}
	for _, sum := range []string{secret.SHA256, drop.SHA256} {
		if ok, _ := a.Blobs.Has(sum); ok {
			t.Error("a kept the bytes")
		}
		if ok, _ := b.Blobs.Has(sum); !ok {
			t.Error("b had no copy to begin with")
		}
	}
	syncAll(t, a, b)
	requireConverged(t, s, a, b)
	old := time.Now().Add(-48 * time.Hour)
	for _, sum := range []string{secret.SHA256, drop.SHA256} {
		if ok, _ := b.Blobs.Has(sum); ok {
			t.Error("b kept the bytes after its sync")
		}
		os.Chtimes(s.Blobs.Path(sum), old, old)
	}
	if _, err := os.Stat(opened); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("b kept the opened copy: %v", err)
	}
	n, err := attachfiles.Files{DB: s.DB, Blobs: s.Blobs}.Sweep(ctx, 24*time.Hour, time.Now())
	if err != nil || n != 2 {
		t.Fatalf("server cleanup removed %d, %v; want 2", n, err)
	}
}

// The answer to a put is lost, then the attachment is deleted: the put goes
// again with its file, the delete after it, and the file goes at the end.
func TestAttachmentDeletedWhileItsPutIsInFlight(t *testing.T) {
	s := NewServer(t)
	f := NewFaults(1)
	a := s.NewClient(t, "a", f)
	a.Items.Blobs = a.Blobs
	it := a.NewItem(t, model.TypeNote, "Trip", "")
	a.Sync(t)
	att := a.Attach(t, it.ID, "map.png", []byte("PNG map"))
	f.DropResponse = 1
	if _, err := a.Engine.Sync(ctx, false); err == nil {
		t.Fatal("no fault")
	}
	ob, _ := a.DB.Outbox(ctx)
	ids := []string{}
	for _, o := range ob {
		ids = append(ids, o.OpID)
	}
	if err := a.DB.MarkAttempt(ctx, ids); err != nil {
		t.Fatal(err)
	}
	f.DropResponse = 0
	if err := a.Items.RemoveAttachment(ctx, att.ID, true); err != nil {
		t.Fatal(err)
	}
	if ok, _ := a.Blobs.Has(att.SHA256); !ok {
		t.Fatal("the file of an unsent put went")
	}
	if r := a.Sync(t); r.Pending != 0 || len(r.Notices) != 0 {
		t.Fatalf("report %+v", r)
	}
	requireConverged(t, s, a)
	if ok, _ := a.Blobs.Has(att.SHA256); ok {
		t.Fatal("the file stayed after the delete was sent")
	}
}
