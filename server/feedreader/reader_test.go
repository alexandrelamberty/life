package feedreader

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"life/core/model"
	"life/core/store"
	"life/server/config"
)

var ctx = context.Background()

// site serves feeds whose content and status the test changes.
type site struct {
	mu      sync.Mutex
	items   []string // <item> elements of /feed
	status  int      // 0 = 200
	etag    string
	hits    int
	notMods int
}

func (s *site) set(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
}

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch r.URL.Path {
	case "/old":
		http.Redirect(w, r, "/feed", http.StatusMovedPermanently)
		return
	case "/feed":
	default:
		http.NotFound(w, r)
		return
	}
	s.hits++
	if s.status != 0 {
		w.WriteHeader(s.status)
		return
	}
	if s.etag != "" && r.Header.Get("If-None-Match") == s.etag {
		s.notMods++
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if s.etag != "" {
		w.Header().Set("ETag", s.etag)
	}
	fmt.Fprintf(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>Site</title><link>https://site.example/</link>%s</channel></rss>`,
		strings.Join(s.items, ""))
}

func item(guid, title string, pub time.Time) string {
	return fmt.Sprintf(`<item><guid>%s</guid><title>%s</title><link>https://site.example/%s</link><pubDate>%s</pubDate></item>`,
		guid, title, guid, pub.UTC().Format(time.RFC1123Z))
}

type fixture struct {
	db   *store.DB
	srv  *httptest.Server
	site *site
	r    *Reader
	feed *model.Item
	now  time.Time
}

func newFixture(t *testing.T, path string) *fixture {
	t.Helper()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := &site{}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	f := &fixture{db: db, srv: srv, site: s, now: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}
	f.r = &Reader{Cfg: config.Feeds{Enabled: true, RefreshMinutes: 60, KeepDays: 90, Workers: 2}, Client: srv.Client(),
		Do: func(fn func(*store.DB) error) error { return fn(db) }, Now: func() time.Time { return f.now }}
	ts := model.Timestamp{Time: f.now}
	nb := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "feeds", DisplayName: "Feeds", Created: ts, Updated: ts}
	f.feed = &model.Item{ID: model.NewID(), Type: model.TypeFeed, Title: "Site", CollectionID: nb.ID, Tags: []string{},
		Links: []model.Ref{}, Extra: map[string]any{}, SchemaVer: model.SchemaVersion, Created: ts, Updated: ts,
		Meta: &model.FeedMeta{URL: srv.URL + path}}
	err = db.ServerUpdate(ctx, func(tx *store.Tx) error {
		if err := tx.PutCollection(nb); err != nil {
			return err
		}
		return tx.PutItem(f.feed)
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) pass(t *testing.T) Stats {
	t.Helper()
	s, err := f.r.Pass(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *fixture) entries(t *testing.T) []*model.Entry {
	t.Helper()
	es, err := f.db.Entries(ctx, store.EntryFilter{FeedIDs: []string{f.feed.ID}})
	if err != nil {
		t.Fatal(err)
	}
	return es
}

func (f *fixture) state(t *testing.T) *store.FeedState {
	t.Helper()
	st, err := f.db.FeedStates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return st[f.feed.ID]
}

func TestReaderReadsAndUpdates(t *testing.T) {
	f := newFixture(t, "/feed")
	f.site.set(func() {
		f.site.etag = `"v1"`
		f.site.items = []string{item("a", "A", f.now.Add(-time.Hour)), item("b", "B", f.now.Add(-2*time.Hour)),
			item("old", "Old", f.now.AddDate(0, 0, -100)), item("a", "A twice", f.now)}
	})
	s := f.pass(t)
	if s.Read != 1 || s.Added != 3 {
		t.Fatalf("first pass %+v: want 3 added (the old one too on a first read; the second copy left out)", s)
	}
	es := f.entries(t)
	if len(es) != 3 || es[0].Key != "a" || es[0].Title != "A" || es[0].Read {
		t.Fatalf("entries %+v", es)
	}
	it, _ := f.db.Item(ctx, f.feed.ID)
	if m := it.Meta.(*model.FeedMeta); m.Kind != model.FeedRSS || m.Site != "https://site.example/" {
		t.Errorf("feed item not filled in: %+v", m)
	}
	st := f.state(t)
	if st.ETag != `"v1"` || st.Errors != 0 || !st.NextFetch.Equal(f.now.Add(time.Hour)) {
		t.Errorf("state %+v", st)
	}

	// Not due yet: nothing read.
	if s := f.pass(t); s.Read+s.NotModified+s.Failed != 0 {
		t.Errorf("read before due: %+v", s)
	}
	// Due, unchanged: a conditional read.
	f.now = f.now.Add(61 * time.Minute)
	if s := f.pass(t); s.NotModified != 1 || f.site.notMods != 1 {
		t.Errorf("conditional read: %+v", s)
	}

	// A read entry keeps its state when the feed changes its title.
	if err := f.db.ServerUpdate(ctx, func(tx *store.Tx) error {
		return tx.SetEntryState(model.EntryState{ID: es[0].ID, Read: true})
	}); err != nil {
		t.Fatal(err)
	}
	f.site.set(func() {
		f.site.etag = `"v2"`
		f.site.items = []string{item("a", "A renamed", f.now.Add(-61*time.Minute-time.Hour)), item("b", "B", f.now.Add(-61*time.Minute-2*time.Hour)),
			item("c", "C", f.now), item("older", "Older", f.now.AddDate(0, 0, -120))}
	})
	f.now = f.now.Add(61 * time.Minute)
	s = f.pass(t)
	if s.Added != 1 || s.Updated != 1 {
		t.Errorf("second read %+v: want c added (not the old one), a updated, b unchanged", s)
	}
	a, _ := f.db.Entry(ctx, es[0].ID)
	if a.Title != "A renamed" || !a.Read {
		t.Errorf("updated entry %+v", a)
	}
}

func TestReaderErrorsAndGone(t *testing.T) {
	f := newFixture(t, "/feed")
	f.site.set(func() { f.site.status = http.StatusInternalServerError })
	f.pass(t)
	st := f.state(t)
	if st.Errors != 1 || st.LastError == "" || !st.NextFetch.Equal(f.now.Add(time.Hour)) {
		t.Fatalf("after one error %+v", st)
	}
	f.now = st.NextFetch
	f.pass(t)
	if st := f.state(t); st.Errors != 2 || !st.NextFetch.Equal(f.now.Add(2*time.Hour)) {
		t.Errorf("backoff after two errors %+v", st)
	}
	if backoff(time.Hour, 20) != maxBackoff {
		t.Error("backoff not capped at a day")
	}

	// Asked to read now, it reads at once.
	if n, _ := f.db.FeedStateDue(ctx, f.feed.ID); n != 1 {
		t.Error("not made due")
	}
	f.site.set(func() { f.site.status = http.StatusGone })
	f.pass(t)
	if st := f.state(t); !st.Gone {
		t.Fatalf("410 not marked gone: %+v", st)
	}
	f.now = f.now.AddDate(0, 0, 2)
	hits := f.site.hits
	f.pass(t)
	if f.site.hits != hits {
		t.Error("a gone feed was read again")
	}
	// A new address reads it again.
	f.site.set(func() { f.site.status = 0; f.site.items = []string{item("x", "X", f.now)} })
	it, _ := f.db.Item(ctx, f.feed.ID)
	it.Meta.(*model.FeedMeta).URL = f.srv.URL + "/feed?v=2"
	if err := f.db.ServerUpdate(ctx, func(tx *store.Tx) error { return tx.PutItem(it) }); err != nil {
		t.Fatal(err)
	}
	if s := f.pass(t); s.Added != 1 {
		t.Errorf("after a URL change %+v", s)
	}
	if st := f.state(t); st.Gone || st.Errors != 0 {
		t.Errorf("state after a URL change %+v", st)
	}
}

func TestReaderMovedAndArchived(t *testing.T) {
	f := newFixture(t, "/old")
	f.site.set(func() { f.site.items = []string{item("a", "A", f.now)} })
	f.pass(t)
	it, _ := f.db.Item(ctx, f.feed.ID)
	if u := it.Meta.(*model.FeedMeta).URL; u != f.srv.URL+"/feed" {
		t.Errorf("permanent redirect: url %q", u)
	}
	if st := f.state(t); st.URL != f.srv.URL+"/feed" {
		t.Errorf("state url %q", st.URL)
	}
	// Archived: not read, its state forgotten.
	it.Archived = true
	if err := f.db.ServerUpdate(ctx, func(tx *store.Tx) error { return tx.PutItem(it) }); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.AddDate(0, 0, 1)
	hits := f.site.hits
	f.pass(t)
	if f.site.hits != hits || f.state(t) != nil {
		t.Errorf("archived feed read (%d → %d hits) or state kept", hits, f.site.hits)
	}
}

func TestReaderPrune(t *testing.T) {
	f := newFixture(t, "/feed")
	f.site.set(func() {
		f.site.items = []string{item("a", "A", f.now.AddDate(0, 0, -10)), item("b", "B", f.now.AddDate(0, 0, -10))}
	})
	f.pass(t)
	es := f.entries(t)
	if err := f.db.ServerUpdate(ctx, func(tx *store.Tx) error {
		return tx.SetEntryState(model.EntryState{ID: es[0].ID, Starred: true})
	}); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.AddDate(0, 0, 91) // kept keep_days after the server first read it
	if n, err := f.r.Prune(ctx); err != nil || n != 1 {
		t.Fatalf("prune: %d, %v; want the one not starred", n, err)
	}
	// The removed entry is not added again by the next read.
	f.now = f.now.Add(2 * time.Hour)
	if s := f.pass(t); s.Added != 0 {
		t.Errorf("removed entry added again: %+v", s)
	}
	// The feed deleted: its entries go, starred ones too.
	if err := f.db.ServerUpdate(ctx, func(tx *store.Tx) error { return tx.DeleteItem(f.feed.ID, model.Now()) }); err != nil {
		t.Fatal(err)
	}
	if n, err := f.r.Prune(ctx); err != nil || n != 1 {
		t.Errorf("prune after the feed was deleted: %d, %v", n, err)
	}
}

func TestReaderLimits(t *testing.T) {
	f := newFixture(t, "/feed")
	var items []string
	for i := range maxNewPerRead + 20 {
		items = append(items, item(fmt.Sprintf("e%d", i), "E", f.now.Add(-time.Duration(i)*time.Minute)))
	}
	long := strings.Repeat("x", model.MaxEntrySummary+1)
	items = append(items[:0:0], append([]string{fmt.Sprintf(`<item><guid>long</guid><title>L</title><description>%s</description></item>`, long)}, items...)...)
	f.site.set(func() { f.site.items = items })
	s := f.pass(t)
	if s.Added != maxNewPerRead {
		t.Errorf("added %d, want %d", s.Added, maxNewPerRead)
	}
	es, _ := f.db.Entries(ctx, store.EntryFilter{FeedIDs: []string{f.feed.ID}})
	for _, e := range es {
		if e.Key == "long" && e.Summary != "" {
			t.Error("a summary over the limit was kept")
		}
	}
	if got := entryKey(strings.Repeat("k", model.MaxEntryKey+1)); !strings.HasPrefix(got, "sha256:") {
		t.Errorf("long key %q", got)
	}
	// The feed's own refresh field sets its interval.
	it, _ := f.db.Item(ctx, f.feed.ID)
	it.Meta.(*model.FeedMeta).Refresh = 15
	if d := f.r.interval(it); d != 15*time.Minute {
		t.Errorf("interval %v", d)
	}
}

func TestReaderOff(t *testing.T) {
	r := &Reader{Cfg: config.Feeds{Enabled: false}}
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run with feeds off did not return")
	}
	r.Wake() // never blocks
	r.Wake()
}

// A new entry whose title matches a hide rule of its feed arrives read
// (decision 0118); one already there keeps its state.
func TestReaderHideRules(t *testing.T) {
	f := newFixture(t, "/feed")
	f.site.set(func() {
		f.site.items = []string{item("a", "Weekly Bits 12", f.now.Add(-time.Hour)), item("b", "A real post", f.now.Add(-2*time.Hour))}
	})
	f.pass(t)
	for _, e := range f.entries(t) {
		if e.Read {
			t.Fatalf("%q read before any rule", e.Title)
		}
	}
	it, err := f.db.Item(ctx, f.feed.ID)
	if err != nil {
		t.Fatal(err)
	}
	it.Meta.(*model.FeedMeta).Hide = []string{"  weekly BITS "}
	if err := f.db.ServerUpdate(ctx, func(tx *store.Tx) error { return tx.PutItem(it) }); err != nil {
		t.Fatal(err)
	}
	f.site.set(func() {
		f.site.items = append(f.site.items, item("c", "Weekly Bits 13", f.now), item("d", "Another post", f.now))
	})
	f.now = f.now.Add(61 * time.Minute)
	f.pass(t)
	got := map[string]bool{}
	for _, e := range f.entries(t) {
		got[e.Key] = e.Read
	}
	want := map[string]bool{"a": false, "b": false, "c": true, "d": false}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("entry %s read = %v, want %v", k, got[k], w)
		}
	}
}
