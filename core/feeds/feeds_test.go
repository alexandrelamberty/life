package feeds

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func day(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestParse(t *testing.T) {
	cases := []struct {
		file, url string
		kind      string
		title     string
		site      string
		first     Entry
		n         int
	}{
		{"rss2.xml", "https://example.org/feed.xml", KindRSS, "Example Blog", "https://example.org/",
			Entry{Key: "post-1", URL: "https://example.org/2026/first", Title: "First post", Author: "Ada",
				Published: day("2026-12-15T09:00:00Z"), Summary: "<p>Short</p>", Content: "<p>The whole <b>post</b></p>"}, 3},
		{"rss1.rdf", "https://old.example.net/index.rdf", KindRSS, "Old Site", "https://old.example.net/",
			Entry{Key: "https://old.example.net/a", URL: "https://old.example.net/a", Title: "A",
				Published: day("2026-12-01T12:00:00Z"), Updated: day("2026-12-01T12:00:00Z")}, 1},
		{"atom.xml", "https://atom.example.com/feed.atom", KindAtom, "Atom Example", "https://atom.example.com/",
			Entry{Key: "tag:atom.example.com,2026:hello", URL: "https://atom.example.com/hello", Title: "Hello", Author: "Grace",
				Published: day("2026-12-17T18:30:02Z"), Updated: day("2026-12-17T18:30:02Z"), Summary: "Hi there"}, 1},
		{"feed.json", "https://json.example.com/feed.json", KindJSON, "JSON Example", "https://json.example.com/",
			Entry{Key: "1", URL: "https://json.example.com/1", Title: "One", Author: "Lin", Published: day("2026-12-10T09:00:00Z"),
				Content: "<p>One</p>", Image: "https://json.example.com/1.png"}, 1},
		{"youtube.xml", "https://www.youtube.com/feeds/videos.xml?channel_id=UCabcdefghijklmnopqrstuv", KindYouTube, "A Channel",
			"https://www.youtube.com/channel/UCabcdefghijklmnopqrstuv",
			Entry{Key: "yt:dQw4w9WgXcQ", URL: "https://www.youtube.com/watch?v=dQw4w9WgXcQ", Title: "A video", Author: "A Channel",
				Published: day("2026-12-12T15:00:00Z"), Updated: day("2026-12-13T01:00:00Z"), Summary: "What the video is about",
				Image: "https://i1.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg"}, 1},
		{"latin1.xml", "https://latin.example.fr/rss", KindRSS, "Café Crème", "https://latin.example.fr/",
			Entry{Key: "https://latin.example.fr/ete", URL: "https://latin.example.fr/ete", Title: "Été"}, 1},
	}
	for _, c := range cases {
		f, err := Parse(read(t, c.file), c.url)
		if err != nil {
			t.Errorf("%s: %v", c.file, err)
			continue
		}
		if f.URL != c.url || f.Kind != c.kind || f.Title != c.title || f.Site != c.site || len(f.Entries) != c.n {
			t.Errorf("%s: url %q kind %q title %q site %q, %d entries", c.file, f.URL, f.Kind, f.Title, f.Site, len(f.Entries))
			continue
		}
		if !reflect.DeepEqual(f.Entries[0], c.first) {
			t.Errorf("%s: first entry\n got %+v\nwant %+v", c.file, f.Entries[0], c.first)
		}
	}
}

func TestParseEntries(t *testing.T) {
	f, err := Parse(read(t, "rss2.xml"), "https://example.org/feed.xml")
	if err != nil {
		t.Fatal(err)
	}
	if f.Image != "https://example.org/logo.png" {
		t.Errorf("relative channel image: %q", f.Image)
	}
	ep := f.Entries[1]
	if ep.Key != "https://example.org/2026/ep2" || ep.Enclosure == nil ||
		*ep.Enclosure != (Media{URL: "https://cdn.example.org/ep2.mp3", Type: "audio/mpeg", Length: 12345}) {
		t.Errorf("no guid → link as key, enclosure: %+v %+v", ep, ep.Enclosure)
	}
	note := f.Entries[2]
	if !strings.HasPrefix(note.Key, "sha256:") || !strings.HasSuffix(note.Title, "…") || len([]rune(note.Title)) != 81 {
		t.Errorf("no title, no link: key %q title %q", note.Key, note.Title)
	}
	again, _ := Parse(read(t, "rss2.xml"), "https://example.org/feed.xml")
	if again.Entries[2].Key != note.Key {
		t.Error("hash key differs between reads")
	}
}

func TestParseNotFeed(t *testing.T) {
	for _, s := range []string{
		"<!DOCTYPE html><html><head><title>x</title></head><body>hi</body></html>",
		"<html><body>hello</body></html>",
		"just text",
		"",
	} {
		if _, err := Parse([]byte(s), "https://example.org/"); !errors.Is(err, ErrNotFeed) {
			t.Errorf("%q: err = %v, want ErrNotFeed", s, err)
		}
	}
}

func TestFetch(t *testing.T) {
	feed := read(t, "atom.xml")
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/feed":
			if r.Header.Get("User-Agent") != UserAgent {
				http.Error(w, "agent", 400)
				return
			}
			if r.Header.Get("If-None-Match") == `"v1"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Last-Modified", "Thu, 17 Dec 2026 18:30:02 GMT")
			w.Write(feed)
		case "/old":
			http.Redirect(w, r, "/older", http.StatusMovedPermanently)
		case "/older":
			http.Redirect(w, r, "/feed", http.StatusPermanentRedirect)
		case "/temp":
			http.Redirect(w, r, "/old", http.StatusFound)
		case "/gone":
			w.WriteHeader(http.StatusGone)
		case "/huge":
			w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>`))
			w.Write(bytes.Repeat([]byte("x"), MaxFeed))
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<!doctype html><html><body>no</body></html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx, c := context.Background(), srv.Client()

	res, err := Fetch(ctx, c, srv.URL+"/feed", Validators{})
	if err != nil || res.NotModified || res.Feed == nil || res.Feed.Title != "Atom Example" || res.Moved != "" ||
		res.Validators != (Validators{ETag: `"v1"`, LastModified: "Thu, 17 Dec 2026 18:30:02 GMT"}) {
		t.Fatalf("first read: %+v, %v", res, err)
	}
	res, err = Fetch(ctx, c, srv.URL+"/feed", res.Validators)
	if err != nil || !res.NotModified || res.Feed != nil || res.Validators.ETag != `"v1"` {
		t.Errorf("conditional read: %+v, %v", res, err)
	}
	res, err = Fetch(ctx, c, srv.URL+"/old", Validators{})
	if err != nil || res.Moved != srv.URL+"/feed" || res.Feed.URL != srv.URL+"/feed" {
		t.Errorf("permanent redirects: %+v, %v", res, err)
	}
	res, err = Fetch(ctx, c, srv.URL+"/temp", Validators{})
	if err != nil || res.Moved != "" {
		t.Errorf("a temporary redirect on the way: %+v, %v", res, err)
	}
	if _, err := Fetch(ctx, c, srv.URL+"/gone", Validators{}); !errors.Is(err, ErrGone) {
		t.Errorf("410: %v", err)
	}
	if _, err := Fetch(ctx, c, srv.URL+"/huge", Validators{}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("too large: %v", err)
	}
	if _, err := Fetch(ctx, c, srv.URL+"/page", Validators{}); !errors.Is(err, ErrNotFeed) {
		t.Errorf("a page: %v", err)
	}
	if _, err := Fetch(ctx, c, srv.URL+"/nothing", Validators{}); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("404: %v", err)
	}
	for _, bad := range []string{"ftp://x/feed", "file:///etc/passwd", "feed"} {
		if _, err := Fetch(ctx, c, bad, Validators{}); err == nil {
			t.Errorf("%s fetched", bad)
		}
	}
}

func TestDiscover(t *testing.T) {
	rss, atom := read(t, "rss2.xml"), read(t, "atom.xml")
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		html := func(s string) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, s)
		}
		switch r.URL.Path {
		case "/blog/":
			html(`<!doctype html><html><head><base href="/blog/">
<link rel="alternate" type="application/rss+xml" title="Comments" href="comments.xml">
<link rel="alternate" type="application/atom+xml" href="feed.atom">
<link rel="alternate" type="application/rss+xml" title="Posts" href="` + srvURL + `/blog/rss.xml">
<link rel="alternate" type="application/rss+xml" href="broken.xml">
<link rel="stylesheet" href="s.css">
</head><body><link rel="alternate" type="application/rss+xml" href="/in-body.xml"></body></html>`)
		case "/blog/feed.atom":
			w.Write(atom)
		case "/blog/rss.xml", "/blog/comments.xml", "/feed.xml":
			w.Write(rss)
		case "/blog/broken.xml":
			html("<html>not a feed</html>")
		case "/plain/":
			html(`<html><head><title>No links</title></head><body></body></html>`)
		case "/nothing/":
			html(`<html><head></head></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL
	ctx, c := context.Background(), srv.Client()

	got, err := Discover(ctx, c, srv.URL+"/blog/")
	var urls []string
	for _, g := range got {
		urls = append(urls, g.URL)
	}
	want := []string{srv.URL + "/blog/feed.atom", srv.URL + "/blog/rss.xml", srv.URL + "/blog/comments.xml"}
	if err != nil || !reflect.DeepEqual(urls, want) {
		t.Fatalf("page links: %v %v, want %v (comment feeds last, broken and body links left out)", urls, err, want)
	}
	if got[0].Kind != KindAtom || got[0].Title != "Atom Example" || got[0].Entries != 1 || got[0].Site != "https://atom.example.com/" {
		t.Errorf("candidate: %+v", got[0])
	}
	if len(got[0].Latest) != 1 || got[0].Latest[0].Title == "" || got[0].Last.IsZero() {
		t.Errorf("candidate preview: %+v", got[0])
	}

	got, err = Discover(ctx, c, srv.URL+"/blog/rss.xml")
	if err != nil || len(got) != 1 || got[0].URL != srv.URL+"/blog/rss.xml" || got[0].Kind != KindRSS {
		t.Errorf("a feed itself: %+v %v", got, err)
	}
	got, err = Discover(ctx, c, srv.URL+"/plain/")
	if err != nil || len(got) != 1 || got[0].URL != srv.URL+"/feed.xml" {
		t.Errorf("a usual address: %+v %v", got, err)
	}
	// Without a scheme, https is tried: the test server speaks http, so it fails.
	if _, err := Discover(ctx, c, strings.TrimPrefix(srv.URL, "http://")+"/plain/"); err == nil {
		t.Error("no scheme: https expected")
	}
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html><head></head></html>"))
	}))
	defer srv2.Close()
	if _, err := Discover(ctx, srv2.Client(), srv2.URL+"/x"); !errors.Is(err, ErrNoFeed) {
		t.Errorf("no feed: %v", err)
	}
}

func TestYouTubeFeed(t *testing.T) {
	const feed = "https://www.youtube.com/feeds/videos.xml"
	cases := map[string]string{
		"https://www.youtube.com/channel/UCabcdefghijklmnopqrstuv":                    feed + "?channel_id=UCabcdefghijklmnopqrstuv",
		"https://youtube.com/channel/UCabcdefghijklmnopqrstuv/videos":                 feed + "?channel_id=UCabcdefghijklmnopqrstuv",
		"https://m.youtube.com/playlist?list=PL0123456789":                            feed + "?playlist_id=PL0123456789",
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=PLabc":                      feed + "?playlist_id=PLabc",
		"http://www.youtube.com/feeds/videos.xml?channel_id=UCabcdefghijklmnopqrstuv": feed + "?channel_id=UCabcdefghijklmnopqrstuv",
		"https://www.youtube.com/@somebody":                                           "",
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ":                                 "",
		"https://www.youtube.com/channel/notachannel":                                 "",
		"https://example.org/channel/UCabcdefghijklmnopqrstuv":                        "",
	}
	for in, want := range cases {
		u, _ := url.Parse(in)
		if got := YouTubeFeed(u); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
	pages := map[string]string{
		`<meta itemprop="channelId" content="UCabcdefghijklmnopqrstuv">`:                         "UCabcdefghijklmnopqrstuv",
		`{"externalId":"UCabcdefghijklmnopqrstuv","x":1}`:                                        "UCabcdefghijklmnopqrstuv",
		`<link rel="canonical" href="https://www.youtube.com/channel/UCabcdefghijklmnopqrstuv">`: "UCabcdefghijklmnopqrstuv",
		`<p>nothing</p>`: "",
	}
	for page, want := range pages {
		if got := channelID([]byte(page)); got != want {
			t.Errorf("%s: %q, want %q", page, got, want)
		}
	}
}

func TestOPML(t *testing.T) {
	f, err := os.Open("testdata/subscriptions.opml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := ReadOPML(f)
	if err != nil {
		t.Fatal(err)
	}
	want := []Outline{
		{Title: "The Go Blog", URL: "https://go.dev/blog/feed.atom", Site: "https://go.dev/blog", Folder: []string{"Dev", "Go"}},
		{Title: "Svelte", URL: "https://svelte.dev/blog/rss.xml", Folder: []string{"Dev"}},
		{Title: "Loose", URL: "https://loose.example.com/feed", Folder: []string{"News", "World"}},
		{Title: "No folder", URL: "https://plain.example.com/rss", Description: "Plain"},
		{Title: "Again", URL: "http://www.go.dev/blog/feed.atom/"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("read:\n got %+v\nwant %+v", got, want)
	}
	var buf bytes.Buffer
	if err := WriteOPML(&buf, "Life feeds", want, time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	written := buf.String()
	back, err := ReadOPML(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, want) {
		t.Errorf("round trip:\n got %+v\nwant %+v\n%s", back, want, written)
	}
	if !strings.Contains(written, `<title>Life feeds</title>`) || !strings.Contains(written, `version="2.0"`) {
		t.Errorf("head: %s", written)
	}
	latin := "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><opml><body><outline text=\"Caf\xe9\" xmlUrl=\"https://c.example/f\"/></body></opml>"
	if got, err := ReadOPML(strings.NewReader(latin)); err != nil || len(got) != 1 || got[0].Title != "Café" {
		t.Errorf("latin-1: %+v %v", got, err)
	}
	if _, err := ReadOPML(strings.NewReader("not xml")); err == nil {
		t.Error("not OPML accepted")
	}
}

func TestSortOutlines(t *testing.T) {
	fs := []Outline{{Title: "b", Folder: []string{"Z"}}, {Title: "B"}, {Title: "a"}, {Title: "c", Folder: []string{"A"}}}
	SortOutlines(fs)
	var got []string
	for _, f := range fs {
		got = append(got, f.Title)
	}
	if strings.Join(got, ",") != "a,B,c,b" {
		t.Errorf("order: %v", got)
	}
}
