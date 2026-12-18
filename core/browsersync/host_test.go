package browsersync

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"life/core/bookmarks"
	"life/core/items"
	"life/core/model"
	"life/core/store"
)

var ctx = context.Background()

// browser is a fake browser: what the extension sees and does.
type browser struct {
	nodes  map[string]*Node
	order  []string
	nextID int
	roots  []string
	fail   map[string]bool // URLs whose changes fail
}

func newBrowser(roots ...string) *browser {
	if roots == nil {
		roots = ffRoots
	}
	return &browser{nodes: map[string]*Node{}, roots: roots, fail: map[string]bool{}}
}

func (b *browser) add(title, url string, path ...string) string {
	b.nextID++
	id := fmt.Sprintf("b%d", b.nextID)
	b.nodes[id] = &Node{ID: id, Title: title, URL: url, Path: path}
	b.order = append(b.order, id)
	return id
}

func (b *browser) list() []Node {
	var out []Node
	for _, id := range b.order {
		if n, ok := b.nodes[id]; ok {
			out = append(out, *n)
		}
	}
	return out
}

func (b *browser) apply(ops []Op) []Result {
	var rs []Result
	for _, op := range ops {
		if b.fail[op.URL] {
			rs = append(rs, Result{N: op.N, Error: "refused"})
			continue
		}
		switch op.Kind {
		case BrowserCreate:
			id := b.add(op.Title, strings.TrimSuffix(op.URL, "/")+"/", op.Path...) // the browser tidies URLs
			n := *b.nodes[id]
			rs = append(rs, Result{N: op.N, OK: true, Node: &n})
		case BrowserUpdate:
			n := b.nodes[op.Node]
			if op.Title != "" {
				n.Title = op.Title
			}
			if op.URL != "" {
				n.URL = op.URL
			}
			if op.Path != nil {
				n.Path = op.Path
			}
			c := *n
			rs = append(rs, Result{N: op.N, OK: true, Node: &c})
		case BrowserRemove:
			delete(b.nodes, op.Node)
			rs = append(rs, Result{N: op.N, OK: true})
		}
	}
	return rs
}

// sync runs one sync of b through a session, page by page.
func (b *browser) sync(t *testing.T, s *Session) *Reply {
	t.Helper()
	rep, err := s.Handle(ctx, &Request{Type: "sync", Target: "ff1", Browser: "firefox", Label: "Firefox", Roots: b.roots, Nodes: b.list()})
	if err != nil {
		t.Fatal(err)
	}
	for pages := 0; rep.Type == "ops"; pages++ {
		if pages > 100 {
			t.Fatal("no end")
		}
		rep, err = s.Handle(ctx, &Request{Type: "applied", Results: b.apply(rep.Ops)})
		if err != nil {
			t.Fatal(err)
		}
	}
	if rep.Type != "done" {
		t.Fatalf("reply %+v", rep)
	}
	return rep
}

func newSession(t *testing.T) (*Session, *store.DB) {
	t.Helper()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &Session{Items: items.New(db, "inbox"), Version: "test"}, db
}

func addItem(t *testing.T, svc *items.Service, title, url, cat string) *model.Item {
	t.Helper()
	it, err := svc.NewItem(model.TypeBookmark)
	if err != nil {
		t.Fatal(err)
	}
	m := it.Meta.(*model.BookmarkMeta)
	it.Title, m.URL, m.Category = title, url, cat
	if err := bookmarks.Save(ctx, svc, it, ""); err != nil {
		t.Fatal(err)
	}
	return it
}

// lifeState lists the bookmark items as "title url category [archived]".
func lifeState(t *testing.T, db *store.DB) []string {
	t.Helper()
	its, err := db.Items(ctx, store.ItemFilter{Type: model.TypeBookmark, Archived: store.ArchivedInclude})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, it := range its {
		m := it.Meta.(*model.BookmarkMeta)
		s := fmt.Sprintf("%s %s %q", it.Title, m.URL, m.Category)
		if it.Archived {
			s += " archived"
		}
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func (b *browser) state() []string {
	var out []string
	for _, n := range b.list() {
		out = append(out, fmt.Sprintf("%s %s %s", n.Title, n.URL, strings.Join(n.Path, "/")))
	}
	sort.Strings(out)
	return out
}

func same(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	sort.Strings(want)
	got = append([]string(nil), got...)
	sort.Strings(got)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s:\n  %s\nwant\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestSessionSyncs(t *testing.T) {
	s, db := newSession(t)
	goItem := addItem(t, s.Items, "Go", "https://go.dev/", "Toolbar / Dev")
	addItem(t, s.Items, "SQLite", "https://sqlite.org/", "")
	b := newBrowser()
	goNode := b.add("Go", "https://go.dev/", "toolbar", "Dev")
	b.add("Svelte", "https://svelte.dev/", "toolbar", "Dev")
	b.add("Go copy", "http://www.go.dev", "other")

	// First sync: pairs by URL, a new item, a new bookmark, the copy left.
	rep := b.sync(t, s)
	if st := rep.Stats; st == nil || st.LifeCreated != 1 || st.BrowserCreated != 1 || st.Skipped != 1 {
		t.Errorf("first stats %+v", rep.Stats)
	}
	same(t, "life", lifeState(t, db), `Go https://go.dev/ "Toolbar / Dev"`, `SQLite https://sqlite.org/ ""`,
		`Svelte https://svelte.dev/ "Toolbar / Dev"`)
	same(t, "browser", b.state(), "Go https://go.dev/ toolbar/Dev", "Go copy http://www.go.dev other",
		"Svelte https://svelte.dev/ toolbar/Dev", "SQLite https://sqlite.org/ other")
	if n, _ := db.CountBrowserPairs(ctx, "ff1"); n != 3 {
		t.Errorf("pairs %d", n)
	}
	if nb, _ := s.Items.CollectionSlug(ctx, itemByURL(t, db, "https://svelte.dev/").CollectionID); nb != "bookmarks" {
		t.Errorf("new item in %q", nb)
	}

	// Nothing changed: nothing to do.
	if rep := b.sync(t, s); *rep.Stats != (Stats{Skipped: 1}) {
		t.Errorf("idle stats %+v", rep.Stats)
	}

	// Renamed and moved in the browser.
	b.nodes[goNode].Title = "The Go language"
	b.nodes[goNode].Path = []string{"toolbar", "Lang"}
	b.sync(t, s)
	same(t, "life after browser change", lifeState(t, db), `The Go language https://go.dev/ "Toolbar / Lang"`,
		`SQLite https://sqlite.org/ ""`, `Svelte https://svelte.dev/ "Toolbar / Dev"`)

	// Changed in Life.
	it, _ := db.Item(ctx, goItem.ID)
	it.Title = "Go home"
	it.Meta.(*model.BookmarkMeta).Category = "Menu / Go"
	if err := s.Items.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	b.sync(t, s)
	if n := b.nodes[goNode]; n.Title != "Go home" || strings.Join(n.Path, "/") != "menu/Go" {
		t.Errorf("browser after Life change %+v", n)
	}

	// Removed in the browser: archived in Life.
	delete(b.nodes, goNode)
	if rep := b.sync(t, s); rep.Stats.LifeArchived != 1 {
		t.Errorf("archive stats %+v", rep.Stats)
	}
	if it, _ := db.Item(ctx, goItem.ID); !it.Archived {
		t.Error("not archived")
	}
	// The browser's copy of the URL now pairs with it and brings it back.
	b.sync(t, s)
	if it, _ := db.Item(ctx, goItem.ID); it.Archived || it.Meta.(*model.BookmarkMeta).Category != "Other" {
		t.Errorf("not back: %+v", it)
	}

	// Archived in Life: removed from the browser.
	sq := itemByURL(t, db, "https://sqlite.org/")
	sq.Archived = true
	if err := s.Items.Save(ctx, sq, ""); err != nil {
		t.Fatal(err)
	}
	b.sync(t, s)
	for _, n := range b.list() {
		if strings.Contains(n.URL, "sqlite") {
			t.Error("sqlite still in the browser")
		}
	}

	// A change the browser refuses is tried again.
	addItem(t, s.Items, "Bad", "https://bad.example/", "")
	b.fail["https://bad.example/"] = true
	if rep := b.sync(t, s); rep.Stats.Failed != 1 || rep.Error != "refused" {
		t.Errorf("failed sync %+v %q", rep.Stats, rep.Error)
	}
	delete(b.fail, "https://bad.example/")
	if rep := b.sync(t, s); rep.Stats.BrowserCreated != 1 {
		t.Errorf("retry %+v", rep.Stats)
	}

	st, err := s.Handle(ctx, &Request{Type: "status", Target: "ff1"})
	if err != nil || st.Pairs != 3 || st.Last == "" || st.Host != "test" {
		t.Errorf("status %+v, %v", st, err)
	}
}

func itemByURL(t *testing.T, db *store.DB, url string) *model.Item {
	t.Helper()
	its, _ := db.Items(ctx, store.ItemFilter{Type: model.TypeBookmark, Archived: store.ArchivedInclude})
	for _, it := range its {
		if it.Meta.(*model.BookmarkMeta).URL == url {
			return it
		}
	}
	t.Fatalf("no item %s", url)
	return nil
}

func TestSessionHoldsMassRemoval(t *testing.T) {
	s, db := newSession(t)
	b := newBrowser()
	for i := 0; i < 30; i++ {
		b.add(fmt.Sprint(i), fmt.Sprintf("https://example.org/%d", i), "toolbar")
	}
	b.sync(t, s)
	b.nodes = map[string]*Node{} // the browser lost everything
	rep := b.sync(t, s)
	if rep.Held == "" || rep.Stats != nil {
		t.Fatalf("not held: %+v", rep)
	}
	if n := len(lifeState(t, db)); n != 30 {
		t.Fatalf("items %d", n)
	}
	err := db.Update(ctx, func(tx *store.Tx) error {
		bt, err := tx.BrowserTarget("ff1")
		if err != nil {
			return err
		}
		if bt.Held == "" {
			t.Error("target not held")
		}
		bt.AllowOnce = true
		return tx.PutBrowserTarget(bt)
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep := b.sync(t, s); rep.Held != "" || rep.Stats.LifeArchived != 30 {
		t.Errorf("allowed sync %+v", rep)
	}
}

func TestSessionPaused(t *testing.T) {
	s, db := newSession(t)
	addItem(t, s.Items, "Go", "https://go.dev/", "")
	b := newBrowser()
	b.sync(t, s)
	db.Update(ctx, func(tx *store.Tx) error {
		bt, _ := tx.BrowserTarget("ff1")
		bt.Paused = true
		return tx.PutBrowserTarget(bt)
	})
	addItem(t, s.Items, "SQLite", "https://sqlite.org/", "")
	if rep := b.sync(t, s); !rep.Paused || len(b.list()) != 1 {
		t.Errorf("paused sync %+v, %d bookmarks", rep, len(b.list()))
	}
}

func TestSessionPages(t *testing.T) {
	s, _ := newSession(t)
	long := strings.Repeat("x", 5000) // 200 long URLs fill more than a page
	err := s.Items.DB.Update(ctx, func(tx *store.Tx) error {
		nb, err := bookmarks.NotebookTx(tx, "bookmarks", time.Now())
		if err != nil {
			return err
		}
		for i := 0; i < 200; i++ {
			it, err := bookmarks.ToItem(bookmarks.Bookmark{Title: "x", URL: fmt.Sprintf("https://example.org/%d/%s", i, long)}, time.Now())
			if err != nil {
				return err
			}
			it.CollectionID = nb.ID
			if err := s.Items.SaveTx(tx, it, ""); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	b := newBrowser(crRoots...)
	rep, err := s.Handle(ctx, &Request{Type: "sync", Target: "ff1", Roots: b.roots})
	if err != nil {
		t.Fatal(err)
	}
	pages := 0
	for rep.Type == "ops" {
		pages++
		var buf bytes.Buffer
		if err := WriteMessage(&buf, rep); err != nil {
			t.Fatalf("page %d: %v", pages, err)
		}
		rep, _ = s.Handle(ctx, &Request{Type: "applied", Results: b.apply(rep.Ops)})
	}
	if pages < 2 || rep.Stats.BrowserCreated != 200 || len(b.list()) != 200 {
		t.Errorf("%d pages, %+v", pages, rep.Stats)
	}
}

func TestServeFraming(t *testing.T) {
	s, _ := newSession(t)
	var in bytes.Buffer
	WriteMessage(&in, Request{Type: "status", Target: "x"})
	WriteMessage(&in, Request{Type: "bogus"})
	WriteMessage(&in, Request{Type: "applied"})
	var out bytes.Buffer
	if err := s.Serve(ctx, &in, &out); err != nil {
		t.Fatal(err)
	}
	var types []string
	for {
		var r Reply
		if err := ReadMessage(&out, &r); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		types = append(types, r.Type+":"+r.Error)
	}
	same(t, "replies", types, "status:", `error:unknown message "bogus"`, "error:no sync in progress")
	if _, err := s.Handle(ctx, &Request{Type: "sync", Target: "a b", Roots: []string{"toolbar"}}); err == nil {
		t.Error("bad target accepted")
	}
	if _, err := s.Handle(ctx, &Request{Type: "sync", Target: "a", Roots: []string{"trash"}}); err == nil {
		t.Error("no roots accepted")
	}
}
