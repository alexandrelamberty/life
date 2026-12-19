package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"life/core/model"
	"life/core/store"
)

const testAtom = `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Test Blog</title>
  <link rel="alternate" href="https://blog.example/"/>
  <id>urn:test</id><updated>2026-12-17T00:00:00Z</updated>
  <entry><title>Hi</title><id>urn:1</id><link href="https://blog.example/hi"/><updated>2026-12-17T00:00:00Z</updated></entry>
</feed>`

// feedServer serves a page that links its feed, the feed, and a page
// without one.
func feedServer(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(`<html><head><link rel="alternate" type="application/atom+xml" href="/feed.atom"></head></html>`))
		case "/feed.atom":
			w.Write([]byte(testAtom))
		case "/plain":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(`<html><head></head></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// `life feed add` finds the feed of a page and its title, kind and site;
// discover lists them (decision 0116).
func TestFeedAddDiscovers(t *testing.T) {
	c := newCLI(t)
	srv := feedServer(t)
	c.httpClient = srv.Client()

	var cands []struct{ URL, Kind, Title string }
	if err := json.Unmarshal([]byte(c.ok("feed", "discover", srv.URL+"/", "--json")), &cands); err != nil {
		t.Fatal(err)
	}
	if len(cands) != 1 || cands[0].URL != srv.URL+"/feed.atom" || cands[0].Kind != "atom" || cands[0].Title != "Test Blog" {
		t.Fatalf("discover: %+v", cands)
	}
	c.fails(exitNotFound, "feed", "discover", srv.URL+"/plain")

	f := id(c.ok("feed", "add", srv.URL+"/"))
	out := c.ok("feed", "show", f)
	for _, want := range []string{"title: Test Blog", "url: " + srv.URL + "/feed.atom", "kind: atom", "site: https://blog.example/", "collection: feeds"} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
	// The same feed through its address is a duplicate.
	c.fails(exitInvalid, "feed", "add", srv.URL+"/feed.atom")
	// A page without a feed is refused; --no-fetch adds it as given.
	c.fails(exitInvalid, "feed", "add", srv.URL+"/plain")
	c.ok("feed", "add", "--no-fetch", srv.URL+"/plain", "--title", "Mine")
	// Unreachable: a warning, and the URL as given.
	_, errOut, code := c.runIn("", "feed", "add", "http://127.0.0.1:1/feed")
	if code != 0 || !strings.Contains(errOut, "warning: could not read") {
		t.Errorf("unreachable: %d %s", code, errOut)
	}
}

func TestFeedImportExport(t *testing.T) {
	c := newCLI(t)
	opml := filepath.Join(c.home, "subs.opml")
	writeFile(t, opml, `<?xml version="1.0"?>
<opml version="2.0"><head><title>x</title></head><body>
  <outline text="Dev"><outline type="rss" text="Go" xmlUrl="https://go.dev/blog/feed.atom" htmlUrl="https://go.dev/blog"/></outline>
  <outline type="rss" text="LWN" xmlUrl="https://lwn.net/headlines/rss"/>
  <outline type="rss" text="LWN again" xmlUrl="https://www.lwn.net/headlines/rss/"/>
</body></opml>`)
	_, errOut, code := c.runIn("", "feed", "import", opml, "--dry-run")
	if code != 0 || !strings.Contains(errOut, "would import 2 feed(s)") || !strings.Contains(errOut, "1 duplicate(s)") {
		t.Fatalf("dry run: %d %s", code, errOut)
	}
	_, errOut, _ = c.runIn("", "feed", "import", opml)
	if !strings.Contains(errOut, "imported 2 feed(s) from "+opml+" into feeds") {
		t.Fatalf("import: %s", errOut)
	}
	if !strings.Contains(c.ok("feed", "categories"), "Dev") {
		t.Error("folder as category")
	}
	out := c.ok("feed", "export")
	for _, want := range []string{`<outline text="Dev" title="Dev">`, `xmlUrl="https://go.dev/blog/feed.atom"`, `htmlUrl="https://go.dev/blog"`, `xmlUrl="https://lwn.net/headlines/rss"`} {
		if !strings.Contains(out, want) {
			t.Errorf("export lacks %s:\n%s", want, out)
		}
	}
	file := filepath.Join(c.home, "out.opml")
	_, errOut, _ = c.runIn("", "feed", "export", file)
	if b, err := os.ReadFile(file); err != nil || !strings.Contains(string(b), "<opml") || !strings.Contains(errOut, "wrote 2 feed(s)") {
		t.Errorf("export to a file: %v %s", err, errOut)
	}
	c.fails(exitUsage, "feed", "import", filepath.Join(c.home, "subs.opml.missing"))
}

// `life feed status` and `refresh` ask the server (decision 0116).
func TestFeedStatusAndRefresh(t *testing.T) {
	s := newTestServer(t)
	c := s.machine(t)
	c.fails(exitError, "feed", "status") // not logged in
	s.login(c, "laptop")
	f := id(c.ok("feed", "add", "--no-fetch", "https://site.example/feed", "--title", "Site"))
	out, errOut, code := c.runIn("", "feed", "status")
	if code != 0 || !strings.Contains(out, "Site") || !strings.Contains(out, "not read yet") ||
		!strings.Contains(errOut, "does not read feeds") {
		t.Fatalf("status: %d\n%s\n%s", code, out, errOut)
	}
	_, errOut, code = c.runIn("", "feed", "refresh", "Site")
	if code != 0 || !strings.Contains(errOut, "reads the feed now") {
		t.Errorf("refresh one: %d %s", code, errOut)
	}
	_, errOut, _ = c.runIn("", "feed", "refresh")
	if !strings.Contains(errOut, "reads every feed now") {
		t.Errorf("refresh all: %s", errOut)
	}
	local := id(c.ok("feed", "add", "--no-fetch", "https://other.example/feed", "--title", "Local", "--no-sync"))
	c.fails(exitUsage, "feed", "refresh", local)
	var st struct {
		Feeds []struct {
			FeedID string `json:"feed_id"`
		}
	}
	if err := json.Unmarshal([]byte(c.ok("feed", "status", "--json")), &st); err != nil || len(st.Feeds) != 1 || st.Feeds[0].FeedID != f {
		t.Errorf("status json %+v %v", st, err)
	}
}

// addEntries puts entries of feed into the CLI's database as a sync would.
func addEntries(t *testing.T, c *cli, feed string, es ...*model.Entry) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(c.vars["XDG_DATA_HOME"], "life", "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i, e := range es {
		e.FeedID, e.Rev, e.Updated, e.Created = feed, int64(100+i), e.Published, e.Published
		if err := db.Update(ctx, func(tx *store.Tx) error { return tx.ApplyEntry(e) }); err != nil {
			t.Fatal(err)
		}
	}
}

// `life feed entries|read|mark` list the synced entries and change their
// state (decision 0117).
func TestFeedEntriesCLI(t *testing.T) {
	c := newCLI(t)
	c.ok("feed", "entries") // no feeds yet: a hint, exit 0
	go1 := id(c.ok("feed", "add", "--no-fetch", "https://go.example/feed", "--title", "Go News"))
	c.ok("feed", "set", go1, "category=Dev")
	other := id(c.ok("feed", "add", "--no-fetch", "https://other.example/feed", "--title", "Other"))
	day := func(d int) model.Timestamp {
		return model.Timestamp{Time: time.Date(2026, 12, d, 9, 0, 0, 0, time.UTC)}
	}
	a := &model.Entry{ID: model.NewID(), Key: "a", Title: "Generics", URL: "https://go.example/generics", Published: day(10),
		Content: `<p>Type <a href="/params">parameters</a> arrive.</p><ul><li>one</li></ul>`, Author: "Ada"}
	b := &model.Entry{ID: model.NewID(), Key: "b", Title: "Older", Published: day(1), Summary: "Plain summary"}
	o := &model.Entry{ID: model.NewID(), Key: "o", Title: "Elsewhere", Published: day(5)}
	addEntries(t, c, go1, a, b)
	addEntries(t, c, other, o)

	out := c.ok("feed", "entries")
	if !strings.Contains(out, entryRef(a.ID)) || strings.Index(out, "Generics") > strings.Index(out, "Elsewhere") ||
		strings.Index(out, "Elsewhere") > strings.Index(out, "Older") {
		t.Errorf("entries, newest first:\n%s", out)
	}
	if out := c.ok("feed", "entries", "--category", "dev"); strings.Contains(out, "Elsewhere") || !strings.Contains(out, "Older") {
		t.Errorf("by category:\n%s", out)
	}
	c.fails(exitNotFound, "feed", "entries", "--category", "Sport")

	out = c.ok("feed", "read", entryRef(a.ID))
	for _, want := range []string{"Generics\nGo News · ", "Ada", "https://go.example/generics", "Type parameters <https://go.example/params> arrive.\n\n- one"} {
		if !strings.Contains(out, want) {
			t.Errorf("read lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(c.ok("feed", "entries"), "Generics") {
		t.Error("a read entry still listed as unread")
	}
	if !strings.Contains(c.ok("feed", "entries", "--all"), "Generics") {
		t.Error("--all lists read entries")
	}
	c.ok("feed", "read", "--keep-unread", b.ID)
	c.ok("feed", "mark", "star", entryRef(b.ID))
	if out := c.ok("feed", "entries", "--starred"); !strings.Contains(out, "Older") || strings.Contains(out, "Generics") {
		t.Errorf("starred:\n%s", out)
	}
	c.fails(exitNotFound, "feed", "read", "zzzzzzzz")
	c.fails(exitUsage, "feed", "mark", "maybe", b.ID)
	c.fails(exitUsage, "feed", "mark", "star", "--all")
	c.fails(exitUsage, "feed", "mark", "read")

	_, errOut, _ := c.runIn("", "feed", "mark", "read", "--all", "--feed", "Other")
	if !strings.Contains(errOut, "1 entry marked read") {
		t.Errorf("mark all of one feed: %s", errOut)
	}
	_, errOut, _ = c.runIn("", "feed", "mark", "read", "--all", "--older-than", "1d")
	if !strings.Contains(errOut, "1 entry marked read") {
		t.Errorf("mark all: %s", errOut)
	}
	var list []entryOut
	if err := json.Unmarshal([]byte(c.ok("feed", "entries", "--all", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || list[0].Feed != "Go News" || !list[2].Starred || list[2].Excerpt != "Plain summary" {
		t.Errorf("json: %+v", list)
	}
	for _, e := range list {
		if !e.Read {
			t.Errorf("unread after mark --all: %+v", e)
		}
	}
}

// `life feed play` starts the player of [player] on an entry's video or
// audio and marks it read (decision 0120).
func TestFeedPlayCLI(t *testing.T) {
	c := newCLI(t)
	feed := id(c.ok("feed", "add", "--no-fetch", "https://www.youtube.com/feeds/videos.xml?channel_id=UCabcdefghijklmnopqrstuv", "--title", "Talks"))
	day := model.Timestamp{Time: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}
	video := &model.Entry{ID: model.NewID(), Key: "v", Title: "A talk", URL: "https://www.youtube.com/watch?v=abc123", Published: day}
	episode := &model.Entry{ID: model.NewID(), Key: "e", Title: "Episode 1", URL: "https://pod.example/1", Published: day,
		Enclosure: &model.EntryMedia{URL: "https://cdn.example/1.mp3", Type: "audio/mpeg"}}
	post := &model.Entry{ID: model.NewID(), Key: "p", Title: "A post", URL: "https://blog.example/p", Published: day}
	addEntries(t, c, feed, video, episode, post)

	dir := filepath.Join(c.vars["XDG_CONFIG_HOME"], "life")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[player]\nquality = \"720\"\nconfig_dir = \"~/.config/mpv-feeds\"\ncommand = [\"mpv\", \"--fs\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := []string{"mpv", "--force-window=immediate", "--ytdl-format=bestvideo[height<=?720]+bestaudio/best[height<=?720]/best",
		"--config-dir=" + filepath.Join(c.home, ".config/mpv-feeds"), "--fs", "https://www.youtube.com/watch?v=abc123"}

	out := c.ok("feed", "play", "--print", entryRef(video.ID))
	if out != shellJoin(want)+"\n" || len(c.played) != 0 {
		t.Errorf("--print = %q, started %q", out, c.played)
	}
	if strings.Contains(c.ok("feed", "entries", "--all", "--json"), `"read":true`) {
		t.Error("--print marked the entry read")
	}
	c.ok("feed", "play", entryRef(video.ID))
	if len(c.played) != 1 || !reflect.DeepEqual(c.played[0], want) {
		t.Errorf("started %q, want %q", c.played, want)
	}
	if strings.Contains(c.ok("feed", "entries"), "A talk") {
		t.Error("a played entry is still unread")
	}
	c.ok("feed", "play", "--keep-unread", episode.ID)
	if got := c.played[len(c.played)-1]; got[len(got)-1] != "https://cdn.example/1.mp3" {
		t.Errorf("episode played %q", got)
	}
	if !strings.Contains(c.ok("feed", "entries"), "Episode 1") {
		t.Error("--keep-unread marked it read")
	}
	if errOut := c.fails(exitInvalid, "feed", "play", post.ID); !strings.Contains(errOut, "not a video") {
		t.Errorf("a post: %s", errOut)
	}
	c.fails(exitNotFound, "feed", "play", "zzzzzzzz")
	c.noPlayer = true
	if errOut := c.fails(exitError, "feed", "play", episode.ID); !strings.Contains(errOut, `"mpv" is not installed`) {
		t.Errorf("no mpv: %s", errOut)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[player]\nenabled = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if errOut := c.fails(exitInvalid, "feed", "play", episode.ID); !strings.Contains(errOut, "player is off") {
		t.Errorf("off: %s", errOut)
	}
}
