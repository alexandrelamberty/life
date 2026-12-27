package store

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"life/core/model"
)

func newEntry(feedID, key string, published time.Time) *model.Entry {
	at := model.Timestamp{Time: published.UTC().Truncate(time.Millisecond)}
	return &model.Entry{ID: model.NewID(), FeedID: feedID, Key: key, URL: "https://example.org/" + key, Title: "Entry " + key,
		Published: at, Updated: at, Created: at, Summary: "<p>hi</p>",
		Enclosure: &model.EntryMedia{URL: "https://cdn.example.org/a.mp3", Type: "audio/mpeg", Length: 10}}
}

func serverFeed(t *testing.T, db *DB) *model.Item {
	t.Helper()
	nb := serverNotebook(t, db, "feeds")
	f := newItem(nb.ID, model.TypeFeed, "Feed")
	f.Meta.(*model.FeedMeta).URL = "https://example.org/feed"
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.PutItem(f) }); err != nil {
		t.Fatal(err)
	}
	return f
}

// The server writes entries with changes rows; pull and snapshot carry them;
// a removal keeps the key but drops the text; state changes log a change.
func TestEntriesServer(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	f := serverFeed(t, db)
	now := time.Now()
	a, b := newEntry(f.ID, "a", now.Add(-time.Hour)), newEntry(f.ID, "b", now)
	err := db.ServerUpdate(ctx, func(tx *Tx) error {
		if err := tx.PutEntry(a); err != nil {
			return err
		}
		return tx.PutEntry(b)
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.Rev == 0 || b.Rev <= a.Rev {
		t.Fatalf("revs %d %d", a.Rev, b.Rev)
	}
	got, err := db.Entry(ctx, a.ID)
	if err != nil || got.Enclosure == nil || got.Enclosure.Length != 10 || got.Title != "Entry a" {
		t.Fatalf("read back %+v, %v", got, err)
	}
	// Invalid: refused.
	bad := newEntry(f.ID, "", now)
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.PutEntry(bad) }); err == nil {
		t.Error("entry without key written")
	}

	// State on the server, then a re-read of the feed keeps it.
	if err := db.ServerUpdate(ctx, func(tx *Tx) error {
		return tx.SetEntryState(model.EntryState{ID: a.ID, Read: true, Starred: true})
	}); err != nil {
		t.Fatal(err)
	}
	a2 := *a
	a2.Title, a2.Read, a2.Starred = "Changed", false, false
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.PutEntry(&a2) }); err != nil {
		t.Fatal(err)
	}
	if got, _ := db.Entry(ctx, a.ID); got.Title != "Changed" || !got.Read || !got.Starred {
		t.Errorf("feed re-read lost the state: %+v", got)
	}

	objs, _, err := db.Changes(ctx, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	var entries int
	for _, o := range objs {
		if o.Entity == model.EntityEntry {
			entries++
		}
	}
	if entries != 2 {
		t.Errorf("pull: %d entries, want 2 (latest state each)", entries)
	}
	counts, _ := db.EntryCounts(ctx)
	if c := counts[f.ID]; c.Total != 2 || c.Unread != 1 {
		t.Errorf("counts %+v", c)
	}
	list, _ := db.Entries(ctx, EntryFilter{FeedIDs: []string{f.ID}, Unread: true})
	if len(list) != 1 || list[0].ID != b.ID {
		t.Errorf("unread list %+v", list)
	}

	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.DeleteEntry(b.ID) }); err != nil {
		t.Fatal(err)
	}
	tomb, err := db.EntryAny(ctx, b.ID)
	if err != nil || !tomb.Deleted || tomb.Summary != "" || tomb.Enclosure != nil || tomb.Key != "b" {
		t.Errorf("tombstone %+v, %v", tomb, err)
	}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error {
		return tx.SetEntryState(model.EntryState{ID: b.ID, Read: true})
	}); !errors.Is(err, ErrNotFound) {
		t.Errorf("state of a removed entry: %v", err)
	}
	var snap int
	if _, err := db.Snapshot(ctx, func(o Object) error {
		if o.Entity == model.EntityEntry {
			snap++
		}
		return nil
	}); err != nil || snap != 1 {
		t.Errorf("snapshot: %d live entries, %v", snap, err)
	}
	s, err := db.Purge(ctx, time.Now().Add(time.Hour))
	if err != nil || s.Entries != 1 {
		t.Errorf("purge %+v, %v", s, err)
	}
}

// A client applies entries, keeps no tombstones, and pushes only the state.
func TestEntriesClient(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	e := newEntry(model.NewID(), "k", time.Now())
	e.Rev = 7
	if err := db.Update(ctx, func(tx *Tx) error { return tx.ApplyEntry(e) }); err != nil {
		t.Fatal(err)
	}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutEntry(e) }); err == nil {
		t.Error("a client wrote an entry")
	}
	if err := db.Update(ctx, func(tx *Tx) error {
		return tx.SetEntryState(model.EntryState{ID: e.ID, Read: true})
	}); err != nil {
		t.Fatal(err)
	}
	ob, _ := db.Outbox(ctx)
	if len(ob) != 1 || ob[0].Entity != model.EntityEntry || ob[0].BaseRev != 7 {
		t.Fatalf("outbox %+v", ob)
	}
	var st model.EntryState
	if err := json.Unmarshal([]byte(ob[0].Payload), &st); err != nil || !st.Read || st.ID != e.ID {
		t.Errorf("payload %s", ob[0].Payload)
	}
	if len(ob[0].Payload) > 200 {
		t.Errorf("the payload carries more than the state: %s", ob[0].Payload)
	}
	// The same state again writes nothing more.
	if err := db.Update(ctx, func(tx *Tx) error {
		return tx.SetEntryState(model.EntryState{ID: e.ID, Read: true})
	}); err != nil {
		t.Fatal(err)
	}
	if ob, _ := db.Outbox(ctx); len(ob) != 1 {
		t.Errorf("no-op change queued: %d rows", len(ob))
	}
	// A delete from the server drops the row, its base and its outbox row.
	if err := db.Update(ctx, func(tx *Tx) error { return tx.ApplyDelete(model.EntityEntry, e.ID, 9) }); err != nil {
		t.Fatal(err)
	}
	if _, err := db.EntryAny(ctx, e.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted entry still there: %v", err)
	}
	if ob, _ := db.Outbox(ctx); len(ob) != 0 {
		t.Errorf("outbox kept %d rows", len(ob))
	}
}

func TestExpiredEntriesAndFeedState(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	f := serverFeed(t, db)
	now := time.Now()
	old, oldStarred, fresh := newEntry(f.ID, "old", now.AddDate(0, 0, -100)), newEntry(f.ID, "star", now.AddDate(0, 0, -100)),
		newEntry(f.ID, "new", now)
	orphan := newEntry(model.NewID(), "orphan", now)
	err := db.ServerUpdate(ctx, func(tx *Tx) error {
		for _, e := range []*model.Entry{old, oldStarred, fresh, orphan} {
			if err := tx.PutEntry(e); err != nil {
				return err
			}
		}
		return tx.SetEntryState(model.EntryState{ID: oldStarred.ID, Starred: true})
	})
	if err != nil {
		t.Fatal(err)
	}
	ids, err := db.ExpiredEntries(ctx, now.AddDate(0, 0, -90), 10)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{old.ID: true, orphan.ID: true}
	if len(ids) != 2 || !want[ids[0]] || !want[ids[1]] {
		t.Errorf("expired %v, want the old unstarred one and the one without a feed", ids)
	}

	st := &FeedState{FeedID: f.ID, URL: "https://example.org/feed", ETag: `"x"`, LastFetch: now, Errors: 2, LastError: "boom",
		NextFetch: now.Add(time.Hour)}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.PutFeedState(st) }); err != nil {
		t.Fatal(err)
	}
	states, err := db.FeedStates(ctx)
	got := states[f.ID]
	if err != nil || got == nil || got.ETag != `"x"` || got.Errors != 2 || got.NextFetch.IsZero() || !got.LastOK.IsZero() {
		t.Fatalf("state %+v, %v", got, err)
	}
	if n, err := db.FeedStateDue(ctx, ""); err != nil || n != 1 {
		t.Errorf("due: %d, %v", n, err)
	}
	if states, _ := db.FeedStates(ctx); !states[f.ID].NextFetch.IsZero() {
		t.Error("not due after FeedStateDue")
	}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.DeleteFeedState(f.ID) }); err != nil {
		t.Fatal(err)
	}
	if states, _ := db.FeedStates(ctx); len(states) != 0 {
		t.Errorf("state kept: %v", states)
	}
}

// The filter's dates, search, order, page cursor both ways, IDs and count
// (decision 0118), and marking a range read.
func TestEntryFilter(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	f := serverFeed(t, db)
	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	es := []*model.Entry{
		newEntry(f.ID, "a", day.Add(-30*time.Hour)), // the day before
		newEntry(f.ID, "b", day.Add(2*time.Hour)),
		newEntry(f.ID, "c", day.Add(5*time.Hour)),
		newEntry(f.ID, "d", day.Add(9*time.Hour)),
	}
	es[2].Title = "Go 1.26 is 100% released"
	es[3].Summary = "<p>about FUSE_mounts</p>"
	if err := db.ServerUpdate(ctx, func(tx *Tx) error {
		for _, e := range es {
			if err := tx.PutEntry(e); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	keys := func(f EntryFilter) string {
		t.Helper()
		list, err := db.Entries(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		var s string
		for _, e := range list {
			s += e.Key
		}
		return s
	}
	many := []string{f.ID, "1", "2", "3", "4", "5", "6", "7", "8", "9"}
	cases := []struct {
		name string
		f    EntryFilter
		want string
	}{
		{"unread of many feeds", EntryFilter{FeedIDs: many, Unread: true, Since: day}, "dcb"},
		{"unread of many other feeds", EntryFilter{FeedIDs: many[1:], Unread: true}, ""},
		{"newest first", EntryFilter{}, "dcba"},
		{"oldest first", EntryFilter{Oldest: true}, "abcd"},
		{"since", EntryFilter{Since: day}, "dcb"},
		{"a day", EntryFilter{Since: day, Until: day.Add(6 * time.Hour)}, "cb"},
		{"until", EntryFilter{Until: day}, "a"},
		{"title, wildcard kept literal", EntryFilter{Query: "100%"}, "c"},
		{"summary, case ignored", EntryFilter{Query: "fuse_MOUNTS"}, "d"},
		{"underscore is no wildcard", EntryFilter{Query: "FUSExmounts"}, ""},
		{"ids", EntryFilter{IDs: []string{es[0].ID, es[3].ID}}, "da"},
		{"page newest first", EntryFilter{Before: es[2].Published.Time, BeforeID: es[2].ID}, "ba"},
		{"page oldest first", EntryFilter{Oldest: true, Before: es[1].Published.Time, BeforeID: es[1].ID}, "cd"},
		{"page with limit", EntryFilter{Oldest: true, Limit: 2}, "ab"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := keys(c.f); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			n, err := db.CountEntries(ctx, c.f)
			if err != nil {
				t.Fatal(err)
			}
			if c.f.Before.IsZero() && c.f.Limit == 0 && n != len(c.want) {
				t.Errorf("count %d, want %d", n, len(c.want))
			}
		})
	}

	if at, err := db.EntryOldestUnread(ctx, nil); err != nil || !at.Equal(es[0].Published.Time) {
		t.Errorf("oldest unread %v, %v", at, err)
	}
	dates, err := db.EntryDates(ctx, day)
	if err != nil || len(dates[f.ID]) != 3 {
		t.Errorf("dates %v, %v", dates, err)
	}
	urls, err := db.EntryURLs(ctx)
	if err != nil || len(urls) != 4 || urls[0].FeedID != f.ID {
		t.Errorf("urls %v, %v", urls, err)
	}

	// Mark one day read; Before alone still means older than.
	var n int
	if err := db.ServerUpdate(ctx, func(tx *Tx) error {
		var err error
		n, err = tx.MarkEntriesRead(EntryFilter{Since: day, Until: day.Add(6 * time.Hour)}, true)
		return err
	}); err != nil || n != 2 {
		t.Fatalf("mark a day: %d, %v", n, err)
	}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error {
		var err error
		n, err = tx.MarkEntriesRead(EntryFilter{Before: day}, true)
		return err
	}); err != nil || n != 1 {
		t.Fatalf("mark older: %d, %v", n, err)
	}
	if got := keys(EntryFilter{Unread: true}); got != "d" {
		t.Errorf("unread after marks %q", got)
	}
	if at, _ := db.EntryOldestUnread(ctx, []string{f.ID}); !at.Equal(es[3].Published.Time) {
		t.Errorf("oldest unread after marks %v", at)
	}
}
