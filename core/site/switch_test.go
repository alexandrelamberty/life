package site

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// tree maps every regular file under dir/sub to its text.
func tree(t *testing.T, dir, sub string) map[string]string {
	t.Helper()
	out := map[string]string{}
	if err := walkFiles(dir, sub, func(rel string) {
		b, _ := os.ReadFile(filepath.Join(dir, rel))
		out[rel] = string(b)
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// singleSite is a one-site layout with a page section, an items section
// with a generated page, the site's own pages and folders.
func singleSite(t *testing.T) (string, *Config) {
	t.Helper()
	dir := t.TempDir()
	secs := []Section{{Name: "notes", Types: []string{"note"}}, {Name: "about", Kind: KindPage}}
	if err := Init(dir, InitOptions{Title: "Me", Sections: secs}); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(filepath.Join(dir, HugoConfigName))
	os.WriteFile(filepath.Join(dir, HugoConfigName), []byte(strings.Replace(string(cfg), "http://localhost:1313/", "https://example.org/", 1)), 0o644)
	write(t, dir, map[string]string{
		"content/_index.md":             "home page",
		"content/cv/index.md":           "cv",
		"content/about/_index.md":       "about",
		"content/about/team/index.md":   "team",
		"content/notes/_index.md":       "notes intro",
		"content/notes/bonsai/index.md": "generated page",
		"layouts/shortcodes/image.html": "generated shortcode",
		"layouts/partials/mine.html":    "my partial",
		"static/favicon.png":            "icon",
	})
	writeManifest(dir, manifest{Files: map[string]string{
		"content/notes/bonsai/index.md": "sum1", "layouts/shortcodes/image.html": "sum2"}})
	c, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, c
}

func TestSwitchLayoutRoundTrip(t *testing.T) {
	dir, c := singleSite(t)
	before := tree(t, dir, "content")

	// The plan changes nothing.
	p, err := PlanLayout(dir, c, LayoutDomains)
	if err != nil || len(p.Conflicts) != 0 {
		t.Fatalf("plan %+v %v", p, err)
	}
	if got := tree(t, dir, "content"); len(got) != len(before) || exists(filepath.Join(dir, sectionsDir)) {
		t.Fatal("the plan changed files")
	}

	if _, err := SwitchLayout(dir, c, LayoutDomains); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"sections/home/content/_index.md":              "home page",
		"sections/home/content/cv/index.md":            "cv",
		"sections/about/content/_index.md":             "about",
		"sections/about/content/team/index.md":         "team",
		"sections/notes/content/notes/_index.md":       "notes intro",
		"sections/notes/content/notes/bonsai/index.md": "generated page",
	}
	for rel, text := range want {
		if b, err := os.ReadFile(filepath.Join(dir, rel)); err != nil || string(b) != text {
			t.Errorf("%s: %q %v", rel, b, err)
		}
	}
	if got := tree(t, dir, "content"); len(got) != 0 {
		t.Errorf("left in content/: %v", got)
	}
	for _, s := range []string{"home", "notes", "about"} {
		for _, f := range []string{"static/favicon.png", "layouts/partials/mine.html"} {
			if !exists(filepath.Join(SectionDir(dir, s), f)) {
				t.Errorf("%s has no copy of %s", s, f)
			}
		}
		if exists(filepath.Join(SectionDir(dir, s), "layouts/shortcodes/image.html")) {
			t.Errorf("%s got a copy of a generated shortcode", s)
		}
	}
	if !exists(filepath.Join(dir, "static/favicon.png")) {
		t.Error("static/ of the site was moved, not copied")
	}
	m, _ := readManifest(dir)
	if _, ok := m.Files["sections/notes/content/notes/bonsai/index.md"]; !ok || len(m.Files) != 2 {
		t.Errorf("manifest %v", m.Files)
	}
	c2, err := LoadConfig(dir)
	if err != nil || !c2.Domains() || c2.homeAdded || names(c2) != "home,notes,about" {
		t.Fatalf("site.toml %+v %v", c2, err)
	}
	if got := SectionBaseURL(dir, HomeSection); got != "https://example.org/" {
		t.Errorf("home's baseURL %q", got)
	}
	if got := SectionBaseURL(dir, "notes"); got != "http://localhost:1314/" {
		t.Errorf("notes' baseURL %q", got)
	}
	if HugoConfigPath(dir, c2) != filepath.Join(dir, HugoConfigName) {
		t.Errorf("shared config %s", HugoConfigPath(dir, c2))
	}

	// And back: the same content as before.
	if _, err := SwitchLayout(dir, c2, LayoutSingle); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, dir, "content"); !mapsEqual(got, before) {
		t.Errorf("content after the round trip\n got %v\nwant %v", got, before)
	}
	if got := tree(t, dir, "sections"); len(got) != 3 {
		t.Errorf("sections/ should keep only the config.yaml files: %v", keys(got))
	}
	c3, err := LoadConfig(dir)
	if err != nil || c3.Domains() || names(c3) != "notes,about" {
		t.Fatalf("site.toml %+v %v", c3, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, HugoConfigName)); strings.Count(string(b), "baseURL") != 1 {
		t.Errorf("hugo.toml:\n%s", b)
	}
}

func TestSwitchLayoutRefuses(t *testing.T) {
	dir, c := singleSite(t)
	write(t, dir, map[string]string{"sections/about/content/_index.md": "another about"})
	p, err := SwitchLayout(dir, c, LayoutDomains)
	if !errors.Is(err, ErrLayoutConflict) || len(p.Conflicts) != 1 || !strings.Contains(p.Conflicts[0], "sections/about/content/_index.md") {
		t.Fatalf("conflict: %+v %v", p, err)
	}
	if !exists(filepath.Join(dir, "content/cv/index.md")) || c.Domains() {
		t.Error("a refused switch moved files or changed the config")
	}
	if _, err := PlanLayout(dir, c, LayoutSingle); err == nil {
		t.Error("switching to the layout it has")
	}
	// The same bytes in the way are fine.
	write(t, dir, map[string]string{"sections/about/content/_index.md": "about"})
	if _, err := SwitchLayout(dir, c, LayoutDomains); err != nil {
		t.Fatal(err)
	}

	items := t.TempDir()
	if err := Init(items, InitOptions{Sections: []Section{{Name: "home", Types: []string{"memo"}}}}); err != nil {
		t.Fatal(err)
	}
	ci, _ := LoadConfig(items)
	if _, err := PlanLayout(items, ci, LayoutDomains); err == nil || !strings.Contains(err.Error(), "rename it") {
		t.Errorf("home of items: %v", err)
	}
}

func TestSwitchToSingleTakesHomeBaseURL(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir, InitOptions{Layout: LayoutDomains, Sections: []Section{{Name: "notes", Types: []string{"note"}}}}); err != nil {
		t.Fatal(err)
	}
	write(t, dir, map[string]string{
		"sections/home/config.yaml":       "baseURL: https://me.org/\n",
		"sections/home/static/a.txt":      "same",
		"sections/notes/static/a.txt":     "same",
		"sections/home/content/_index.md": "home",
		"sections/notes/content/stray.md": "no place",
	})
	c, _ := LoadConfig(dir)
	p, err := SwitchLayout(dir, c, LayoutSingle)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, SharedConfigName)); !strings.Contains(string(b), "baseURL: \"https://me.org/\"\n") {
		t.Errorf("config.yaml:\n%s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "static/a.txt")); string(b) != "same" || exists(filepath.Join(dir, "sections/notes/static/a.txt")) {
		t.Errorf("static merge: %q", b)
	}
	if !exists(filepath.Join(dir, "content/_index.md")) || !exists(filepath.Join(dir, "sections/notes/content/stray.md")) {
		t.Error("home page not moved, or the stray file moved")
	}
	if !slices.ContainsFunc(p.Notes, func(n string) bool { return strings.Contains(n, "stray.md stays") }) {
		t.Errorf("notes %q", p.Notes)
	}

	// Two different files for one place: refused.
	dir2 := t.TempDir()
	Init(dir2, InitOptions{Layout: LayoutDomains, Sections: []Section{{Name: "notes", Types: []string{"note"}}}})
	write(t, dir2, map[string]string{"sections/home/static/a.txt": "one", "sections/notes/static/a.txt": "two"})
	c2, _ := LoadConfig(dir2)
	if _, err := SwitchLayout(dir2, c2, LayoutSingle); !errors.Is(err, ErrLayoutConflict) {
		t.Errorf("different static files: %v", err)
	}
}

func names(c *Config) string {
	var n []string
	for _, s := range c.Sections {
		n = append(n, s.Name)
	}
	return strings.Join(n, ",")
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
