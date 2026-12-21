package site

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"life/core/blobs"
	"life/core/collections"
	"life/core/exportfmt"
	"life/core/items"
	"life/core/model"
	"life/core/store"
)

var ctx = context.Background()

func TestConfigValidate(t *testing.T) {
	sec := func(name string, nbs ...string) Section { return Section{Name: name, Notebooks: nbs} }
	cases := []struct {
		name string
		c    Config
		ok   bool
	}{
		{"empty", Config{}, true},
		{"two sections", Config{Sections: []Section{sec("notes", "a"), sec("ideas", "b", "c")}}, true},
		{"bad name", Config{Sections: []Section{sec("My Notes", "a")}}, false},
		{"upper case", Config{Sections: []Section{sec("Notes", "a")}}, false},
		{"slash", Config{Sections: []Section{sec("a/b", "a")}}, false},
		{"duplicate name", Config{Sections: []Section{sec("n", "a"), sec("n", "b")}}, false},
		{"no types, no notebooks", Config{Sections: []Section{sec("n")}}, false},
		{"notebook twice: first match wins", Config{Sections: []Section{sec("n", "a"), sec("m", "a")}}, true},
		{"types", Config{Sections: []Section{{Name: "notes", Types: []string{"note", "idea"}}}}, true},
		{"types and notebooks", Config{Sections: []Section{{Name: "n", Types: []string{"note"}, Notebooks: []string{"a"}}}}, true},
		{"unknown type", Config{Sections: []Section{{Name: "n", Types: []string{"event"}}}}, false},
		{"whiteboards", Config{Sections: []Section{{Name: "boards", Types: []string{"whiteboard"}}}}, true},
		{"bookmarks are not published", Config{Sections: []Section{{Name: "links", Types: []string{"bookmark"}}}}, false},
		{"default", Config{Sections: TypeSections()}, true},
	}
	for _, c := range cases {
		if err := c.c.Validate(); (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok=%v", c.name, err, c.ok)
		}
	}
}

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadConfig(dir); !errors.Is(err, ErrNoConfig) {
		t.Fatalf("missing: %v", err)
	}
	os.WriteFile(filepath.Join(dir, ConfigName), []byte("[[section]]\nname = 'n'\nnotebooks = ['a']\ntypo = 1\n"), 0o644)
	var ve *model.ValidationError
	if _, err := LoadConfig(dir); !errors.As(err, &ve) {
		t.Fatalf("unknown key: %v", err)
	}
	c := &Config{Hugo: "/x/hugo", Sections: []Section{{Name: "n", Title: "N", Notebooks: []string{"a"}, IncludeArchived: true}}}
	if err := SaveConfig(dir, c); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(dir)
	if err != nil || got.Hugo != c.Hugo || len(got.Sections) != 1 || !got.Sections[0].IncludeArchived || got.Sections[0].Title != "N" {
		t.Fatalf("round trip: %+v, %v", got, err)
	}
}

func TestSetPublished(t *testing.T) {
	cases := []struct {
		name    string
		extra   map[string]any
		on      bool
		changed bool
		want    bool
	}{
		{"mark nil extra", nil, true, true, true},
		{"mark again", map[string]any{"publish": true}, true, false, true},
		{"mark over string", map[string]any{"publish": "yes"}, true, true, true},
		{"unmark", map[string]any{"publish": true}, false, true, false},
		{"unmark absent", map[string]any{}, false, false, false},
		{"unmark false value", map[string]any{"publish": false}, false, true, false},
	}
	for _, c := range cases {
		it := &model.Item{Extra: c.extra}
		if got := SetPublished(it, c.on); got != c.changed {
			t.Errorf("%s: changed = %v, want %v", c.name, got, c.changed)
		}
		if IsPublished(it) != c.want {
			t.Errorf("%s: published = %v, want %v", c.name, IsPublished(it), c.want)
		}
		if !c.on {
			if _, has := it.Extra[PublishKey]; has {
				t.Errorf("%s: key kept after unmark", c.name)
			}
		}
	}
}

// fixture is a client database with two notebooks and a blob store.
type fixture struct {
	db  *store.DB
	svc *items.Service
	bs  *blobs.Store
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(ctx, filepath.Join(dir, "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	cs := &collections.Service{DB: db}
	for _, nb := range []string{"garden", "private", "inbox"} {
		if _, err := cs.Create(ctx, collections.New{Kind: model.KindNotebook, Slug: nb}); err != nil {
			t.Fatal(err)
		}
	}
	bs := blobs.New(filepath.Join(dir, "blobs"), 0)
	svc := items.New(db, "")
	svc.Blobs = bs
	return &fixture{db: db, svc: svc, bs: bs}
}

func (f *fixture) item(t *testing.T, nb, title, body string, publish bool, edit ...func(*model.Item)) *model.Item {
	t.Helper()
	it, err := f.svc.NewItem(model.TypeNote)
	if err != nil {
		t.Fatal(err)
	}
	it.Title, it.Body = title, body
	SetPublished(it, publish)
	for _, e := range edit {
		e(it)
	}
	if err := f.svc.Save(ctx, it, nb); err != nil {
		t.Fatal(err)
	}
	return it
}

func (f *fixture) save(t *testing.T, it *model.Item) {
	t.Helper()
	if err := f.svc.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
}

func files(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	slices.Sort(out)
	return out
}

func TestGenerate(t *testing.T) {
	f := newFixture(t)
	site := t.TempDir()
	cfg := &Config{Sections: []Section{{Name: "notes", Title: "Notes", Notebooks: []string{"garden"}}}}

	b := f.item(t, "garden", "Bee", "bee", true)
	a := f.item(t, "garden", "Ant", "", true)
	att, err := f.svc.Attach(ctx, a.ID, "pic.png", strings.NewReader("PNG"), false)
	if err != nil {
		t.Fatal(err)
	}
	a, _ = f.svc.Get(ctx, a.ID)
	a.Body = "Link [[" + b.ID + "]], secret [[" + f.item(t, "garden", "Secret", "", false).ID + "]]\n![p](attachment:" + att.ID + ")"
	f.save(t, a)
	f.item(t, "garden", "Bee", "same title", true)                                           // slug collision
	f.item(t, "garden", "Old", "", true, func(it *model.Item) { it.Archived = true })        // archived: left out
	other := f.item(t, "private", "Elsewhere", "", true)                                     // no section
	f.item(t, "garden", "Custom", "", true, func(it *model.Item) { it.Extra["slug"] = "c" }) // own slug
	f.item(t, "garden", "Bad slug", "", true, func(it *model.Item) { it.Extra["slug"] = "../x" })
	fs := exportfmt.Files{Blobs: f.bs}

	// Dry run: nothing written.
	res, err := Generate(ctx, f.db, site, cfg, fs, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := files(t, site); len(got) != 0 {
		t.Fatalf("dry run wrote %v", got)
	}
	var urls []string
	for _, p := range res.Pages {
		urls = append(urls, p.URL())
	}
	wantURLs := []string{"/notes/bee/", "/notes/ant/", "/notes/bee-" + strings.ToLower(res.Pages[2].Item.ID[20:]) + "/", "/notes/c/", "/notes/bad-slug/"}
	if !slices.Equal(urls, wantURLs) {
		t.Fatalf("pages %v, want %v", urls, wantURLs)
	}
	if len(res.Elsewhere) != 1 || res.Elsewhere[0].ID != other.ID {
		t.Fatalf("elsewhere %v", res.Elsewhere)
	}

	// Build.
	if _, err := Generate(ctx, f.db, site, cfg, fs, false); err != nil {
		t.Fatal(err)
	}
	want := []string{".life-site/generated.json", "content/notes/_index.md", "content/notes/ant/index.md", "content/notes/ant/pic.png",
		"content/notes/bad-slug/index.md", "content/notes/bee/index.md", "content" + urls[2] + "index.md", "content/notes/c/index.md"}
	for rel := range layoutFiles() {
		want = append(want, rel)
	}
	// Alerts render as in the app (decision 0055).
	if !slices.Contains(want, "layouts/_default/_markup/render-blockquote-alert.html") {
		t.Errorf("no alert render hook in %v", want)
	}
	slices.Sort(want)
	if got := files(t, site); !slices.Equal(got, want) {
		t.Fatalf("files\n got %v\nwant %v", got, want)
	}
	ant, _ := os.ReadFile(filepath.Join(site, "content/notes/ant/index.md"))
	if !strings.Contains(string(ant), "Link [Bee](../bee/), secret \n![p](pic.png)") {
		t.Errorf("ant page:\n%s", ant)
	}
	if b, _ := os.ReadFile(filepath.Join(site, "content/notes/ant/pic.png")); string(b) != "PNG" {
		t.Errorf("attachment = %q", b)
	}

	// A file of yours in the site is kept; your _index.md wins over ours.
	os.WriteFile(filepath.Join(site, "content/notes/_index.md"), []byte("mine"), 0o644)
	removeManifestEntry(t, site, "content/notes/_index.md")
	os.MkdirAll(filepath.Join(site, "content/notes/about"), 0o755)
	os.WriteFile(filepath.Join(site, "content/notes/about/index.md"), []byte("about"), 0o644)

	// Unpublish Ant: its bundle goes, folder included.
	a, _ = f.svc.Get(ctx, a.ID)
	SetPublished(a, false)
	f.save(t, a)
	res, err = Generate(ctx, f.db, site, cfg, fs, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 2 {
		t.Errorf("removed %d, want 2", res.Removed)
	}
	if _, err := os.Stat(filepath.Join(site, "content/notes/ant")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ant folder still there: %v", err)
	}
	for p, w := range map[string]string{"content/notes/_index.md": "mine", "content/notes/about/index.md": "about"} {
		if b, _ := os.ReadFile(filepath.Join(site, p)); string(b) != w {
			t.Errorf("%s = %q, want %q", p, b, w)
		}
	}

	// A new page on your file: refused, nothing changed.
	before := files(t, site)
	f.item(t, "garden", "About", "", true)
	_, err = Generate(ctx, f.db, site, cfg, fs, false)
	if !errors.Is(err, ErrNotOwned) {
		t.Fatalf("err = %v, want ErrNotOwned", err)
	}
	if got := files(t, site); !slices.Equal(got, before) {
		t.Errorf("files changed on refusal:\n%v\n%v", before, got)
	}
	if b, _ := os.ReadFile(filepath.Join(site, "content/notes/about/index.md")); string(b) != "about" {
		t.Errorf("your file overwritten: %q", b)
	}
}

func TestGenerateUnknownNotebook(t *testing.T) {
	f := newFixture(t)
	cfg := &Config{Sections: []Section{{Name: "n", Notebooks: []string{"nope"}}}}
	var ve *model.ValidationError
	if _, err := Generate(ctx, f.db, t.TempDir(), cfg, exportfmt.Files{}, false); !errors.As(err, &ve) {
		t.Fatalf("err = %v", err)
	}
}

func TestGenerateMissingFile(t *testing.T) {
	f := newFixture(t)
	site := t.TempDir()
	a := f.item(t, "garden", "A", "", true)
	att, err := f.svc.Attach(ctx, a.ID, "x.pdf", strings.NewReader("%PDF"), false)
	if err != nil {
		t.Fatal(err)
	}
	a, _ = f.svc.Get(ctx, a.ID)
	a.Body = "{{< pdf " + att.ID + " >}}"
	f.save(t, a)
	f.bs.Remove(att.SHA256)
	cfg := &Config{Sections: []Section{{Name: "n", Notebooks: []string{"garden"}}}}
	res, err := Generate(ctx, f.db, site, cfg, exportfmt.Files{Blobs: f.bs}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.MissingFiles) != 1 || res.MissingFiles[0] != att.SHA256 {
		t.Fatalf("missing %v", res.MissingFiles)
	}
	m, _ := readManifest(site)
	if _, ok := m.Files["content/n/a/x.pdf"]; ok {
		t.Error("a file not written is in the manifest")
	}
}

func removeManifestEntry(t *testing.T, dir, p string) {
	t.Helper()
	m, err := readManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	delete(m.Files, p)
	if err := writeManifest(dir, m); err != nil {
		t.Fatal(err)
	}
}

func TestSectionMatches(t *testing.T) {
	cases := []struct {
		name string
		s    Section
		typ  model.ItemType
		nb   string
		want bool
	}{
		{"type", Section{Types: []string{"note"}}, model.TypeNote, "any", true},
		{"other type", Section{Types: []string{"note"}}, model.TypeIdea, "any", false},
		{"notebook", Section{Notebooks: []string{"garden"}}, model.TypeIdea, "garden", true},
		{"other notebook", Section{Notebooks: []string{"garden"}}, model.TypeIdea, "inbox", false},
		{"both match", Section{Types: []string{"note"}, Notebooks: []string{"garden"}}, model.TypeNote, "garden", true},
		{"type only matches", Section{Types: []string{"note"}, Notebooks: []string{"garden"}}, model.TypeNote, "inbox", false},
	}
	for _, c := range cases {
		if got := c.s.Matches(c.typ, false, c.nb); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// A whiteboard is a note: it matches whiteboard and note sections, a
	// plain note only note sections (decision 0132).
	boards := Section{Types: []string{SectionWhiteboard}}
	if !boards.Matches(model.TypeNote, true, "x") || boards.Matches(model.TypeNote, false, "x") {
		t.Error("whiteboard section")
	}
	if notes := (Section{Types: []string{"note"}}); !notes.Matches(model.TypeNote, true, "x") {
		t.Error("a note section takes whiteboards, as before")
	}
	var names []string
	for _, s := range TypeSections() {
		names = append(names, s.Name+"="+s.Title)
	}
	if want := "memos=Memos whiteboards=Whiteboards notes=Notes projects=Projects ideas=Ideas articles=Articles news=News work=Work galleries=Galleries"; strings.Join(names, " ") != want {
		t.Errorf("TypeSections = %v", names)
	}
}

func TestOnSite(t *testing.T) {
	const today = model.Date("2026-12-21")
	web := func(st model.WebStatus, day model.Date, globe bool) *model.Item {
		it := &model.Item{Type: model.TypeArticle, Meta: &model.ArticleMeta{WebFields: model.WebFields{Status: st, Published: day}}, Extra: map[string]any{}}
		SetPublished(it, globe)
		return it
	}
	own := func(ty model.ItemType, m model.Meta, globe bool) *model.Item {
		it := &model.Item{Type: ty, Meta: m, Extra: map[string]any{}}
		SetPublished(it, globe)
		return it
	}
	cases := []struct {
		name string
		it   *model.Item
		want bool
	}{
		{"published article", web(model.WebPublished, "2026-12-01", false), true},
		{"published today", web(model.WebPublished, today, false), true},
		{"published, no date", web(model.WebPublished, "", false), true},
		{"scheduled", web(model.WebPublished, "2026-12-22", false), false},
		{"draft", web(model.WebDraft, "", false), false},
		{"draft with the old globe: the globe means nothing", web(model.WebDraft, "", true), false},
		{"note with the globe", own(model.TypeNote, &model.NoteMeta{}, true), true},
		{"note without", own(model.TypeNote, &model.NoteMeta{}, false), false},
		{"bookmark with a stray globe", own(model.TypeBookmark, &model.BookmarkMeta{}, true), false},
	}
	for _, c := range cases {
		if got := OnSite(c.it, today); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// TestGenerateByType: sections by type take items from every notebook; a
// section with nothing published gets no page; the first match wins.
func TestGenerateByType(t *testing.T) {
	f := newFixture(t)
	site := t.TempDir()
	typed := func(tp model.ItemType) func(*model.Item) {
		return func(it *model.Item) {
			if err := items.Convert(it, tp); err != nil {
				t.Fatal(err)
			}
		}
	}
	f.item(t, "garden", "Note in garden", "", true)
	f.item(t, "private", "Note in private", "", true)
	f.item(t, "inbox", "Note in inbox", "", true)
	f.item(t, "private", "A project", "", true, typed(model.TypeProject))
	status := func(st model.WebStatus, day model.Date) func(*model.Item) {
		return func(it *model.Item) {
			w := it.Meta.(model.WebMeta).Web()
			w.Status, w.Published = st, day
		}
	}
	// Articles go on the site by their status, not the globe (decision 0127).
	f.item(t, "garden", "An article", "", false, typed(model.TypeArticle), status(model.WebPublished, "2026-12-01"))
	f.item(t, "garden", "Featured article", "", false, typed(model.TypeArticle), status(model.WebPublished, ""))
	f.item(t, "garden", "Draft with a globe", "", true, typed(model.TypeArticle))
	soon := f.item(t, "inbox", "Soon", "", false, typed(model.TypeArticle), status(model.WebPublished, "2027-01-05"))
	f.item(t, "garden", "Unpublished idea", "", false, typed(model.TypeIdea))
	f.item(t, "garden", "Memo", "", true, typed(model.TypeMemo))
	board := f.item(t, "inbox", "Board", "", true, func(it *model.Item) { it.Extra[items.BoardKey] = true })

	cfg := &Config{Today: "2026-12-21", Sections: append([]Section{{Name: "featured", Types: []string{"article"}, Notebooks: []string{"garden"}}},
		TypeSections()...)}
	cfg.Sections = slices.DeleteFunc(cfg.Sections, func(s Section) bool { return s.Name == "memos" })
	res, err := Generate(ctx, f.db, site, cfg, exportfmt.Files{}, false)
	if err != nil {
		t.Fatal(err)
	}
	var urls []string
	for _, p := range res.Pages {
		urls = append(urls, p.URL())
	}
	want := []string{"/featured/an-article/", "/featured/featured-article/", "/whiteboards/board/",
		"/notes/note-in-garden/", "/notes/note-in-private/", "/notes/note-in-inbox/", "/projects/a-project/"}
	if !slices.Equal(urls, want) {
		t.Errorf("pages\n got %v\nwant %v", urls, want)
	}
	if len(res.Scheduled) != 1 || res.Scheduled[0].ID != soon.ID {
		t.Errorf("scheduled %v", res.Scheduled)
	}
	_ = board
	// On its day, the scheduled article is on the site.
	cfg.Today = "2027-01-05"
	res, err = Generate(ctx, f.db, site, cfg, exportfmt.Files{}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Scheduled) != 0 || !slices.ContainsFunc(res.Pages, func(p Page) bool { return p.URL() == "/articles/soon/" }) {
		t.Errorf("on its day: scheduled %v, pages %v", res.Scheduled, res.Pages)
	}
	cfg.Today = "2026-12-21"
	res, err = Generate(ctx, f.db, site, cfg, exportfmt.Files{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Elsewhere) != 1 || res.Elsewhere[0].DisplayTitle() != "Memo" {
		t.Errorf("elsewhere %v", res.Elsewhere)
	}
	got := files(t, filepath.Join(site, "content"))
	for _, idx := range []string{"featured/_index.md", "notes/_index.md", "projects/_index.md"} {
		if !slices.Contains(got, idx) {
			t.Errorf("missing %s in %v", idx, got)
		}
	}
	for _, empty := range []string{"ideas", "articles"} {
		if _, err := os.Stat(filepath.Join(site, "content", empty)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("empty section %s written: %v", empty, err)
		}
	}
}

// A section with a diagram gets the script that draws it and the libraries
// (decision 0056), uncompressed; they go when the last diagram does.
func TestGenerateDiagrams(t *testing.T) {
	f := newFixture(t)
	site := t.TempDir()
	cfg := &Config{Sections: []Section{{Name: "notes", Title: "Notes", Notebooks: []string{"garden"}}}}
	a := f.item(t, "garden", "Plan", "", true)
	fs := exportfmt.Files{Blobs: f.bs}

	if _, err := Generate(ctx, f.db, site, cfg, fs, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(site, "static/life/diagrams.js")); !os.IsNotExist(err) {
		t.Fatalf("diagram files without a diagram: %v", err)
	}

	a.Body = "```mermaid\ngraph TD; A-->B\n```\n"
	f.save(t, a)
	if _, err := Generate(ctx, f.db, site, cfg, fs, false); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"diagrams.js", "mermaid.min.js", "viz-global.js"} {
		b, err := os.ReadFile(filepath.Join(site, "static/life", name))
		if err != nil || len(b) < 1000 || b[0] == 0x1f { // 0x1f: still gzipped
			t.Errorf("%s: %d bytes, %v", name, len(b), err)
		}
	}
	if _, err := os.Stat(filepath.Join(site, "static/life/VERSIONS")); !os.IsNotExist(err) {
		t.Errorf("VERSIONS written: %v", err)
	}

	a, _ = f.svc.Get(ctx, a.ID)
	a.Body = "No diagram now."
	f.save(t, a)
	if _, err := Generate(ctx, f.db, site, cfg, fs, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(site, "static/life/mermaid.min.js")); !os.IsNotExist(err) {
		t.Errorf("diagram files left after the last diagram: %v", err)
	}
}

// A DOCX attachment's shortcode gets the document's sanitised HTML, and an
// ODS one its table (decision 0057).
func TestGenerateOffice(t *testing.T) {
	f := newFixture(t)
	site := t.TempDir()
	cfg := &Config{Sections: []Section{{Name: "notes", Title: "Notes", Notebooks: []string{"garden"}}}}
	a := f.item(t, "garden", "Report", "", true)
	zipOf := func(parts map[string]string) *bytes.Reader {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		for n, b := range parts {
			w, _ := z.Create(n)
			w.Write([]byte(b))
		}
		z.Close()
		return bytes.NewReader(buf.Bytes())
	}
	docx, err := f.svc.Attach(ctx, a.ID, "report.docx", zipOf(map[string]string{"word/document.xml": `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		`<w:p><w:r><w:t>Hello &lt;img src=x onerror=alert(1)&gt;</w:t></w:r></w:p></w:body></w:document>`}), false)
	if err != nil {
		t.Fatal(err)
	}
	ods, err := f.svc.Attach(ctx, a.ID, "budget.ods", zipOf(map[string]string{"content.xml": `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"><office:body><office:spreadsheet>` +
		`<table:table table:name="S"><table:table-row><table:table-cell><text:p>rent</text:p></table:table-cell></table:table-row></table:table></office:spreadsheet></office:body></office:document-content>`}), false)
	if err != nil {
		t.Fatal(err)
	}
	a, _ = f.svc.Get(ctx, a.ID)
	a.Body = "{{< attachment " + docx.ID + " >}}\n\n{{< attachment " + ods.ID + " >}}\n"
	f.save(t, a)
	if _, err := Generate(ctx, f.db, site, cfg, exportfmt.Files{Blobs: f.bs}, false); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(site, "content/notes/report")
	page, _ := os.ReadFile(filepath.Join(dir, "index.md"))
	if !strings.Contains(string(page), "{{< doc data=`report.docx.json`") || !strings.Contains(string(page), "{{< sheet data=`budget.ods.json`") {
		t.Errorf("page:\n%s", page)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "report.docx.json"))
	var d struct {
		HTML  string `json:"html"`
		Words int    `json:"words"`
	}
	if err := json.Unmarshal(b, &d); err != nil || d.HTML != "<p>Hello &lt;img src=x onerror=alert(1)&gt;</p>\n" || d.Words != 4 {
		t.Errorf("doc JSON %s (%v)", b, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "budget.ods.json")); !strings.Contains(string(b), `"rows":[["rent"]]`) {
		t.Errorf("sheet JSON %s", b)
	}
}
