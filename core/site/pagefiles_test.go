package site

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func pageSite(t *testing.T, layout string) (string, *Config) {
	t.Helper()
	dir := t.TempDir()
	c := &Config{Layout: layout, Sections: []Section{{Name: "about", Title: "About", Kind: KindPage}, {Name: "notes", Types: []string{"note"}}}}
	if err := Init(dir, InitOptions{Layout: layout, Sections: c.Sections}); err != nil {
		t.Fatal(err)
	}
	return dir, c
}

func TestPagePaths(t *testing.T) {
	dir, c := pageSite(t, LayoutDomains)
	os.MkdirAll(filepath.Join(dir, "outside"), 0o755)
	os.MkdirAll(filepath.Join(SectionDir(dir, "about"), "content"), 0o755)
	os.Symlink(filepath.Join(dir, "outside"), filepath.Join(SectionDir(dir, "about"), "content", "link"))
	cases := []struct {
		section, rel string
		want         string // "" = refused
	}{
		{"about", "content/_index.md", "sections/about/content/_index.md"},
		{"about", "content/cv/index.md", "sections/about/content/cv/index.md"},
		{"about", "content/cv/photo.jpg", "sections/about/content/cv/photo.jpg"},
		{"about", "data/movies.json", "sections/about/data/movies.json"},
		{"about", "data/sub/books.yaml", "sections/about/data/sub/books.yaml"},
		{"about", "data/movies.txt", ""},        // data is JSON, YAML or TOML
		{"about", "content", ""},                // a folder, not a file
		{"about", "config.yaml", ""},            // only content/ and data/
		{"about", "layouts/x.html", ""},         // idem
		{"about", "content/../config.yaml", ""}, // not clean
		{"about", "/content/x.md", ""},          // absolute
		{"about", "content/.hidden.md", ""},     // hidden
		{"about", "content/link/escape.md", ""}, // a link out of the folder
		{"about", `content\..\..\x.md`, ""},     // backslashes
		{"notes", "content/_index.md", ""},      // not a page section
		{"nope", "content/_index.md", ""},       // no such section
		{"about", "content/cv/../../x.md", ""},  // not clean
		{"about", "data/../content/x.json", ""}, // not clean
		{"about", "content/a b/index.md", "sections/about/content/a b/index.md"},
	}
	for _, tc := range cases {
		got, err := resolvePage(dir, c, tc.section, tc.rel)
		if tc.want == "" {
			if err == nil {
				t.Errorf("%s %q: resolved to %s", tc.section, tc.rel, got)
			}
			continue
		}
		if want := filepath.Join(dir, filepath.FromSlash(tc.want)); err != nil || got != want {
			t.Errorf("%s %q: %q %v, want %q", tc.section, tc.rel, got, err, want)
		}
	}

	single, sc := pageSite(t, LayoutSingle)
	for rel, want := range map[string]string{
		"content/_index.md":   "content/about/_index.md",
		"content/cv/index.md": "content/about/cv/index.md",
		"data/favorites.yaml": "data/favorites.yaml",
	} {
		if got, err := resolvePage(single, sc, "about", rel); err != nil || got != filepath.Join(single, filepath.FromSlash(want)) {
			t.Errorf("single %q: %q %v", rel, got, err)
		}
	}
}

func TestPageFiles(t *testing.T) {
	dir, c := pageSite(t, LayoutDomains)
	paths := func() []string {
		t.Helper()
		fs, err := ListPageFiles(dir, c, "about")
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, f := range fs {
			out = append(out, f.Path)
		}
		return out
	}
	if got := paths(); !slices.Equal(got, []string{PageIndex}) {
		t.Errorf("new section %v", got)
	}
	if txt, err := ReadPageFile(dir, c, "about", PageIndex); err != nil || txt != "---\ntitle: \"About\"\n---\n" {
		t.Errorf("starter %q %v", txt, err)
	}

	if err := WritePageFile(dir, c, "about", PageIndex, "---\ntitle: About\n---\nHi. See [my CV](cv/).\n"); err != nil {
		t.Fatal(err)
	}
	rel, err := NewSubpage(dir, c, "about", "cv", "Curriculum vitae")
	if err != nil || rel != "content/cv/index.md" {
		t.Fatalf("subpage %q %v", rel, err)
	}
	if txt, _ := ReadPageFile(dir, c, "about", rel); txt != "---\ntitle: \"Curriculum vitae\"\n---\n" {
		t.Errorf("subpage starter %q", txt)
	}
	if _, err := NewSubpage(dir, c, "about", "cv", ""); err == nil {
		t.Error("a second cv page")
	}
	for _, bad := range []string{"CV", "../x", "", "a/b", "-x"} {
		if _, err := NewSubpage(dir, c, "about", bad, ""); err == nil {
			t.Errorf("subpage %q made", bad)
		}
	}

	src := filepath.Join(t.TempDir(), "photo.jpg")
	os.WriteFile(src, []byte("jpg"), 0o600)
	if rel, err := AddPageFile(dir, c, "about", "content/cv", src); err != nil || rel != "content/cv/photo.jpg" {
		t.Errorf("add %q %v", rel, err)
	}
	csv := filepath.Join(t.TempDir(), "jobs.csv")
	os.WriteFile(csv, []byte("Year,Job\n2020,Builder\n"), 0o600)
	if _, err := AddPageFile(dir, c, "about", "content/cv", csv); err != nil {
		t.Error(err)
	}
	if b, err := os.ReadFile(filepath.Join(SectionDir(dir, "about"), "content", "cv", "jobs.csv.json")); err != nil || !strings.Contains(string(b), "Builder") {
		t.Errorf("sheet table %s %v", b, err)
	}
	kinds := map[string]string{}
	fs, _ := ListPageFiles(dir, c, "about")
	for _, f := range fs {
		kinds[f.Path] = f.Kind
	}
	if want := map[string]string{"content/_index.md": "", "content/cv/index.md": "", "content/cv/photo.jpg": "image",
		"content/cv/jobs.csv": "sheet", "content/cv/jobs.csv.json": ""}; !maps.Equal(kinds, want) {
		t.Errorf("kinds %v", kinds)
	}
	if err := RemovePageFile(dir, c, "about", "content/cv/jobs.csv"); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(SectionDir(dir, "about"), "content", "cv", "jobs.csv.json")); err == nil {
		t.Error("the sheet's table stays")
	}
	if _, err := AddPageFile(dir, c, "about", "data", src); err == nil {
		t.Error("a jpg in data/")
	}
	if _, err := AddPageFile(dir, c, "about", "content", filepath.Dir(src)); err == nil {
		t.Error("a folder added")
	}
	if err := WritePageFile(dir, c, "about", "data/movies.json", `[{"title": "Stalker", "director": "Tarkovsky"}]`); err != nil {
		t.Error(err)
	}
	if err := WritePageFile(dir, c, "about", "data/broken.json", `[{"title": `); err == nil {
		t.Error("a broken data file saved")
	}
	if err := WritePageFile(dir, c, "about", "content/cv/photo.jpg", "x"); err == nil {
		t.Error("a jpg written as text")
	}
	os.WriteFile(filepath.Join(SectionDir(dir, "about"), "data", ".hidden.json"), []byte("{}"), 0o644)
	os.WriteFile(filepath.Join(SectionDir(dir, "about"), "data", "notes.txt"), []byte("x"), 0o644)

	want := []string{PageIndex, "content/cv/index.md", "content/cv/photo.jpg", "data/movies.json"}
	if got := paths(); !slices.Equal(got, want) {
		t.Errorf("files\n got %v\nwant %v", got, want)
	}

	// The build keeps every file: they are the user's.
	if err := RemovePageFile(dir, c, "about", "content/cv/photo.jpg"); err != nil {
		t.Fatal(err)
	}
	if err := RemovePageFile(dir, c, "about", "content/cv/index.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(SectionDir(dir, "about"), "content", "cv")); !errors.Is(err, os.ErrNotExist) {
		t.Error("empty cv folder left")
	}
	if _, err := os.Stat(filepath.Join(SectionDir(dir, "about"), "content")); err != nil {
		t.Error("content folder removed")
	}
	if err := RemovePageFile(dir, c, "about", "content/nope.md"); err == nil {
		t.Error("removed a missing file")
	}
}
