package site

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"life/core/exportfmt"
	"life/core/model"
	"life/core/store"
)

func writeRel(t *testing.T, dir, rel, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestImportPages(t *testing.T) {
	f := newFixture(t)
	site := t.TempDir()
	cfg := &Config{Today: "2026-12-21", Sections: []Section{
		{Name: "about", Kind: KindPage}, {Name: "talks", Kind: KindPage}, {Name: "notes", Types: []string{"note"}}}}
	f.item(t, "garden", "A note", "", true)
	// A first build writes the section pages' starters.
	if _, err := Generate(ctx, f.db, site, cfg, exportfmt.Files{}, false); err != nil {
		t.Fatal(err)
	}
	writeRel(t, site, "content/_index.md", "+++\ntitle = \"Welcome\"\ndescription = \"My site\"\n+++\nHello.\n")
	writeRel(t, site, "content/contact.md", "---\ntitle: Contact\nmenu: main\nweight: 3\nlayout: plain\n---\nWrite me.\n")
	writeRel(t, site, "content/about/_index.md", "---\ntitle: About me\ndate: 2025-04-01\ntags: [Me]\n---\nI garden.\n")
	writeRel(t, site, "content/about/cv/index.md", "---\ntitle: CV\ndraft: true\n---\n![me](photo.png)\n{{< image src=\"photo.png\" >}}\n[old](other.md)\n")
	writeRel(t, site, "content/about/cv/photo.png", "\x89PNG\r\n\x1a\n")
	writeRel(t, site, "content/about/cv/notes.md", "a resource of the bundle\n")
	writeRel(t, site, "content/notes/_index.md", "---\ntitle: Notes\n---\nWhat I learn.\n")
	writeRel(t, site, "content/Bad Name.md", "x\n")

	dry, err := ImportPages(ctx, f.svc, site, cfg, "", true)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range dry.Pages {
		got = append(got, p.File+" → "+p.Section+"/"+p.Path)
	}
	want := []string{
		"content/_index.md → /",
		"content/about/_index.md → about/",
		"content/about/cv/index.md → about/cv",
		"content/contact.md → /contact",
		"content/notes/_index.md → notes/",
	}
	if !slices.Equal(got, want) {
		t.Errorf("dry run\n got %v\nwant %v", got, want)
	}
	if len(dry.Skipped) != 1 || dry.Skipped[0].File != "content/Bad Name.md" {
		t.Errorf("skipped %v", dry.Skipped)
	}
	if _, err := os.Stat(filepath.Join(site, "content", "contact.md")); err != nil {
		t.Error("a dry run removed a file")
	}

	res, err := ImportPages(ctx, f.svc, site, cfg, "garden", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Pages) != 5 {
		t.Fatalf("pages %v", res.Pages)
	}
	pages, err := f.db.Items(ctx, store.ItemFilter{Type: model.TypePage})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]*model.Item{}
	for _, it := range pages {
		by[it.Title] = it
	}
	welcome := by["Welcome"].Meta.(*model.PageMeta)
	if welcome.Summary != "My site" || welcome.Status != model.WebPublished || by["Welcome"].Body != "Hello.\n" {
		t.Errorf("welcome %+v %q", welcome, by["Welcome"].Body)
	}
	contact := by["Contact"]
	if m := contact.Meta.(*model.PageMeta); !m.InMenu() || m.Weight != 3 || m.Path != "contact" || contact.Extra["layout"] != "plain" {
		t.Errorf("contact %+v %v", m, contact.Extra)
	}
	if m := by["About me"].Meta.(*model.PageMeta); m.Published != "2025-04-01" || !slices.Equal(by["About me"].Tags, []string{"me"}) {
		t.Errorf("about %+v %v", m, by["About me"].Tags)
	}
	cv := by["CV"]
	if m := cv.Meta.(*model.PageMeta); m.Status != model.WebDraft {
		t.Errorf("cv %+v", m)
	}
	atts, err := f.db.AttachmentsOf(ctx, cv.ID)
	if err != nil || len(atts) != 1 {
		t.Fatalf("cv attachments %v %v", atts, err)
	}
	ref := "attachment:" + atts[0].ID
	if want := "![me](" + ref + ")\n{{< image " + ref + " >}}\n[old](other.md)\n"; cv.Body != want {
		t.Errorf("cv body\n got %q\nwant %q", cv.Body, want)
	}
	for _, gone := range []string{"content/_index.md", "content/contact.md", "content/about/cv/index.md", "content/about/cv/photo.png", "content/notes/_index.md"} {
		if _, err := os.Stat(filepath.Join(site, filepath.FromSlash(gone))); err == nil {
			t.Errorf("%s still there", gone)
		}
	}
	for _, kept := range []string{"content/about/cv/notes.md", "content/talks/_index.md", "content/Bad Name.md"} { // a resource, an untouched starter, a bad name
		if _, err := os.Stat(filepath.Join(site, filepath.FromSlash(kept))); err != nil {
			t.Errorf("%s removed", kept)
		}
	}
	// Again: what was a resource of the CV's bundle is a page of its own
	// now, as Hugo sees it too.
	again, err := ImportPages(ctx, f.svc, site, cfg, "garden", false)
	if err != nil || len(again.Pages) != 1 || again.Pages[0].Path != "cv/notes" {
		t.Errorf("again: %+v %v", again, err)
	}
	// The build writes the places from the items now.
	gen, err := Generate(ctx, f.db, site, cfg, exportfmt.Files{}, false)
	if err != nil {
		t.Fatal(err)
	}
	var urls []string
	for _, p := range gen.Pages {
		urls = append(urls, p.URL())
	}
	if !slices.Contains(urls, "/") || !slices.Contains(urls, "/contact/") || !slices.Contains(urls, "/about/") || slices.Contains(urls, "/about/cv/") {
		t.Errorf("urls %v", urls)
	}
	b, _ := os.ReadFile(filepath.Join(site, "content", "notes", "_index.md"))
	if !strings.Contains(string(b), "What I learn.") {
		t.Errorf("notes intro:\n%s", b)
	}
}

func TestLinkBundleFiles(t *testing.T) {
	names := map[string]string{"a.png": "01A", "img/b.jpg": "01B"}
	for in, want := range map[string]string{
		"![x](a.png)":                 "![x](attachment:01A)",
		"![x](./a.png \"t\")":         "![x](attachment:01A \"t\")",
		"[y](img/b.jpg)":              "[y](attachment:01B)",
		"{{< image src=\"a.png\" >}}": "{{< image attachment:01A >}}",
		"{{< video src=img/b.jpg >}}": "{{< video attachment:01B >}}",
		"[z](c.png) src=\"c.png\"":    "[z](c.png) src=\"c.png\"",
	} {
		if got := linkBundleFiles(in, names); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
