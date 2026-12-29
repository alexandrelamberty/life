package attachfiles_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"life/core/attachfiles"
	"life/core/blobs"
	"life/core/items"
	"life/core/model"
	"life/core/store"
)

var ctx = context.Background()

func setup(t *testing.T) (*items.Service, attachfiles.Files, *model.Item) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(ctx, filepath.Join(dir, "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := items.New(db, "inbox")
	s.Blobs = blobs.New(filepath.Join(dir, "blobs"), 0)
	s.OpenDir = filepath.Join(dir, "open")
	it, err := s.NewItem(model.TypeNote)
	if err != nil {
		t.Fatal(err)
	}
	it.Title = "Files"
	if err := s.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	return s, attachfiles.Files{DB: db, Blobs: s.Blobs, OpenDir: s.OpenDir}, it
}

func attach(t *testing.T, s *items.Service, it *model.Item, name, data string) *model.Attachment {
	t.Helper()
	a, err := s.Attach(ctx, it.ID, name, strings.NewReader(data), true)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func has(t *testing.T, bs *blobs.Store, sum string) bool {
	t.Helper()
	ok, err := bs.Has(sum)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestDeleteRemovesTheFile(t *testing.T) {
	s, _, it := setup(t)
	one, two := attach(t, s, it, "one.txt", "same"), attach(t, s, it, "two.txt", "same")
	other := attach(t, s, it, "other.txt", "other")
	opened := filepath.Join(s.OpenDir, one.ID, "one.txt")
	os.MkdirAll(filepath.Dir(opened), 0o700)
	os.WriteFile(opened, []byte("same"), 0o600)

	if err := s.RemoveAttachment(ctx, one.ID, true); err != nil {
		t.Fatal(err)
	}
	if !has(t, s.Blobs, one.SHA256) {
		t.Fatal("removed a file another attachment has")
	}
	if _, err := os.Stat(filepath.Dir(opened)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the opened copy stayed: %v", err)
	}
	if err := s.RemoveAttachment(ctx, two.ID, false); err != nil {
		t.Fatal(err)
	}
	if has(t, s.Blobs, two.SHA256) {
		t.Fatal("the file stayed after its last attachment was deleted")
	}
	if !has(t, s.Blobs, other.SHA256) {
		t.Fatal("another file went")
	}
}

func TestReplaceRemovesTheOldFile(t *testing.T) {
	s, _, it := setup(t)
	old := attach(t, s, it, "db.json", "hunter2")
	n, err := s.ReplaceAttachment(ctx, old.ID, "db.json", strings.NewReader("dummy"))
	if err != nil {
		t.Fatal(err)
	}
	if has(t, s.Blobs, old.SHA256) || !has(t, s.Blobs, n.SHA256) {
		t.Fatal("want the new file only")
	}
	// A new name, the same content: the file stays.
	r, err := s.ReplaceAttachment(ctx, n.ID, "renamed.json", strings.NewReader("dummy"))
	if err != nil {
		t.Fatal(err)
	}
	if !has(t, s.Blobs, r.SHA256) {
		t.Fatal("renaming removed the file")
	}
}

// A put already sent, whose answer never came, is sent again and needs its
// file: it stays until that is settled.
func TestUnsentPutKeepsTheFile(t *testing.T) {
	s, f, it := setup(t)
	a := attach(t, s, it, "a.txt", "a")
	ob, _ := s.DB.Outbox(ctx)
	if err := s.DB.MarkAttempt(ctx, []string{ob[len(ob)-1].OpID, ob[len(ob)-2].OpID}); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveAttachment(ctx, a.ID, true); err != nil {
		t.Fatal(err)
	}
	if !has(t, s.Blobs, a.SHA256) {
		t.Fatal("removed a file an unsent change needs")
	}
	s.DB.Update(ctx, func(tx *store.Tx) error { return tx.DropOutboxFor(model.EntityAttachment, a.ID) })
	if err := f.Drop(ctx, a); err != nil || has(t, s.Blobs, a.SHA256) {
		t.Fatalf("Drop = %v; the file is still there", err)
	}
}

func TestSweep(t *testing.T) {
	s, f, it := setup(t)
	now := time.Now()
	put := func(data string, age time.Duration) string {
		sum, _, err := s.Blobs.Put(strings.NewReader(data), "")
		if err != nil {
			t.Fatal(err)
		}
		os.Chtimes(s.Blobs.Path(sum), now.Add(-age), now.Add(-age))
		return sum
	}
	live := attach(t, s, it, "live.txt", "live")
	os.Chtimes(s.Blobs.Path(live.SHA256), now.Add(-48*time.Hour), now.Add(-48*time.Hour))
	old, fresh := put("old", 48*time.Hour), put("fresh", time.Hour)
	gone := model.NewID()
	for _, name := range []string{live.ID, gone, "notes"} {
		os.MkdirAll(filepath.Join(s.OpenDir, name), 0o700)
	}
	n, err := f.Sweep(ctx, 24*time.Hour, now)
	if err != nil || n != 1 {
		t.Fatalf("Sweep = %d, %v; want 1", n, err)
	}
	if has(t, s.Blobs, old) || !has(t, s.Blobs, fresh) || !has(t, s.Blobs, live.SHA256) {
		t.Error("want the old unused file gone, the others kept")
	}
	for name, want := range map[string]bool{live.ID: true, gone: false, "notes": true} {
		if _, err := os.Stat(filepath.Join(s.OpenDir, name)); (err == nil) != want {
			t.Errorf("opened copy %s kept = %v, want %v", name, err == nil, want)
		}
	}
}

// Attaching and deleting the same content at the same time never leaves a
// live attachment without its file.
func TestAttachWhileDeleting(t *testing.T) {
	s, _, it := setup(t)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 15 {
				a, err := s.Attach(ctx, it.ID, "a.txt", strings.NewReader("same"), false)
				if errors.Is(err, items.ErrFileRemoved) {
					continue
				}
				if err != nil {
					t.Error(err)
					return
				}
				if i%3 != 0 {
					if err := s.RemoveAttachment(ctx, a.ID, false); err != nil {
						t.Error(err)
					}
				}
			}
		}()
	}
	wg.Wait()
	list, err := s.Attachments(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range list {
		if err := s.Blobs.Verify(a.SHA256); err != nil {
			t.Fatalf("a live attachment lost its file: %v", err)
		}
	}
}
