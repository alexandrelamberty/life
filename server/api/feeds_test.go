package api

import (
	"net/http"
	"testing"
	"time"

	"life/core/model"
	"life/core/store"
	"life/core/syncapi"
)

func (e *env) feedWithEntry() (*model.Item, *model.Entry) {
	e.t.Helper()
	nb := notebook("feeds")
	f := note(nb.ID, "Site")
	f.Type, f.Meta = model.TypeFeed, &model.FeedMeta{URL: "https://site.example/feed"}
	at := model.Timestamp{Time: time.Now().UTC().Truncate(time.Millisecond)}
	en := &model.Entry{ID: model.NewID(), FeedID: f.ID, Key: "k", Title: "K", Published: at, Updated: at, Created: at}
	err := e.db.ServerUpdate(ctx, func(tx *store.Tx) error {
		if err := tx.PutCollection(nb); err != nil {
			return err
		}
		if err := tx.PutItem(f); err != nil {
			return err
		}
		return tx.PutEntry(en)
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return f, en
}

// Devices push an entry's state; they never make or remove entries
// (decision 0116).
func TestPushEntryState(t *testing.T) {
	e := newEnv(t)
	_, en := e.feedWithEntry()
	res := e.push(putOp(model.EntityEntry, en.ID, en.Rev, model.EntryState{ID: en.ID, Read: true}))
	if res[0].Status != syncapi.Applied || res[0].Rev <= en.Rev {
		t.Fatalf("state push: %+v", res[0])
	}
	if got, _ := e.db.Entry(ctx, en.ID); !got.Read || got.Title != "K" {
		t.Errorf("entry after push %+v", got)
	}
	// On top of an old rev: stale, with the whole entry.
	res = e.push(putOp(model.EntityEntry, en.ID, en.Rev, model.EntryState{ID: en.ID, Starred: true}))
	if res[0].Status != syncapi.Stale || len(res[0].Object) == 0 {
		t.Errorf("stale push: %+v", res[0])
	}
	cases := []struct {
		name string
		op   syncapi.PushOp
		want syncapi.Status
		code string
	}{
		{"unknown entry", putOp(model.EntityEntry, model.NewID(), 0, model.EntryState{Read: true}), syncapi.Gone, ""},
		{"delete", delOp(model.EntityEntry, en.ID, res[0].Rev, model.EntryState{ID: en.ID}), syncapi.Rejected, syncapi.CodeInvalid},
		{"id mismatch", putOp(model.EntityEntry, en.ID, res[0].Rev, model.EntryState{ID: model.NewID()}), syncapi.Rejected, syncapi.CodeInvalid},
	}
	for _, c := range cases {
		if c.name == "unknown entry" {
			var st model.EntryState
			st.ID = c.op.ID
			c.op = putOp(model.EntityEntry, c.op.ID, 0, st)
		}
		got := e.push(c.op)[0]
		if got.Status != c.want || got.Code != c.code {
			t.Errorf("%s: %+v, want %s %s", c.name, got, c.want, c.code)
		}
	}
	// A removed entry: gone.
	if err := e.db.ServerUpdate(ctx, func(tx *store.Tx) error { return tx.DeleteEntry(en.ID) }); err != nil {
		t.Fatal(err)
	}
	cur, _ := e.db.EntryAny(ctx, en.ID)
	if got := e.push(putOp(model.EntityEntry, en.ID, cur.Rev, model.EntryState{ID: en.ID, Read: true}))[0]; got.Status != syncapi.Gone {
		t.Errorf("removed entry: %+v", got)
	}
}

func TestFeedsStatusAndRefresh(t *testing.T) {
	e := newEnv(t)
	woken := 0
	e.api = New(e.db, Options{Version: "test", FeedsEnabled: true, WakeFeeds: func() { woken++ }})
	e.srv.Config.Handler = e.api
	f, _ := e.feedWithEntry()
	now := time.Now().UTC().Truncate(time.Second)
	if err := e.db.ServerUpdate(ctx, func(tx *store.Tx) error {
		return tx.PutFeedState(&store.FeedState{FeedID: f.ID, URL: "https://site.example/feed", LastFetch: now, LastOK: now,
			NextFetch: now.Add(time.Hour)})
	}); err != nil {
		t.Fatal(err)
	}
	var fs syncapi.Feeds
	if code := e.do(http.MethodGet, syncapi.PathFeeds, nil, &fs); code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if !fs.Enabled || len(fs.Feeds) != 1 || fs.Feeds[0].Entries != 1 || fs.Feeds[0].Unread != 1 ||
		fs.Feeds[0].LastOK == nil || fs.Feeds[0].NextFetch == nil || fs.Feeds[0].Title != "Site" {
		t.Fatalf("feeds %+v", fs)
	}
	var r syncapi.FeedRefresh
	if code := e.do(http.MethodPost, syncapi.PathFeedsRefresh, syncapi.FeedRefresh{FeedID: f.ID}, &r); code != http.StatusOK || r.Due != 1 || woken != 1 {
		t.Fatalf("refresh: %d %+v woken %d", code, r, woken)
	}
	var after syncapi.Feeds
	e.do(http.MethodGet, syncapi.PathFeeds, nil, &after)
	if after.Feeds[0].NextFetch != nil {
		t.Error("still waiting after refresh")
	}
	if code := e.do(http.MethodPost, syncapi.PathFeedsRefresh, syncapi.FeedRefresh{FeedID: model.NewID()}, nil); code != http.StatusNotFound {
		t.Errorf("unknown feed: %d", code)
	}
	if code := e.do(http.MethodPost, syncapi.PathFeedsRefresh, nil, &r); code != http.StatusOK || woken != 2 {
		t.Errorf("refresh all: %d, woken %d", code, woken)
	}
	if code := e.do(http.MethodGet, syncapi.PathFeeds, nil, nil, "Authorization", ""); code != http.StatusUnauthorized {
		t.Errorf("without a token: %d", code)
	}
}
