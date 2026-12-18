package synctest

import (
	"fmt"
	"testing"
	"time"

	"life/core/model"
	"life/core/store"
)

// serverEntries writes entries on the server as its feed reader does.
func serverEntries(t *testing.T, s *Server, feedID string, keys ...string) []*model.Entry {
	t.Helper()
	var out []*model.Entry
	err := s.DB.ServerUpdate(ctx, func(tx *store.Tx) error {
		for i, k := range keys {
			at := model.Timestamp{Time: time.Now().UTC().Add(time.Duration(i) * time.Minute).Truncate(time.Millisecond)}
			e := &model.Entry{ID: model.NewID(), FeedID: feedID, Key: k, URL: "https://site.example/" + k, Title: "Entry " + k,
				Published: at, Updated: at, Created: at, Summary: "<p>" + k + "</p>"}
			if err := tx.PutEntry(e); err != nil {
				return err
			}
			out = append(out, e)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mark(t *testing.T, c *Client, id string, read, starred bool) {
	t.Helper()
	if err := c.DB.Update(ctx, func(tx *store.Tx) error {
		return tx.SetEntryState(model.EntryState{ID: id, Read: read, Starred: starred})
	}); err != nil {
		t.Fatalf("%s: mark %s: %v", c.Name, id, err)
	}
}

// entriesOf is every live entry of a database: its title, state and rev.
func entriesOf(t *testing.T, db *store.DB) map[string]string {
	t.Helper()
	es, err := db.Entries(ctx, store.EntryFilter{})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range es {
		out[e.ID] = fmt.Sprintf("%s read=%v starred=%v rev=%d", e.Title, e.Read, e.Starred, e.Rev)
	}
	return out
}

func requireEntriesConverged(t *testing.T, s *Server, clients ...*Client) {
	t.Helper()
	want := entriesOf(t, s.DB)
	for _, c := range clients {
		got := entriesOf(t, c.DB)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: entries\n got  %v\n want %v", c.Name, got, want)
		}
		if ob, _ := c.DB.Outbox(ctx); len(ob) != 0 {
			t.Errorf("%s: %d outbox rows left", c.Name, len(ob))
		}
	}
}

// Feed entries reach every device; read and starred merge per flag; the
// server's content changes and removals win (decision 0116).
func TestFeedEntries(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "laptop", nil), s.NewClient(t, "phone", nil)
	feed := a.NewItem(t, model.TypeFeed, "Site", "")
	a.Edit(t, feed.ID, func(it *model.Item) { it.Meta.(*model.FeedMeta).URL = "https://site.example/feed" })
	a.Sync(t)
	es := serverEntries(t, s, feed.ID, "one", "two", "three")
	a.Sync(t)
	b.Sync(t)
	requireEntriesConverged(t, s, a, b)
	if n := len(entriesOf(t, b.DB)); n != 3 {
		t.Fatalf("phone has %d entries", n)
	}

	// Both devices change flags offline: each flag merges on its own.
	mark(t, a, es[0].ID, true, false) // laptop reads one
	mark(t, b, es[0].ID, false, true) // phone stars one
	mark(t, b, es[1].ID, true, false) // phone reads two
	a.Sync(t)
	r := b.Sync(t)
	if r.Merged == 0 {
		t.Error("phone did not merge")
	}
	a.Sync(t)
	requireEntriesConverged(t, s, a, b)
	if got, _ := a.DB.Entry(ctx, es[0].ID); !got.Read || !got.Starred {
		t.Errorf("one: read %v starred %v, want both", got.Read, got.Starred)
	}
	if got, _ := s.DB.Entry(ctx, es[1].ID); !got.Read {
		t.Error("two not read on the server")
	}

	// The server rewrites an entry while the laptop unreads it: the
	// content is the server's, the flag the laptop's.
	mark(t, a, es[0].ID, false, true)
	err := s.DB.ServerUpdate(ctx, func(tx *store.Tx) error {
		e, _ := tx.EntryAny(es[0].ID)
		e.Title = "One, corrected"
		return tx.PutEntry(e)
	})
	if err != nil {
		t.Fatal(err)
	}
	a.Sync(t)
	b.Sync(t)
	requireEntriesConverged(t, s, a, b)
	if got, _ := b.DB.Entry(ctx, es[0].ID); got.Title != "One, corrected" || got.Read || !got.Starred {
		t.Errorf("one after both changed it: %+v", got)
	}

	// The server removes an entry the phone just starred: it is gone.
	mark(t, b, es[2].ID, false, true)
	if err := s.DB.ServerUpdate(ctx, func(tx *store.Tx) error { return tx.DeleteEntry(es[2].ID) }); err != nil {
		t.Fatal(err)
	}
	b.Sync(t)
	a.Sync(t)
	requireEntriesConverged(t, s, a, b)
	if _, err := b.DB.EntryAny(ctx, es[2].ID); err == nil {
		t.Error("removed entry still on the phone")
	}

	// A new device gets the live entries from its first snapshot, and the
	// tombstones' purge makes no difference to it.
	if _, err := s.DB.Purge(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	c := s.NewClient(t, "tablet", nil)
	c.Sync(t)
	requireEntriesConverged(t, s, a, b, c)
	// An old cursor below the purge horizon resyncs and drops what is gone.
	a.Sync(t)
	requireEntriesConverged(t, s, a)
	requireConverged(t, s, a, b, c)
}
