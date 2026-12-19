package services

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

var testPNG = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82")

func TestWebAddress(t *testing.T) {
	for in, want := range map[string]string{
		"go.dev/doc": "https://go.dev/doc", " https://go.dev ": "https://go.dev", "localhost:8080/x": "localhost:8080/x",
		"192.168.1.2:8080": "https://192.168.1.2:8080", "javascript:alert(1)": "javascript:alert(1)", "words only": "words only",
		"file:///tmp/a.html": "file:///tmp/a.html", "mailto:a@b.org": "mailto:a@b.org",
	} {
		if got := webAddress(in); got != want {
			t.Errorf("webAddress(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBookmarkAdd(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<head><title>The Go blog</title></head>"))
	}))
	defer srv.Close()
	a.Bookmarks.client = srv.Client()

	got, err := a.Bookmarks.Add(NewBookmark{URL: srv.URL + "/blog/", Category: "toolbar/dev", ReadLater: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.Existing || got.Item.Title != "The Go blog" || got.Item.Type != "bookmark" || got.Item.Notebook != "bookmarks" {
		t.Fatalf("added %+v", got.Item)
	}
	fields := map[string]string{}
	for _, f := range got.Item.Fields {
		fields[f.Name] = f.Value
	}
	if fields["url"] != srv.URL+"/blog/" || fields["site"] != srv.URL || fields["category"] != "toolbar / dev" || fields["read_status"] != "unread" {
		t.Errorf("fields %v", fields)
	}
	// The same page again (no slash, www-less already): the first is returned.
	again, err := a.Bookmarks.Add(NewBookmark{URL: srv.URL + "/blog?utm_source=x", Title: "Other"})
	if err != nil || !again.Existing || again.Item.ID != got.Item.ID {
		t.Errorf("again %+v, %v", again, err)
	}
	if same, err := a.Bookmarks.SameURL(srv.URL + "/blog"); err != nil || same == nil || same.ID != got.Item.ID || same.URL != srv.URL+"/blog/" {
		t.Errorf("SameURL %+v, %v", same, err)
	}
	if same, _ := a.Bookmarks.SameURL("https://elsewhere.example/"); same != nil {
		t.Errorf("SameURL found %+v", same)
	}
	// A page that cannot be read: the URL is the title.
	off, err := a.Bookmarks.Add(NewBookmark{URL: "http://127.0.0.1:1/nothing"})
	if err != nil || off.Item.Title != "http://127.0.0.1:1/nothing" {
		t.Errorf("offline add %+v, %v", off, err)
	}
	if _, err := a.Bookmarks.Add(NewBookmark{URL: "  "}); err == nil {
		t.Error("an empty URL added")
	}
	if _, err := a.Bookmarks.Add(NewBookmark{URL: "not a url"}); err == nil {
		t.Error("words added as a URL")
	}

	// Bookmarks are not in the list of all items, nor its count; they are in
	// their own list and their notebook's (decision 0114).
	all := must[[]ItemSummary](t)(a.Items.List(ItemFilter{}))
	for _, it := range all {
		if it.Type == "bookmark" {
			t.Errorf("bookmark %q in all items", it.Title)
		}
	}
	marks := must[[]ItemSummary](t)(a.Items.List(ItemFilter{Type: "bookmark"}))
	if len(marks) != 2 {
		t.Errorf("%d bookmarks listed", len(marks))
	}
	c := must[*Counts](t)(a.Items.Counts(nil))
	if c.All != len(all) || c.Types["bookmark"] != 2 {
		t.Errorf("counts all %d (list %d), bookmarks %d", c.All, len(all), c.Types["bookmark"])
	}
	if f := must[[]ItemSummary](t)(a.Items.List(ItemFilter{Type: "bookmark", Text: "blog"})); len(f) != 1 {
		t.Errorf("text filter on the URL: %d", len(f))
	}
}

func TestBookmarkImportExport(t *testing.T) {
	e := newEnv(t)
	a, _ := newApp(t, e, nil)
	dir := filepath.Join(e.dir, "config", "chromium")
	if runtime.GOOS == "windows" {
		dir = filepath.Join(e.vars["LOCALAPPDATA"], "Chromium", "User Data")
	}
	if err := os.MkdirAll(filepath.Join(dir, "Default"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "Default", "Bookmarks"), []byte(`{"roots": {"bookmark_bar": {"type": "folder", "children": [
		{"type": "url", "name": "Go", "url": "https://go.dev/"},
		{"type": "folder", "name": "News", "children": [{"type": "url", "name": "LWN", "url": "https://lwn.net/"}]}]}}}`), 0o644)
	ps, err := a.Bookmarks.Browsers()
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 1 || ps[0].Browser != "chromium" || !ps[0].Default {
		t.Fatalf("browsers %+v", ps)
	}
	dry, err := a.Bookmarks.Import(BookmarkSource{File: ps[0].File}, true)
	if err != nil || dry.Added != 2 {
		t.Fatalf("dry run %+v, %v", dry, err)
	}
	rep, err := a.Bookmarks.Import(BookmarkSource{File: ps[0].File, Notebook: "links"}, false)
	if err != nil || rep.Added != 2 || rep.Notebook != "links" {
		t.Fatalf("import %+v, %v", rep, err)
	}
	html, err := a.Bookmarks.Export(false)
	if err != nil || !strings.Contains(html, `PERSONAL_TOOLBAR_FOLDER="true"`) || !strings.Contains(html, "<H3>News</H3>") {
		t.Errorf("export %v:\n%s", err, html)
	}
	if _, err := a.Bookmarks.Import(BookmarkSource{File: filepath.Join(e.dir, "none.html")}, true); err == nil {
		t.Error("a missing file imported")
	}

	phone, _ := newApp(t, newEnv(t), func(o *Options) { o.Platform = AndroidPlatform })
	if _, err := phone.Bookmarks.Browsers(); err != ErrNotOnPlatform {
		t.Errorf("phone browsers: %v", err)
	}
}

func TestFavicons(t *testing.T) {
	var hits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<head><link rel="icon" href="/i.png"></head>`))
	})
	mux.HandleFunc("/i.png", func(w http.ResponseWriter, r *http.Request) { w.Write(testPNG) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	bare := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.NotFound(w, r)
	}))
	defer bare.Close()

	e := newEnv(t)
	a, _ := newApp(t, e, nil)
	a.Bookmarks.client = srv.Client()
	h := a.FaviconHandler()
	get := func(host string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", FaviconPrefix+host, nil))
		return w
	}
	host := strings.TrimPrefix(srv.URL, "http://") // https fails on it: http is tried next
	w := get(host)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Body.Len() != len(testPNG) {
		t.Fatalf("favicon: %d %s %d", w.Code, w.Header().Get("Content-Type"), w.Body.Len())
	}
	n := hits.Load()
	if w = get(host); w.Code != 200 || hits.Load() != n {
		t.Errorf("second request: %d, %d fetches more", w.Code, hits.Load()-n)
	}
	icon, _ := a.Bookmarks.icons.paths(host)
	if _, err := os.Stat(icon); err != nil || !strings.HasPrefix(icon, filepath.Join(e.dir, "state")) {
		t.Errorf("cache file %s: %v", icon, err)
	}

	// A site without an icon: asked once, then not for a week.
	bhost := strings.TrimPrefix(bare.URL, "http://")
	if w = get(bhost); w.Code != 404 {
		t.Errorf("no icon: %d", w.Code)
	}
	n = hits.Load()
	if w = get(bhost); w.Code != 404 || hits.Load() != n {
		t.Errorf("no icon again: %d, %d fetches more", w.Code, hits.Load()-n)
	}

	for _, bad := range []string{"..%2F..%2Fetc", "UPPER..x", "a/b", ""} {
		if w = get(bad); w.Code != 404 {
			t.Errorf("%q: %d", bad, w.Code)
		}
	}

	// app.favicons = false: nothing is fetched.
	off := newEnv(t)
	off.writeConfig(t, "[app]\nfavicons = false\n")
	b, _ := newApp(t, off, nil)
	b.Bookmarks.client = srv.Client()
	w = httptest.NewRecorder()
	n = hits.Load()
	b.FaviconHandler().ServeHTTP(w, httptest.NewRequest("GET", FaviconPrefix+host, nil))
	if w.Code != 404 || hits.Load() != n {
		t.Errorf("favicons off: %d, %d fetches", w.Code, hits.Load()-n)
	}
}
