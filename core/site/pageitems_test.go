package site

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"life/core/exportfmt"
	"life/core/items"
	"life/core/model"
)

// page makes an item a published page at section and path (decision 0129).
func page(t *testing.T, section, path string, edit ...func(*model.PageMeta)) func(*model.Item) {
	return func(it *model.Item) {
		if err := items.Convert(it, model.TypePage); err != nil {
			t.Fatal(err)
		}
		m := it.Meta.(*model.PageMeta)
		m.Status, m.Section, m.Path = model.WebPublished, section, path
		for _, e := range edit {
			e(m)
		}
	}
}

func TestGeneratePages(t *testing.T) {
	f := newFixture(t)
	home := f.item(t, "garden", "Home", "", false, page(t, "", ""))
	about := f.item(t, "garden", "About", "", false, page(t, "", "about", func(m *model.PageMeta) { m.Menu, m.Weight = "true", 5 }))
	cv := f.item(t, "garden", "CV", "", false, page(t, "notes", "cv"))
	f.item(t, "garden", "Notes intro", "", false, page(t, "notes", ""))
	f.item(t, "garden", "Lost", "", false, page(t, "nowhere", ""))
	f.item(t, "garden", "Second home", "", false, page(t, "", ""))
	f.item(t, "garden", "Draft page", "", false, page(t, "", "draft", func(m *model.PageMeta) { m.Status = model.WebDraft }))
	f.item(t, "garden", "Archived page", "", false, page(t, "", "old"), func(it *model.Item) { it.Archived = true })
	f.item(t, "garden", "CV", "an item with the slug a page has", true)
	one := f.item(t, "garden", "Note one", "", true)
	link := func(it *model.Item, body string) { it.Body = body; f.save(t, it) }
	link(home, "Hello, see [["+about.ID+"]].")
	link(about, "Me. Back [["+home.ID+"]], my [["+cv.ID+"]].")
	link(cv, "[["+one.ID+"]]")

	cfg := &Config{Today: "2026-12-21", Sections: []Section{{Name: "notes", Types: []string{"note"}}}}
	site := t.TempDir()
	res, err := Generate(ctx, f.db, site, cfg, exportfmt.Files{}, false)
	if err != nil {
		t.Fatal(err)
	}
	var urls, lost []string
	for _, p := range res.Pages {
		urls = append(urls, p.Item.DisplayTitle()+" "+p.URL())
	}
	for _, it := range res.Elsewhere {
		lost = append(lost, it.DisplayTitle())
	}
	want := []string{"Home /", "About /about/", "CV /notes/cv/", "Notes intro /notes/"}
	if len(urls) != 6 || !slices.Equal(urls[:4], want) || !strings.HasPrefix(urls[4], "CV /notes/cv-") || urls[5] != "Note one /notes/note-one/" {
		t.Errorf("pages %v", urls)
	}
	if !slices.Equal(lost, []string{"Lost", "Second home"}) {
		t.Errorf("elsewhere %v", lost)
	}
	got := files(t, filepath.Join(site, "content"))
	for _, p := range []string{"_index.md", "about/index.md", "notes/_index.md", "notes/cv/index.md", "notes/note-one/index.md"} {
		if !slices.Contains(got, p) {
			t.Errorf("missing %s in %v", p, got)
		}
	}
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join(site, "content", p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for p, want := range map[string]string{
		"_index.md":         "[About](about/)",
		"about/index.md":    "Back [Home](../), my [CV](../notes/cv/)",
		"notes/cv/index.md": "[Note one](../note-one/)",
	} {
		if !strings.Contains(read(p), want) {
			t.Errorf("%s: want %q in\n%s", p, want, read(p))
		}
	}
	aboutMD := read("about/index.md")
	for _, want := range []string{"weight: 5", "menu:\n    main:\n        name: About\n        weight: 5"} {
		if !strings.Contains(aboutMD, want) {
			t.Errorf("about: want %q in\n%s", want, aboutMD)
		}
	}
	for _, no := range []string{"section:", "path:", "status:"} {
		if strings.Contains(aboutMD, no) {
			t.Errorf("about: %q is not a param\n%s", no, aboutMD)
		}
	}

	// A section page you changed stays yours: the build stops.
	if err := os.WriteFile(filepath.Join(site, "content", "notes", "_index.md"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(ctx, f.db, site, cfg, exportfmt.Files{}, false); !errors.Is(err, ErrPageFile) {
		t.Errorf("edited section page: %v, want ErrPageFile", err)
	}
}

func TestGeneratePagesDomains(t *testing.T) {
	f := newFixture(t)
	home := f.item(t, "garden", "Home", "", false, page(t, "", ""))
	cv := f.item(t, "garden", "CV", "", false, page(t, "home", "cv"))
	cv.Body = "[[" + home.ID + "]]"
	f.save(t, cv)
	f.item(t, "garden", "Notes intro", "", false, page(t, "notes", ""))
	cfg := &Config{Today: "2026-12-21", Layout: LayoutDomains, Sections: []Section{
		{Name: HomeSection, Kind: KindPage}, {Name: "notes", Types: []string{"note"}}}}
	site := t.TempDir()
	res, err := Generate(ctx, f.db, site, cfg, exportfmt.Files{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Pages) != 3 {
		t.Fatalf("pages %v", res.Pages)
	}
	got := files(t, filepath.Join(site, "sections"))
	for _, p := range []string{"home/content/_index.md", "home/content/cv/index.md", "notes/content/notes/_index.md"} {
		if !slices.Contains(got, p) {
			t.Errorf("missing %s in %v", p, got)
		}
	}
	b, _ := os.ReadFile(filepath.Join(site, "sections", "home", "content", "cv", "index.md"))
	if !strings.Contains(string(b), "[Home](../)") {
		t.Errorf("cv:\n%s", b)
	}
}

func TestRelURL(t *testing.T) {
	for _, c := range []struct{ from, to, want string }{
		{"notes/a", "notes/b", "../b/"},
		{"notes/a", "ideas/b", "../../ideas/b/"},
		{"notes/a", "notes", "../../notes/"},
		{"notes/a", "", "../../"},
		{"", "about", "about/"},
		{"", "", "./"},
		{"about", "notes/cv", "../notes/cv/"},
		{"notes", "notes/cv", "cv/"},
	} {
		if got := relURL(Page{Dir: c.from}, Page{Dir: c.to, Index: c.to == ""}, nil); got != c.want {
			t.Errorf("%q → %q: %q, want %q", c.from, c.to, got, c.want)
		}
	}
}
