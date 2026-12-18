package services

import (
	"context"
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
