package services

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"life/core/bookmarks"
	"life/core/store"
)

// addBookmark saves a bookmark added days ago in folder (levels split by
// " / "), with tags.
func addBookmark(t *testing.T, a *App, title, url, folder string, days int, tags ...string) string {
	t.Helper()
	b := bookmarks.Bookmark{Title: title, URL: url, Tags: tags, Added: time.Now().Add(-time.Duration(days) * 24 * time.Hour)}
	if folder != "" {
		b.Folder = strings.Split(folder, " / ")
	}
	it, err := bookmarks.ToItem(b, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := a.c.Items.Save(context.Background(), it, ""); err != nil {
		t.Fatal(err)
	}
	return it.ID
}

func titles(p *BookmarkPage) []string {
	out := []string{}
	for _, r := range p.Rows {
		out = append(out, r.Title)
	}
	return out
}

func TestBookmarkLibrary(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	ctx := context.Background()
	hf := addBookmark(t, a, "Hugging Face", "https://huggingface.co/", "Toolbar / AI / Research", 40, "ai", "models")
	addBookmark(t, a, "Spaces", "https://huggingface.co/spaces", "Toolbar / AI / Code", 30, "ai")
	addBookmark(t, a, "Ollama", "https://ollama.com/", "Toolbar / AI", 20)
	addBookmark(t, a, "Go blog", "https://go.dev/blog", "Toolbar / Dev", 10, "dev/go")
	inbox := addBookmark(t, a, "New thing", "https://new.example/", "", 1)
	addBookmark(t, a, "Other one", "https://other.example/", "Other", 3, "ai")
	gone := addBookmark(t, a, "Gone page", "https://gone.example/x", "Toolbar / Dev", 60)
	if _, err := a.Items.SetMany([]string{inbox}, []string{"read_status=unread"}); err != nil {
		t.Fatal(err)
	}
	if err := a.c.DB.PutLinkCheck(ctx, "web://gone.example/x", store.LinkCheck{Status: "gone", Code: 404}, time.Now()); err != nil {
		t.Fatal(err)
	}
	q := func(q BookmarkQuery) []string {
		t.Helper()
		p, err := a.Bookmarks.Library(q)
		if err != nil {
			t.Fatal(err)
		}
		return titles(p)
	}
	cases := []struct {
		name string
		q    BookmarkQuery
		want []string
	}{
		{"all by folder", BookmarkQuery{}, []string{"New thing", "Other one", "Ollama", "Spaces", "Hugging Face", "Go blog", "Gone page"}},
		{"folder with subfolders", BookmarkQuery{Folder: "toolbar / ai"}, []string{"Ollama", "Spaces", "Hugging Face"}},
		{"folder alone", BookmarkQuery{Folder: "Toolbar / AI", Exact: true}, []string{"Ollama"}},
		{"unsorted", BookmarkQuery{View: "unsorted", Sort: "added"}, []string{"Other one", "New thing"}},
		{"later", BookmarkQuery{View: "later"}, []string{"New thing"}},
		{"week", BookmarkQuery{View: "week"}, []string{"New thing", "Other one"}},
		{"broken", BookmarkQuery{View: "broken"}, []string{"Gone page"}},
		{"tag with children", BookmarkQuery{Tag: "dev"}, []string{"Go blog"}},
		{"site", BookmarkQuery{Site: "huggingface.co", Sort: "title"}, []string{"Hugging Face", "Spaces"}},
		{"status none", BookmarkQuery{Status: "none", Folder: "Toolbar / Dev"}, []string{"Go blog", "Gone page"}},
		{"added month", BookmarkQuery{Added: "month", Sort: "added", Desc: true}, []string{"New thing", "Other one", "Go blog", "Ollama", "Spaces"}},
		{"query words and #tag", BookmarkQuery{Query: "#models face"}, []string{"Hugging Face"}},
		{"query matches address and folder", BookmarkQuery{Query: "ollama.com"}, []string{"Ollama"}},
		{"query folder", BookmarkQuery{Query: "research"}, []string{"Hugging Face"}},
		{"sort link: broken first", BookmarkQuery{Folder: "Toolbar / Dev", Sort: "link"}, []string{"Gone page", "Go blog"}},
		{"sort tags: untagged last", BookmarkQuery{Folder: "Toolbar / AI", Sort: "tags"}, []string{"Spaces", "Hugging Face", "Ollama"}},
		{"page", BookmarkQuery{Sort: "title", Offset: 2, Limit: 2}, []string{"Hugging Face", "New thing"}},
		{"offset past the end", BookmarkQuery{Offset: 99}, []string{}},
	}
	for _, c := range cases {
		if got := q(c.q); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	p, _ := a.Bookmarks.Library(BookmarkQuery{Folder: "Toolbar / AI", Limit: 1})
	if p.Total != 3 || p.Folders != 3 || len(p.Rows) != 1 {
		t.Errorf("page totals %d %d %d", p.Total, p.Folders, len(p.Rows))
	}
	if _, err := a.Bookmarks.Library(BookmarkQuery{View: "nope"}); err == nil {
		t.Error("a bad view: want an error")
	}
	if _, err := a.Bookmarks.Library(BookmarkQuery{Notebook: "missing"}); err == nil {
		t.Error("a missing notebook: want an error")
	}
	if got := q(BookmarkQuery{Notebook: "inbox", Folder: "Toolbar / Dev"}); len(got) != 2 {
		t.Errorf("notebook inbox: %q", got)
	}

	all, _ := a.Bookmarks.Library(BookmarkQuery{Sort: "title"})
	var hfRow, goneRow BookmarkRow
	for _, r := range all.Rows {
		switch r.ID {
		case hf:
			hfRow = r
		case gone:
			goneRow = r
		}
	}
	if hfRow.Folder != "Research" || hfRow.Host != "huggingface.co" || hfRow.Link != "" || hfRow.Unsorted || hfRow.Created == "" {
		t.Errorf("row %+v", hfRow)
	}
	if !goneRow.Broken || goneRow.Link != "gone" || goneRow.Code != 404 {
		t.Errorf("gone row %+v", goneRow)
	}

	ov, err := a.Bookmarks.Overview()
	if err != nil {
		t.Fatal(err)
	}
	if ov.Views["all"] != 7 || ov.Views["unsorted"] != 2 || ov.Views["broken"] != 1 || ov.Views["later"] != 1 {
		t.Errorf("views %v", ov.Views)
	}
	if len(ov.Tags) == 0 || ov.Tags[0] != (Tag{Name: "ai", Count: 3}) {
		t.Errorf("tags %v", ov.Tags)
	}
	if ov.Checks.Available || !ov.Checks.Enabled {
		t.Errorf("checks %+v", ov.Checks)
	}
}

func TestBookmarkDetailTriageMerge(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	ctx := context.Background()
	// The copy sits in Mobile: show every root.
	if _, err := a.Bookmarks.SetLibraryOptions(LibraryOptions{Hidden: []string{}}); err != nil {
		t.Fatal(err)
	}
	research := addBookmark(t, a, "Hugging Face docs", "https://huggingface.co/docs", "Toolbar / AI / Research", 40, "ai")
	addBookmark(t, a, "Models hub", "https://huggingface.co/models", "Toolbar / AI / Research", 30, "models")
	addBookmark(t, a, "Code models", "https://github.com/models", "Toolbar / AI / Code", 30)
	card := addBookmark(t, a, "Hugging Face", "https://huggingface.co/", "", 5)
	similar := addBookmark(t, a, "Datasets", "https://huggingface.co/datasets", "Other", 4)
	addBookmark(t, a, "Cooking", "https://food.example/", "", 3)
	copy1 := addBookmark(t, a, "Hugging Face (again)", "http://www.huggingface.co", "Mobile", 2)
	if _, err := a.Items.Set(card, []string{"links+=" + research}); err != nil {
		t.Fatal(err)
	}
	a.c.DB.PutLinkCheck(ctx, "web://huggingface.co", store.LinkCheck{Status: "ok", Code: 200, Description: "The AI community", Image: "https://huggingface.co/i.png"}, time.Now())

	d, err := a.Bookmarks.Detail(card)
	if err != nil {
		t.Fatal(err)
	}
	if d.Description != "The AI community" || !d.Preview || d.Checked == "" || d.Notebook == "" ||
		len(d.Links) != 1 || d.Links[0].ID != research || len(d.Copies) != 1 || d.Copies[0].ID != copy1 || !d.Row.Duplicate {
		t.Errorf("detail %+v", d)
	}
	if _, err := a.Bookmarks.Detail("01ZZZZZZZZZZZZZZZZZZZZZZZZ"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("missing: %v", err)
	}

	tc, err := a.Bookmarks.Triage(card)
	if err != nil {
		t.Fatal(err)
	}
	if len(tc.Folders) == 0 || tc.Folders[0] != "Toolbar / AI / Research" {
		t.Errorf("folders %q", tc.Folders)
	}
	if !reflect.DeepEqual(tc.Tags, []string{"ai", "models"}) {
		t.Errorf("tags %q", tc.Tags)
	}
	if len(tc.SameSite) != 2 {
		t.Errorf("same site %+v", tc.SameSite)
	}
	var sim []string
	for _, r := range tc.Similar {
		sim = append(sim, r.ID)
	}
	if !reflect.DeepEqual(sim, []string{similar, copy1}) && !reflect.DeepEqual(sim, []string{copy1, similar}) {
		t.Errorf("similar %q, want %s and %s", sim, similar, copy1)
	}

	groups, err := a.Bookmarks.TriageGroups()
	if err != nil {
		t.Fatal(err)
	}
	// Hugging Face, Datasets and the copy go to Research; Cooking has no suggestion.
	if len(groups) != 2 || groups[0].Folder != "Toolbar / AI / Research" || len(groups[0].Rows) != 3 ||
		groups[1].Folder != "" || len(groups[1].Rows) != 1 || groups[1].Rows[0].Title != "Cooking" {
		t.Errorf("groups %+v", groups)
	}
	if groups[0].Rows[0].ID != card { // oldest first
		t.Errorf("group order %q", groups[0].Rows[0].Title)
	}

	if err := a.Bookmarks.Opened([]string{card}); err != nil {
		t.Fatal(err)
	}
	if d, _ := a.Bookmarks.Detail(copy1); d.Row.Opened == "" { // one address, one state
		t.Error("opened not shared by the copy")
	}

	merged, err := a.Bookmarks.Merge(card, []string{copy1})
	if err != nil {
		t.Fatal(err)
	}
	if merged.ID != card {
		t.Errorf("merged into %s", merged.ID)
	}
	if _, err := a.c.DB.Item(ctx, copy1); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("copy kept: %v", err)
	}
	if _, err := a.Bookmarks.Merge(card, []string{similar}); err == nil {
		t.Error("merging another address: want an error")
	}
}

func TestBookmarkFixURL(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	ctx := context.Background()
	id := addBookmark(t, a, "Old", "https://a.example/old", "Toolbar", 5)
	other := addBookmark(t, a, "Taken", "https://b.example/", "Toolbar", 5)
	if _, err := a.Bookmarks.FixURL(id); err == nil {
		t.Error("not moved: want an error")
	}
	a.c.DB.PutLinkCheck(ctx, "web://a.example/old", store.LinkCheck{Status: "moved", Code: 200, FinalURL: "https://b.example/"}, time.Now())
	if _, err := a.Bookmarks.FixURL(id); err == nil || !strings.Contains(err.Error(), "Taken") {
		t.Errorf("to a saved address: %v", err)
	}
	a.Items.Delete(other)
	it, err := a.Bookmarks.FixURL(id)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]string{}
	for _, f := range it.Fields {
		fields[f.Name] = f.Value
	}
	if fields["url"] != "https://b.example/" || fields["site"] != "https://b.example" {
		t.Errorf("fields %v", fields)
	}
	if st, _ := a.c.DB.BookmarkState(ctx, "web://b.example"); st.Status != "ok" {
		t.Errorf("new address state %+v", st)
	}
}

func TestLinkChecksAndPreview(t *testing.T) {
	a, rec := newApp(t, newEnv(t), nil)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<head><meta property="og:image" content="/pic.png"></head>`))
	})
	mux.HandleFunc("/pic.png", func(w http.ResponseWriter, r *http.Request) { w.Write(testPNG) })
	mux.HandleFunc("/gone", http.NotFound)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	a.Bookmarks.client = srv.Client()
	home := addBookmark(t, a, "Home", srv.URL+"/", "Toolbar", 5)
	addBookmark(t, a, "Gone", srv.URL+"/gone", "Toolbar", 5)

	if _, err := a.Bookmarks.CheckLinks(BookmarkQuery{}); !errors.Is(err, ErrNotOnPlatform) {
		t.Errorf("not started: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); a.Bookmarks.checks.run(ctx) }()
	defer func() { cancel(); <-done }()
	waitFor(t, "the checker", func() bool { return a.Bookmarks.LinkChecks().Available })

	n, err := a.Bookmarks.CheckLinks(BookmarkQuery{Folder: "Toolbar"})
	if err != nil || n != 2 {
		t.Fatalf("CheckLinks %d, %v", n, err)
	}
	waitFor(t, "the checks", func() bool { st := a.Bookmarks.LinkChecks(); return st.Last != "" && !st.Running })
	if rec.count(EventLinkChecks) < 2 {
		t.Errorf("%d check events", rec.count(EventLinkChecks))
	}
	p, _ := a.Bookmarks.Library(BookmarkQuery{View: "broken"})
	if got := titles(p); !reflect.DeepEqual(got, []string{"Gone"}) {
		t.Errorf("broken %q", got)
	}

	h := a.PreviewHandler()
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	if w := get(PreviewPrefix + home); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Errorf("preview %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	srv.Close() // kept: served from the cache now
	if w := get(PreviewPrefix + home); w.Code != 200 {
		t.Errorf("cached preview %d", w.Code)
	}
	for _, p := range []string{PreviewPrefix + "../../etc/passwd", PreviewPrefix + "01ZZZZZZZZZZZZZZZZZZZZZZZZ", PreviewPrefix} {
		if w := get(p); w.Code != 404 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
}

// A bookmark shown before the background checks reach it gets its page
// checked on the spot: the picture and description are there at once,
// the next triage cards are checked ahead, and a miss is not cached.
func TestPreviewChecksUnseenPage(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	var pages sync.Map // path -> times asked
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		n, _ := pages.LoadOrStore(r.URL.Path, new(atomic.Int32))
		n.(*atomic.Int32).Add(1)
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<head><meta property="og:description" content="About it"><meta property="og:image" content="/pic.png"></head>`))
	})
	mux.HandleFunc("/pic.png", func(w http.ResponseWriter, r *http.Request) { w.Write(testPNG) })
	mux.HandleFunc("/bare", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`<head></head>`)) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	a.Bookmarks.client = srv.Client()
	first := addBookmark(t, a, "First", srv.URL+"/a", "", 9)
	addBookmark(t, a, "Second", srv.URL+"/b", "", 8)
	bare := addBookmark(t, a, "Bare", srv.URL+"/bare", "Toolbar", 5)

	if p, _ := a.Bookmarks.Library(BookmarkQuery{View: "unsorted"}); len(p.Rows) != 2 || !p.Rows[0].Preview {
		t.Errorf("unchecked rows offer no preview: %+v", p.Rows)
	}
	d, err := a.Bookmarks.Detail(first)
	if err != nil || !d.Preview || d.Description != "" {
		t.Fatalf("unchecked detail: preview %v %q, %v", d.Preview, d.Description, err)
	}
	h := a.PreviewHandler()
	get := func(id string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", PreviewPrefix+id, nil))
		return w
	}
	if w := get(first); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("preview of an unchecked page: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if d, _ = a.Bookmarks.Detail(first); d.Description != "About it" || d.Checked == "" {
		t.Errorf("after the preview: %q, checked %q", d.Description, d.Checked)
	}
	get(first)
	if n, _ := pages.Load("/a"); n.(*atomic.Int32).Load() != 1 {
		t.Errorf("page /a asked %d times", n.(*atomic.Int32).Load())
	}

	// Triage checks the next unsorted ones ahead.
	if _, err := a.Bookmarks.Triage(first); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the next card checked", func() bool { _, ok := pages.Load("/b"); return ok })

	// A page without a picture: 404, not cached.
	if w := get(bare); w.Code != 404 || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("no picture: %d %q", w.Code, w.Header().Get("Cache-Control"))
	}
}

// The phone checks nothing, not even for a picture.
func TestPreviewNotOnPhone(t *testing.T) {
	a, _ := newApp(t, newEnv(t), func(o *Options) { o.Platform = AndroidPlatform })
	asked := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked = true }))
	defer srv.Close()
	a.Bookmarks.client = srv.Client()
	id := addBookmark(t, a, "Page", srv.URL+"/", "", 1)
	if d, _ := a.Bookmarks.Detail(id); d.Preview || d.Row.Preview {
		t.Error("preview offered on the phone")
	}
	w := httptest.NewRecorder()
	a.PreviewHandler().ServeHTTP(w, httptest.NewRequest("GET", PreviewPrefix+id, nil))
	if w.Code != 404 || asked {
		t.Errorf("phone: %d, site asked %v", w.Code, asked)
	}
}

// The view options are this device's: Mobile is hidden until shown, and a
// hidden root leaves every list, count and the triage queue; its bookmarks
// still open by their link.
func TestLibraryOptions(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	addBookmark(t, a, "Ollama", "https://ollama.com/", "Toolbar / AI", 2)
	addBookmark(t, a, "Agents", "https://agents.example/", "Toolbar / AI / Agents", 2)
	addBookmark(t, a, "Menu one", "https://menu.example/", "Menu / Read", 2)
	phone := addBookmark(t, a, "On the phone", "https://phone.example/", "Mobile", 2)
	addBookmark(t, a, "Recipe", "https://food.example/", "Recipes", 2)
	addBookmark(t, a, "Loose", "https://loose.example/", "", 2)

	v := must[*LibraryView](t)(a.Bookmarks.LibraryOptions())
	if v.RootFolders || !reflect.DeepEqual(v.Hidden, []string{"Mobile"}) {
		t.Fatalf("defaults: %+v", v.LibraryOptions)
	}
	got := map[string][3]int{}
	for _, s := range v.Sources {
		h := 0
		if s.Hidden {
			h = 1
		}
		got[s.Kind+":"+s.Root] = [3]int{s.Count, s.Folders, h}
	}
	want := map[string][3]int{"root:Toolbar": {2, 2, 0}, "root:Menu": {1, 1, 0}, "root:Other": {0, 0, 0}, "root:Mobile": {1, 0, 1}, "outside:": {1, 1, 0}, "none:": {1, 0, 0}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sources %v, want %v", got, want)
	}
	all := must[*BookmarkPage](t)(a.Bookmarks.Library(BookmarkQuery{}))
	if all.Total != 5 {
		t.Errorf("with Mobile hidden: %d bookmarks %v", all.Total, titles(all))
	}
	if c := must[*Counts](t)(a.Items.Counts(nil)); c.Types["bookmark"] != 5 {
		t.Errorf("the menu counts %d bookmarks, want 5", c.Types["bookmark"])
	}
	if _, err := a.Bookmarks.Detail(phone); err != nil {
		t.Errorf("a hidden bookmark by its link: %v", err)
	}
	unsorted := must[*BookmarkPage](t)(a.Bookmarks.Library(BookmarkQuery{View: "unsorted"}))
	if !reflect.DeepEqual(titles(unsorted), []string{"Loose"}) {
		t.Errorf("unsorted without Mobile: %v", titles(unsorted))
	}

	v = must[*LibraryView](t)(a.Bookmarks.SetLibraryOptions(LibraryOptions{RootFolders: true, Hidden: []string{"menu", "Nope", "Menu"}}))
	if !v.RootFolders || !reflect.DeepEqual(v.Hidden, []string{"Menu"}) {
		t.Fatalf("set: %+v", v.LibraryOptions)
	}
	all = must[*BookmarkPage](t)(a.Bookmarks.Library(BookmarkQuery{}))
	if all.Total != 5 || slices.Contains(titles(all), "Menu one") {
		t.Errorf("with Menu hidden: %v", titles(all))
	}
	v = must[*LibraryView](t)(a.Bookmarks.SetLibraryOptions(LibraryOptions{Hidden: []string{}}))
	if v.RootFolders || len(v.Hidden) != 0 {
		t.Errorf("nothing hidden: %+v", v.LibraryOptions)
	}
	if all = must[*BookmarkPage](t)(a.Bookmarks.Library(BookmarkQuery{})); all.Total != 6 {
		t.Errorf("everything: %d", all.Total)
	}
}

// Framable asks the site once whether its page may be shown live, and
// never on the phone.
func TestFramable(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/deny" {
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		}
	}))
	defer srv.Close()

	a, _ := newApp(t, newEnv(t), nil)
	a.Bookmarks.client = srv.Client()
	if !a.Bookmarks.Framable(srv.URL+"/open") || a.Bookmarks.Framable(srv.URL+"/deny") {
		t.Error("open or deny answered wrong")
	}
	a.Bookmarks.Framable(srv.URL + "/open")
	if n := asked.Load(); n != 2 {
		t.Errorf("site asked %d times, want 2 (answers kept)", n)
	}
	if a.Bookmarks.Framable("file:///etc/passwd") {
		t.Error("a file: URL framable")
	}

	phone, _ := newApp(t, newEnv(t), func(o *Options) { o.Platform = AndroidPlatform })
	phone.Bookmarks.client = srv.Client()
	if phone.Bookmarks.Framable(srv.URL+"/open") || asked.Load() != 2 {
		t.Error("the phone asked the site")
	}
}
