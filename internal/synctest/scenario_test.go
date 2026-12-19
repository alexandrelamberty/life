package synctest

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"life/core/model"
	"life/core/store"
	lsync "life/core/sync"
	"life/server/api"
)

var ctx = context.Background()

// requireConverged checks that every client holds the server's state.
func requireConverged(t *testing.T, s *Server, clients ...*Client) {
	t.Helper()
	want := Snapshot(t, s.DB)
	for _, c := range clients {
		got := Snapshot(t, c.DB)
		for id, w := range want.Items {
			g, ok := got.Items[id]
			if !ok {
				t.Errorf("%s: item %s (%q) missing", c.Name, id, w.DisplayTitle())
				continue
			}
			if !reflect.DeepEqual(g, w) {
				gj, _ := json.Marshal(g)
				wj, _ := json.Marshal(w)
				t.Errorf("%s: item %s differs:\n got  %s\n want %s", c.Name, id, gj, wj)
			}
		}
		for id, g := range got.Items {
			if _, ok := want.Items[id]; !ok {
				t.Errorf("%s: extra item %s (%q, rev %d)", c.Name, id, g.DisplayTitle(), g.Rev)
			}
		}
		for id, w := range want.Dav {
			g, ok := got.Dav[id]
			if !ok {
				t.Errorf("%s: DAV object %s (%s) missing", c.Name, id, w.Href)
				continue
			}
			if !reflect.DeepEqual(g, w) {
				gj, _ := json.Marshal(g)
				wj, _ := json.Marshal(w)
				t.Errorf("%s: DAV object %s differs:\n got  %s\n want %s", c.Name, id, gj, wj)
			}
		}
		for id, g := range got.Dav {
			if _, ok := want.Dav[id]; !ok {
				t.Errorf("%s: extra DAV object %s (%s, rev %d)", c.Name, id, g.Href, g.Rev)
			}
		}
		for id, w := range want.Attachments {
			if g, ok := got.Attachments[id]; !ok || g != w {
				t.Errorf("%s: attachment %s: got %+v, want %+v", c.Name, id, g, w)
			}
		}
		for id := range got.Attachments {
			if _, ok := want.Attachments[id]; !ok {
				t.Errorf("%s: extra attachment %s", c.Name, id)
			}
		}
		if len(got.Collections) != len(want.Collections) {
			t.Errorf("%s: %d collections, server has %d", c.Name, len(got.Collections), len(want.Collections))
		}
		for id, w := range want.Collections {
			if g, ok := got.Collections[id]; !ok || !reflect.DeepEqual(g, w) {
				t.Errorf("%s: collection %s: got %+v, want %+v", c.Name, id, g, w)
			}
		}
		if st, _ := c.DB.OutboxStats(ctx); st.Pending != 0 {
			ob, _ := c.DB.Outbox(ctx)
			t.Errorf("%s: %d outbox rows left: %+v", c.Name, st.Pending, ob)
		}
	}
}

func syncAll(t *testing.T, clients ...*Client) {
	t.Helper()
	for range 2 {
		for _, c := range clients {
			c.Sync(t)
		}
	}
}

func TestTwoDevicesConverge(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	it := a.NewItem(t, model.TypeNote, "Plan", "one\ntwo\nthree\nfour")
	if r := a.Sync(t); r.Resync != "first" || r.Pushed != 2 {
		t.Fatalf("first sync: %+v", r)
	}
	if r := b.Sync(t); r.Pulled != 2 {
		t.Fatalf("b first sync: %+v", r)
	}
	// Offline edits of different fields and different lines.
	a.Edit(t, it.ID, func(it *model.Item) { it.Body = "ONE\ntwo\nthree\nfour"; it.Tags = []string{"x"} })
	b.Edit(t, it.ID, func(it *model.Item) { it.Title = "Plan B"; it.Body = "one\ntwo\nthree\nFOUR"; it.Tags = []string{"y"} })
	a.Sync(t)
	r := b.Sync(t)
	if r.Merged != 1 || r.Conflicts != 0 || r.ConflictCopies != 0 {
		t.Errorf("b merge: %+v", r)
	}
	a.Sync(t)
	requireConverged(t, s, a, b)
	got, _ := a.DB.Item(ctx, it.ID)
	if got.Title != "Plan B" || got.Body != "ONE\ntwo\nthree\nFOUR" || !slices.Equal(got.Tags, []string{"x", "y"}) {
		t.Errorf("merged: %q %q %v", got.Title, got.Body, got.Tags)
	}
}

// Each device creates the default notebook offline: one survives.
func TestDefaultNotebookAdopted(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	a.NewItem(t, model.TypeMemo, "", "from a")
	b.NewItem(t, model.TypeMemo, "", "from b")
	syncAll(t, a, b)
	requireConverged(t, s, a, b)
	cs, _ := b.DB.Collections(ctx, model.KindNotebook)
	if len(cs) != 1 || cs[0].Slug != "inbox" {
		t.Fatalf("notebooks %+v", cs)
	}
	if its, _ := b.DB.Items(ctx, store.ItemFilter{CollectionID: cs[0].ID}); len(its) != 2 {
		t.Errorf("inbox holds %d items", len(its))
	}
}

func TestFieldConflictRemoteWins(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	it := a.NewItem(t, model.TypeNote, "Old", "")
	syncAll(t, a, b)
	a.Edit(t, it.ID, func(it *model.Item) { it.Title = "From A" })
	b.Edit(t, it.ID, func(it *model.Item) { it.Title = "From B" })
	a.Sync(t)
	r := b.Sync(t)
	if r.Conflicts != 1 || len(r.Notices) == 0 {
		t.Errorf("report %+v", r)
	}
	a.Sync(t)
	requireConverged(t, s, a, b)
	got, _ := b.DB.Item(ctx, it.ID)
	if got.Title != "From A" {
		t.Errorf("title %q: the server's (first pushed) value wins", got.Title)
	}
	cs, _ := b.DB.Conflicts(ctx, false)
	if len(cs) != 1 || !strings.Contains(string(cs[0].LosingVersion), "From B") {
		t.Errorf("conflicts %+v", cs)
	}
}

func TestBodyConflictCopy(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	it := a.NewItem(t, model.TypeNote, "Shared", "line")
	syncAll(t, a, b)
	a.Edit(t, it.ID, func(it *model.Item) { it.Body = "line from a" })
	b.Edit(t, it.ID, func(it *model.Item) { it.Body = "line from b" })
	a.Sync(t)
	if r := b.Sync(t); r.ConflictCopies != 1 {
		t.Fatalf("report %+v", r)
	}
	a.Sync(t)
	requireConverged(t, s, a, b)
	got, _ := a.DB.Item(ctx, it.ID)
	if got.Body != "line from a" {
		t.Errorf("original keeps the remote body, got %q", got.Body)
	}
	copies, _ := a.DB.Items(ctx, store.ItemFilter{Tags: []string{"conflict"}})
	if len(copies) != 1 || copies[0].Body != "line from b" || !strings.HasPrefix(copies[0].Title, "Shared (conflict b ") ||
		len(copies[0].Links) != 1 || copies[0].Links[0].ItemID != it.ID {
		t.Fatalf("copies %+v", copies)
	}
	if strings.Contains(copies[0].Body, "<<<<<<<") || strings.Contains(got.Body, "<<<<<<<") {
		t.Error("conflict markers written")
	}
}

func TestLocalEditBeatsRemoteDelete(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	it := a.NewItem(t, model.TypeNote, "Keep me", "")
	syncAll(t, a, b)
	if err := a.Items.Delete(ctx, it.ID); err != nil {
		t.Fatal(err)
	}
	b.Edit(t, it.ID, func(it *model.Item) { it.Body = "edited" })
	a.Sync(t)
	r := b.Sync(t)
	if len(r.Notices) == 0 || !strings.Contains(r.Notices[0], "restored") {
		t.Errorf("notices %v", r.Notices)
	}
	a.Sync(t)
	requireConverged(t, s, a, b)
	if got, err := a.DB.Item(ctx, it.ID); err != nil || got.Body != "edited" {
		t.Errorf("item on a: %+v %v", got, err)
	}
}

func TestRemoteEditBeatsLocalDelete(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	it := a.NewItem(t, model.TypeNote, "Keep me", "")
	syncAll(t, a, b)
	a.Edit(t, it.ID, func(it *model.Item) { it.Body = "edited" })
	a.Sync(t)
	if err := b.Items.Delete(ctx, it.ID); err != nil {
		t.Fatal(err)
	}
	r := b.Sync(t)
	if len(r.Notices) == 0 || !strings.Contains(r.Notices[0], "kept the edited version") {
		t.Errorf("notices %v", r.Notices)
	}
	requireConverged(t, s, a, b)
	if _, err := b.DB.Item(ctx, it.ID); err != nil {
		t.Error("item not back on b")
	}
}

func TestBothDeleted(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	it := a.NewItem(t, model.TypeNote, "Bye", "")
	syncAll(t, a, b)
	a.Items.Delete(ctx, it.ID)
	b.Items.Delete(ctx, it.ID)
	syncAll(t, a, b)
	requireConverged(t, s, a, b)
	if _, err := s.DB.Item(ctx, it.ID); !errors.Is(err, store.ErrNotFound) {
		t.Error("item still live on the server")
	}
}

// A lost answer: the server applied the push, the client does not know.
// The next sync replays the op idempotently; nothing is merged or doubled.
func TestLostResponseIsIdempotent(t *testing.T) {
	s := NewServer(t)
	f := NewFaults(1)
	a := s.NewClient(t, "a", f)
	it := a.NewItem(t, model.TypeNote, "Once", "")
	a.Sync(t)
	a.Edit(t, it.ID, func(it *model.Item) { it.Title = "Twice?" })
	f.DropResponse = 1
	if _, err := a.Engine.Sync(ctx, false); err == nil {
		t.Fatal("sync succeeded with every answer lost")
	}
	f.DropResponse = 0
	before, _ := s.DB.MaxRev(ctx)
	a.Edit(t, it.ID, func(it *model.Item) { it.Body = "newer" }) // a second row on top of the in-flight one
	r := a.Sync(t)
	if r.Conflicts != 0 || r.ConflictCopies != 0 {
		t.Errorf("report %+v", r)
	}
	after, _ := s.DB.MaxRev(ctx)
	if after != before+1 {
		t.Errorf("server revs %d -> %d: want exactly one new change (the newer edit)", before, after)
	}
	requireConverged(t, s, a)
	got, _ := s.DB.Item(ctx, it.ID)
	if got.Title != "Twice?" || got.Body != "newer" {
		t.Errorf("server item %q %q", got.Title, got.Body)
	}
}

func TestLostRequestRetried(t *testing.T) {
	s := NewServer(t)
	f := NewFaults(2)
	a := s.NewClient(t, "a", f)
	a.NewItem(t, model.TypeMemo, "", "hello")
	f.Offline = true
	if _, err := a.Engine.Sync(ctx, false); !errors.Is(err, ErrNetwork) {
		t.Fatalf("offline sync: %v", err)
	}
	if v, _ := a.DB.SyncState(ctx, store.StateLastError); !strings.Contains(v, "network") {
		t.Errorf("last error %q", v)
	}
	f.Offline = false
	a.Sync(t)
	requireConverged(t, s, a)
}

// The cursor fell behind the tombstone retention: snapshot resync, and
// objects the server purged are deleted locally.
func TestGoneResync(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	gone := a.NewItem(t, model.TypeNote, "Gone", "")
	a.NewItem(t, model.TypeNote, "Stays", "")
	syncAll(t, a, b)
	a.Items.Delete(ctx, gone.ID)
	a.Sync(t)
	if _, err := s.DB.Purge(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if r := b.Sync(t); r.Resync != "gone" {
		t.Errorf("report %+v", r)
	}
	requireConverged(t, s, a, b)
	if _, err := b.DB.Item(ctx, gone.ID); !errors.Is(err, store.ErrNotFound) {
		t.Error("purged item still live on b")
	}
}

// The server is restored from an older backup: it gets a new epoch, and a
// client puts back what the backup lacks (decision 0016).
func TestEpochChangeRestoresNewerData(t *testing.T) {
	s := NewServer(t)
	a := s.NewClient(t, "a", nil)
	old := a.NewItem(t, model.TypeNote, "In backup", "")
	a.Sync(t)
	backup := filepath.Join(t.TempDir(), "backup.db")
	if _, err := s.DB.Exec(`VACUUM INTO ?`, backup); err != nil {
		t.Fatal(err)
	}
	newer := a.NewItem(t, model.TypeNote, "After backup", "")
	a.Edit(t, old.ID, func(it *model.Item) { it.Body = "edited after backup" })
	a.Sync(t)

	// Restore: the backup's rows, a new epoch (as the M4 restore procedure does).
	restored, err := store.Open(ctx, backup, store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	restored.Exec(`UPDATE server_meta SET value = ? WHERE key = 'epoch'`, model.NewID())
	s2 := &Server{DB: restored, API: api.New(restored, api.Options{Version: "test"})}
	a2 := s2.adopt(t, a)

	r := a2.Sync(t)
	if r.Resync != "epoch" {
		t.Fatalf("report %+v", r)
	}
	requireConverged(t, s2, a2)
	if got, err := restored.Item(ctx, newer.ID); err != nil || got.Title != "After backup" {
		t.Errorf("newer item not restored: %v", err)
	}
	if got, _ := restored.Item(ctx, old.ID); got.Body != "edited after backup" {
		t.Errorf("newer edit not restored: %q", got.Body)
	}
}

// adopt points an existing client at this server with a new device token.
func (s *Server) adopt(t *testing.T, c *Client) *Client {
	fresh := s.NewClient(t, c.Name, c.Faults)
	fresh.DB, fresh.Items = c.DB, c.Items
	fresh.Engine.DB = c.DB
	return fresh
}

// A notebook deleted on one device while another adds an item to it: the
// edit wins, the notebook stays.
func TestNotebookDeleteVersusNewItem(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	nb := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "work", DisplayName: "Work", Created: model.Now(), Updated: model.Now()}
	if err := a.DB.Update(ctx, func(tx *store.Tx) error { return tx.PutCollection(nb) }); err != nil {
		t.Fatal(err)
	}
	syncAll(t, a, b)
	if err := a.DB.Update(ctx, func(tx *store.Tx) error { return tx.DeleteCollection(nb.ID, model.Now()) }); err != nil {
		t.Fatal(err)
	}
	it, _ := b.Items.NewItem(model.TypeNote)
	it.Title = "In work"
	if err := b.Items.Save(ctx, it, "work"); err != nil {
		t.Fatal(err)
	}
	a.Sync(t)
	b.Sync(t)
	a.Sync(t)
	requireConverged(t, s, a, b)
	if c, err := a.DB.Collection(ctx, nb.ID); err != nil || c.Slug != "work" {
		t.Errorf("notebook on a: %+v %v", c, err)
	}
}

// The opposite order: the item reaches the server first, then the delete
// is refused (not_empty) and the notebook comes back on the deleting device.
func TestNotebookDeleteRefusedWhenNotEmpty(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	nb := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "work", DisplayName: "Work", Created: model.Now(), Updated: model.Now()}
	a.DB.Update(ctx, func(tx *store.Tx) error { return tx.PutCollection(nb) })
	syncAll(t, a, b)
	a.DB.Update(ctx, func(tx *store.Tx) error { return tx.DeleteCollection(nb.ID, model.Now()) })
	it, _ := b.Items.NewItem(model.TypeNote)
	it.Title = "In work"
	b.Items.Save(ctx, it, "work")
	b.Sync(t)
	r := a.Sync(t)
	if len(r.Notices) == 0 {
		t.Errorf("no notice: %+v", r)
	}
	requireConverged(t, s, a, b)
	if _, err := a.DB.Item(ctx, it.ID); err != nil {
		t.Error("item missing on a")
	}
}

func TestRejectedIsKeptAndReported(t *testing.T) {
	s := NewServer(t)
	s.API = api.New(s.DB, api.Options{Version: "test", ItemBodyBytes: 100}) // stricter than this client
	a := s.NewClient(t, "a", nil)
	it := a.NewItem(t, model.TypeNote, "Fine", "")
	a.Sync(t)
	a.Edit(t, it.ID, func(it *model.Item) { it.Body = strings.Repeat("x", 200) })
	r := a.Sync(t)
	if r.Rejected != 1 || r.Pending != 1 || len(r.Notices) != 1 || !strings.Contains(r.Notices[0], "rejected") {
		t.Fatalf("report %+v", r)
	}
	if st, _ := a.DB.OutboxStats(ctx); st.Rejected != 1 {
		t.Errorf("stats %+v", st)
	}
	// Sent once more while this device learns the server's version
	// (decision 0121), then kept until the server changes.
	if r := a.Sync(t); r.Rejected != 1 || r.Pending != 1 {
		t.Errorf("retry on first sight: %+v", r)
	}
	if r := a.Sync(t); r.Rejected != 0 || r.Pending != 1 || r.Pushed != 0 {
		t.Errorf("rejected row sent again: %+v", r)
	}
	// A new local change replaces the rejected row.
	a.Edit(t, it.ID, func(it *model.Item) { it.Body = "short" })
	if r := a.Sync(t); r.Pending != 0 || r.Pushed != 1 {
		t.Errorf("after fix: %+v", r)
	}
	requireConverged(t, s, a)
}

// A change an older server refused goes again once the server's version
// changes, and only then (decision 0121): the bookmarks imported before
// the server knew the type.
func TestRejectedRetriedAfterServerUpdate(t *testing.T) {
	s := NewServer(t)
	s.API = api.New(s.DB, api.Options{Version: "v1", ItemBodyBytes: 100}) // the older server
	a := s.NewClient(t, "a", nil)
	it := a.NewItem(t, model.TypeNote, "Long", strings.Repeat("x", 200))
	if r := a.Sync(t); r.Rejected != 1 || r.Pending != 1 {
		t.Fatalf("first push %+v", r)
	}
	// The first sync with rejected changes learns the version and tries
	// once more; then the same server is not asked again.
	if r := a.Sync(t); r.Rejected != 1 || r.Pending != 1 {
		t.Fatalf("retry on first sight %+v", r)
	}
	if v, _ := a.DB.SyncState(ctx, store.StateServerVersion); v != "v1" {
		t.Errorf("server version %q", v)
	}
	if r := a.Sync(t); r.Rejected != 0 || r.Pushed != 0 || r.Pending != 1 {
		t.Errorf("same server, sent again: %+v", r)
	}

	s.API = api.New(s.DB, api.Options{Version: "v2", Blobs: s.Blobs}) // updated: accepts it
	r := a.Sync(t)
	if r.Pushed != 1 || r.Pending != 0 || len(r.Notices) != 1 || !strings.Contains(r.Notices[0], "server was updated (v2): 1 rejected") {
		t.Fatalf("after the update %+v", r)
	}
	requireConverged(t, s, a)
	if _, err := s.DB.Item(ctx, it.ID); err != nil {
		t.Errorf("item not on the server: %v", err)
	}
	// Nothing rejected: no version check, the state stays.
	if r := a.Sync(t); r.Pushed != 0 || r.Pending != 0 {
		t.Errorf("idle %+v", r)
	}
}

func TestSyncLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sync.lock")
	l, err := lsync.TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lsync.TryLock(path); !errors.Is(err, lsync.ErrLocked) {
		t.Errorf("second lock: %v", err)
	}
	l.Unlock()
	l2, err := lsync.TryLock(path)
	if err != nil {
		t.Errorf("after unlock: %v", err)
	}
	l2.Unlock()
}
