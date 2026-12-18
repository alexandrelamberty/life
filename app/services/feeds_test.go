package services

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"life/core/feeds"
	"life/core/model"
	"life/core/store"
)

// The Feeds screen's service lists feeds and entries, renders one, and
// marks them (decision 0117).
func TestFeedService(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	ctx := context.Background()
	feed := func(title, url, category string) string {
		it, err := a.c.Items.NewItem(model.TypeFeed)
		if err != nil {
			t.Fatal(err)
		}
		m := it.Meta.(*model.FeedMeta)
		it.Title, m.URL, m.Category = title, url, category
		if err := feeds.Save(ctx, a.c.Items, it, ""); err != nil {
			t.Fatal(err)
		}
		return it.ID
	}
	dev := feed("Go", "https://go.example/feed", "Dev")
	news := feed("News", "https://news.example/feed", "News / World")
	day := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	var ids []string
	for i, f := range []string{dev, dev, dev, news} {
		at := model.Timestamp{Time: day.AddDate(0, 0, -i)}
		e := &model.Entry{ID: model.NewID(), FeedID: f, Key: string(rune('a' + i)), Title: "Entry", URL: "https://go.example/post",
			Published: at, Updated: at, Created: at, Rev: int64(i + 1), Summary: `<p>Hi <img src="/i.png"><script>x()</script></p>`}
		if err := a.c.DB.Update(ctx, func(tx *store.Tx) error { return tx.ApplyEntry(e) }); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, e.ID)
	}

	v, err := a.Feeds.Feeds()
	if err != nil || len(v.Feeds) != 2 || v.Unread != 4 || v.Starred != 0 || v.Feeds[0].Title != "Go" || v.Feeds[0].Unread != 3 {
		t.Fatalf("feeds %+v, %v", v, err)
	}
	p, err := a.Feeds.Entries(EntryQuery{Limit: 2})
	if err != nil || len(p.Entries) != 2 || p.Entries[0].ID != ids[0] || p.Entries[0].Feed != "Go" || p.Next == "" || p.Entries[0].Excerpt != "Hi" {
		t.Fatalf("page 1 %+v, %v", p, err)
	}
	p2, _ := a.Feeds.Entries(EntryQuery{Limit: 2, Before: p.Next})
	if len(p2.Entries) != 2 || p2.Entries[0].ID != ids[2] || p2.Next != "" {
		t.Errorf("page 2 %+v", p2)
	}
	if p, _ := a.Feeds.Entries(EntryQuery{Category: "news"}); len(p.Entries) != 1 || p.Entries[0].ID != ids[3] {
		t.Errorf("category %+v", p)
	}
	if _, err := a.Feeds.Entries(EntryQuery{State: "old"}); err == nil {
		t.Error("a bad state")
	}

	e, err := a.Feeds.Entry(ids[0])
	if err != nil || !strings.Contains(e.HTML, `src="https://go.example/i.png"`) || strings.Contains(e.HTML, "script") || e.Read {
		t.Errorf("entry %+v, %v", e, err)
	}
	yes := true
	if n, err := a.Feeds.MarkEntries([]string{ids[0], ids[1]}, feeds.Mark{Read: &yes}); n != 2 || err != nil {
		t.Errorf("mark %d %v", n, err)
	}
	if n, _ := a.Feeds.MarkEntries([]string{ids[2]}, feeds.Mark{Starred: &yes}); n != 1 {
		t.Errorf("star %d", n)
	}
	if p, _ := a.Feeds.Entries(EntryQuery{State: "starred"}); len(p.Entries) != 1 || p.Entries[0].Read {
		t.Errorf("starred %+v", p.Entries)
	}
	if n, _ := a.Feeds.MarkAllRead(EntryQuery{Category: "Dev", State: "unread", Before: "garbage"}); n != 1 {
		t.Errorf("all read in Dev: %d", n)
	}
	if v, _ := a.Feeds.Feeds(); v.Unread != 1 || v.Starred != 1 {
		t.Errorf("after marks %+v", v)
	}
	if err := a.Feeds.Refresh(""); err == nil || !strings.Contains(err.Error(), "not paired") {
		t.Errorf("refresh without a server: %v", err)
	}
}

// Add feed finds a site's feed and saves it; OPML goes in and out on the
// desktop only (decision 0117).
func TestFeedAddAndOPML(t *testing.T) {
	e := newEnv(t)
	a, _ := newApp(t, e, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(`<html><head><link rel="alternate" type="application/rss+xml" title="Blog" href="/rss"></head></html>`))
		case "/rss":
			w.Header().Set("Content-Type", "application/rss+xml")
			w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>The Blog</title><link>https://blog.example/</link></channel></rss>`))
		case "/nothing":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(`<html><head></head></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	a.Bookmarks.client = srv.Client()

	cands, err := a.Feeds.Discover(srv.URL + "/")
	if err != nil || len(cands) != 1 || cands[0].URL != srv.URL+"/rss" {
		t.Fatalf("discover %+v, %v", cands, err)
	}
	bare := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><head><title>No feed here</title></head></html>`))
	}))
	defer bare.Close()
	if _, err := a.Feeds.Discover(bare.URL + "/"); err == nil || !strings.Contains(err.Error(), "No feed") {
		t.Errorf("a page without a feed: %v", err)
	}
	it, err := a.Feeds.Add(NewFeed{Candidate: cands[0], Category: "Dev"})
	if err != nil || it.Title != "The Blog" || it.Notebook != "feeds" {
		t.Fatalf("add %+v, %v", it, err)
	}
	if _, err := a.Feeds.Add(NewFeed{Candidate: cands[0]}); err == nil || !strings.Contains(err.Error(), "The Blog") {
		t.Errorf("added twice: %v", err)
	}
	opml, err := a.Feeds.ExportOPML()
	if err != nil || !strings.Contains(opml, `xmlUrl="`+srv.URL+`/rss"`) || !strings.Contains(opml, `<outline text="Dev"`) {
		t.Errorf("export %v:\n%s", err, opml)
	}
	file := filepath.Join(e.dir, "subs.opml")
	os.WriteFile(file, []byte(`<opml version="2.0"><body><outline type="rss" text="LWN" xmlUrl="https://lwn.net/headlines/rss"/>`+
		`<outline type="rss" text="again" xmlUrl="`+srv.URL+`/rss"/></body></opml>`), 0o644)
	if rep, err := a.Feeds.ImportOPML(file, true); err != nil || rep.Added != 1 || rep.Existing != 1 {
		t.Errorf("dry run %+v, %v", rep, err)
	}
	if rep, err := a.Feeds.ImportOPML(file, false); err != nil || rep.Added != 1 {
		t.Errorf("import %+v, %v", rep, err)
	}
	if v, _ := a.Feeds.Feeds(); len(v.Feeds) != 2 {
		t.Errorf("feeds after import: %+v", v.Feeds)
	}
	phone, _ := newApp(t, newEnv(t), func(o *Options) { o.Platform = AndroidPlatform })
	if _, err := phone.Feeds.ImportOPML(file, true); err != ErrNotOnPlatform {
		t.Errorf("phone import: %v", err)
	}
}

// The reader's views, sort, search and totals; muted feeds; read later,
// notes and bookmarks from entries; a feed's settings; health and stats
// without a server (decision 0118).
func TestFeedServiceManage(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	ctx := context.Background()
	feed := func(title, url string) string {
		it, err := a.c.Items.NewItem(model.TypeFeed)
		if err != nil {
			t.Fatal(err)
		}
		it.Title, it.Meta.(*model.FeedMeta).URL = title, url
		if err := feeds.Save(ctx, a.c.Items, it, ""); err != nil {
			t.Fatal(err)
		}
		return it.ID
	}
	goFeed, noisy := feed("Go", "https://go.example/feed"), feed("Noisy", "https://noisy.example/feed")
	entry := func(f, key, title string, at time.Time) string {
		ts := model.Timestamp{Time: at.UTC().Truncate(time.Millisecond)}
		e := &model.Entry{ID: model.NewID(), FeedID: f, Key: key, Title: title, URL: "https://go.example/" + key,
			Published: ts, Updated: ts, Created: ts, Rev: 1, Content: "<p>" + strings.Repeat("word ", 500) + "</p>"}
		if err := a.c.DB.Update(ctx, func(tx *store.Tx) error { return tx.ApplyEntry(e) }); err != nil {
			t.Fatal(err)
		}
		return e.ID
	}
	today := a.Feeds.midnight()
	e1 := entry(goFeed, "a", "Go 1.26 is released", today.Add(time.Minute))
	e2 := entry(goFeed, "b", "Generics", today.Add(-20*time.Hour))
	e3 := entry(noisy, "c", "Noise", today.Add(-30*time.Hour))

	if _, err := a.Feeds.SetFeed(noisy, FeedSettings{Muted: true, Hide: []string{" weekly   bits ", "weekly bits", ""}, Open: "original",
		Refresh: 30, Category: "Misc"}); err != nil {
		t.Fatal(err)
	}
	v, err := a.Feeds.Feeds()
	if err != nil || v.Unread != 2 || v.Today != 1 {
		t.Fatalf("muted left out: %+v, %v", v, err)
	}
	if c, err := a.Items.Counts(nil); err != nil || c.Feeds != 2 {
		t.Errorf("menu count with a muted feed: %+v, %v", c, err)
	}
	var n *feeds.Subscription
	for i := range v.Feeds {
		if v.Feeds[i].ID == noisy {
			n = &v.Feeds[i]
		}
	}
	if n == nil || !n.Muted || n.Open != "original" || n.Refresh != 30 || n.Category != "Misc" || len(n.Hide) != 1 || n.Hide[0] != "weekly bits" {
		t.Errorf("settings %+v", n)
	}
	if _, err := a.Feeds.SetFeed(noisy, FeedSettings{Open: "tab"}); err == nil {
		t.Error("bad open value saved")
	}
	if _, err := a.Feeds.SetFeed(noisy, FeedSettings{URL: "https://go.example/feed"}); err == nil {
		t.Error("another feed's URL saved")
	}

	ids := func(q EntryQuery) []string {
		t.Helper()
		p, err := a.Feeds.Entries(q)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range p.Entries {
			out = append(out, e.ID)
		}
		if p.Total != len(out) {
			t.Errorf("%+v: total %d, %d listed", q, p.Total, len(out))
		}
		return out
	}
	same := func(name string, got []string, want ...string) {
		t.Helper()
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	same("unread, muted left out", ids(EntryQuery{}), e1, e2)
	same("muted feed picked", ids(EntryQuery{Feed: noisy}), e3)
	same("all, muted left out", ids(EntryQuery{State: "all"}), e1, e2)
	same("today", ids(EntryQuery{View: "today"}), e1)
	same("oldest first", ids(EntryQuery{Sort: "oldest"}), e2, e1)
	same("search", ids(EntryQuery{Query: "generics"}), e2)
	for _, bad := range []EntryQuery{{View: "inbox"}, {Sort: "random"}, {Since: "yesterday"}} {
		if _, err := a.Feeds.Entries(bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}

	// Read later: a read-later bookmark of the entry's address; off marks it read.
	if err := a.Feeds.SetLater(e2, true); err != nil {
		t.Fatal(err)
	}
	yes := true
	a.Feeds.MarkEntries([]string{e2}, feeds.Mark{Read: &yes})
	same("later, read or not", ids(EntryQuery{View: "later"}), e2)
	if v, _ := a.Feeds.Feeds(); v.Later != 1 {
		t.Errorf("later count %d", v.Later)
	}
	if e, _ := a.Feeds.Entry(e2); !e.Later || e.Minutes != 2 || e.Open != "" {
		t.Errorf("entry %+v", e.EntryRow)
	}
	if e, _ := a.Feeds.Entry(e3); e.Open != "original" {
		t.Errorf("open of a feed shown as original: %q", e.Open)
	}
	if err := a.Feeds.SetLater(e2, false); err != nil {
		t.Fatal(err)
	}
	same("later, taken off", ids(EntryQuery{View: "later"}))
	bm, err := a.c.Items.ByURL(ctx, model.TypeBookmark, "https://go.example/b", "")
	if err != nil || bm == nil || bm.Meta.(*model.BookmarkMeta).ReadStatus != model.ReadRead {
		t.Errorf("bookmark after later off: %+v, %v", bm, err)
	}
	if err := a.Feeds.SetLater(e2, true); err != nil {
		t.Fatal(err)
	}
	if bm, _ := a.c.Items.Get(ctx, bm.ID); bm.Meta.(*model.BookmarkMeta).ReadStatus != model.ReadUnread {
		t.Error("the same bookmark is not back on the list")
	}

	added, err := a.Feeds.SaveBookmark(e1)
	if err != nil || added.Existing || added.Item.Title != "Go 1.26 is released" {
		t.Errorf("bookmark %+v, %v", added, err)
	}
	if again, _ := a.Feeds.SaveBookmark(e1); !again.Existing {
		t.Error("bookmarked twice")
	}
	note, err := a.Feeds.SaveNote(e1)
	if err != nil || note.Type != "note" || note.Title != "Go 1.26 is released" {
		t.Fatalf("note %+v, %v", note, err)
	}
	it, _ := a.c.Items.Get(ctx, note.ID)
	if it.Meta.(*model.NoteMeta).Source != "https://go.example/a" || !strings.Contains(it.Body, "*Go*") || !strings.Contains(it.Body, "word word") {
		t.Errorf("note body %q, meta %+v", it.Body[:80], it.Meta)
	}

	// Mark a day read: only that day's.
	if n, err := a.Feeds.MarkAllRead(EntryQuery{Since: today.Format(time.RFC3339), Until: today.Add(24 * time.Hour).Format(time.RFC3339)}); err != nil || n != 1 {
		t.Errorf("mark today read: %d, %v", n, err)
	}
	same("unread after the day", ids(EntryQuery{}))
	same("the muted feed untouched", ids(EntryQuery{Feed: noisy}), e3)

	h, err := a.Feeds.Health()
	if err != nil || h.Online || h.Error == "" {
		t.Errorf("health without a server %+v, %v", h, err)
	}
	st, err := a.Feeds.Stats()
	if err != nil || len(st.Feeds) != 2 || st.OldestUnread != "" {
		t.Fatalf("stats %+v, %v", st, err)
	}
	for _, f := range st.Feeds {
		if f.FeedID == goFeed && (f.Weeks[len(f.Weeks)-1] != 2 || f.Last == "") {
			t.Errorf("go stats %+v", f)
		}
	}
}

func TestWeekCounts(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	day := func(d int) time.Time { return now.AddDate(0, 0, -d) }
	cases := []struct {
		dates []time.Time
		want  string
	}{
		{nil, "[0 0 0]"},
		{[]time.Time{day(0), day(6), day(7), day(20), day(21), now.Add(time.Hour)}, "[1 1 3]"},
	}
	for _, c := range cases {
		if got := fmt.Sprint(WeekCounts(c.dates, now, 3)); got != c.want {
			t.Errorf("%v: %s, want %s", c.dates, got, c.want)
		}
	}
}

func TestReadingMinutes(t *testing.T) {
	for words, want := range map[int]int{0: 0, 1: 1, 100: 1, 330: 2, 440: 2, 2200: 10} {
		if got := ReadingMinutes(strings.Repeat("w ", words)); got != want {
			t.Errorf("%d words: %d, want %d", words, got, want)
		}
	}
}

// Health asks the server how it read each feed (decision 0118).
func TestFeedHealthOnline(t *testing.T) {
	srv := newServer(t)
	a := srv.ownApp(t)
	must[*SyncResult](t)(a.Settings.Pair(srv.srv.URL, srv.code(t), "desk"))
	it, err := a.c.Items.NewItem(model.TypeFeed)
	if err != nil {
		t.Fatal(err)
	}
	it.Title, it.Meta.(*model.FeedMeta).URL = "Old blog", "https://old.example/feed"
	if err := feeds.Save(ctx, a.c.Items, it, ""); err != nil {
		t.Fatal(err)
	}
	must[*SyncResult](t)(a.Sync.SyncNow(false))
	ok := time.Now().AddDate(0, 0, -21)
	if err := srv.db.ServerUpdate(ctx, func(tx *store.Tx) error {
		return tx.PutFeedState(&store.FeedState{FeedID: it.ID, URL: "https://old.example/feed", LastFetch: time.Now(), LastOK: ok,
			LastError: "https://old.example/feed: 404 Not Found", Errors: 3})
	}); err != nil {
		t.Fatal(err)
	}
	h, err := a.Feeds.Health()
	if err != nil || !h.Online || h.Error != "" || len(h.Feeds) != 1 {
		t.Fatalf("health %+v, %v", h, err)
	}
	if f := h.Feeds[0]; f.FeedID != it.ID || f.Errors != 3 || f.LastOK == "" || !strings.Contains(f.LastError, "404") {
		t.Errorf("feed health %+v", f)
	}
}
