package site

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"life/core/exportfmt"
	"life/core/items"
	"life/core/model"
)

func TestConfigValidateLayout(t *testing.T) {
	page := func(name string) Section { return Section{Name: name, Kind: KindPage} }
	notes := Section{Name: "notes", Types: []string{"note"}}
	cases := []struct {
		name string
		c    Config
		ok   bool
	}{
		{"page section", Config{Sections: []Section{page("about")}}, true},
		{"page and items", Config{Layout: LayoutDomains, Sections: []Section{page("home"), notes}}, true},
		{"page with types", Config{Sections: []Section{{Name: "a", Kind: KindPage, Types: []string{"note"}}}}, false},
		{"page with notebooks", Config{Sections: []Section{{Name: "a", Kind: KindPage, Notebooks: []string{"x"}}}}, false},
		{"page with archived", Config{Sections: []Section{{Name: "a", Kind: KindPage, IncludeArchived: true}}}, false},
		{"explicit items kind", Config{Sections: []Section{{Name: "n", Kind: KindItems, Types: []string{"note"}}}}, true},
		{"unknown kind", Config{Sections: []Section{{Name: "n", Kind: "blog", Types: []string{"note"}}}}, false},
		{"unknown layout", Config{Layout: "multi"}, false},
		{"single layout", Config{Layout: LayoutSingle, Sections: []Section{notes}}, true},
		{"port out of range", Config{Sections: []Section{{Name: "n", Kind: KindPage, Port: 70000}}}, false},
		{"same port, domains", Config{Layout: LayoutDomains, Sections: []Section{{Name: "a", Kind: KindPage, Port: 1314}, page("b")}}, false},
		{"same port, single", Config{Sections: []Section{{Name: "a", Kind: KindPage, Port: 1314}, page("b")}}, true},
		{"own ports", Config{Layout: LayoutDomains, Sections: []Section{{Name: "a", Kind: KindPage, Port: 8000}, page("b")}}, true},
		{"identity", Config{Title: "Ann", Description: "Builder *and* reader.", License: "MIT"}, true},
		{"title on two lines", Config{Title: "a\nb"}, false},
		{"long license", Config{License: strings.Repeat("x", 101)}, false},
		{"long slogan", Config{Description: strings.Repeat("x", 501)}, false},
	}
	for _, c := range cases {
		if err := c.c.Validate(); (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok=%v", c.name, err, c.ok)
		}
	}
	c := Config{Sections: []Section{{Name: "a", Kind: KindPage, Port: 8000}, page("b")}}
	if c.PreviewPort(0) != 8000 || c.PreviewPort(1) != 1314 {
		t.Errorf("ports %d %d", c.PreviewPort(0), c.PreviewPort(1))
	}
	if !page("x").IsPage() || notes.IsPage() || notes.Matches("note", false, "") == false || page("x").Matches("note", false, "") {
		t.Error("IsPage / Matches")
	}
}

func TestGeneratePageSections(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	cfg := &Config{Sections: []Section{{Name: "about", Title: "About me", Kind: KindPage}, {Name: "notes", Types: []string{"note"}}}}
	f.item(t, "garden", "Bee", "", true)
	if _, err := Generate(ctx, f.db, dir, cfg, exportfmt.Files{}, false); err != nil {
		t.Fatal(err)
	}
	about := filepath.Join(dir, "content", "about", "_index.md")
	b, err := os.ReadFile(about)
	if err != nil || !strings.Contains(string(b), `title: "About me"`) {
		t.Fatalf("about page: %q, %v", b, err)
	}

	// Your text is kept by later builds, and stays when the section goes.
	os.WriteFile(about, []byte("---\ntitle: Me\n---\nHello.\n"), 0o644)
	if _, err := Generate(ctx, f.db, dir, cfg, exportfmt.Files{}, false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(about); !strings.Contains(string(b), "Hello.") {
		t.Fatalf("edited page overwritten: %q", b)
	}
	cfg.Sections = cfg.Sections[1:]
	if _, err := Generate(ctx, f.db, dir, cfg, exportfmt.Files{}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(about); err != nil {
		t.Fatalf("edited page of a removed section deleted: %v", err)
	}

	// An unchanged page of a removed section goes.
	cfg.Sections = append(cfg.Sections, Section{Name: "contact", Kind: KindPage})
	if _, err := Generate(ctx, f.db, dir, cfg, exportfmt.Files{}, false); err != nil {
		t.Fatal(err)
	}
	cfg.Sections = cfg.Sections[:1]
	if _, err := Generate(ctx, f.db, dir, cfg, exportfmt.Files{}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "content", "contact")); !os.IsNotExist(err) {
		t.Fatalf("unchanged page of a removed section kept: %v", err)
	}
}

func domainsSite(t *testing.T) (*fixture, string, *Config) {
	t.Helper()
	f := newFixture(t)
	dir := filepath.Join(t.TempDir(), "site")
	cfg := &Config{Layout: LayoutDomains, Sections: []Section{
		{Name: "home", Kind: KindPage, Title: "Home"},
		{Name: "notes", Title: "Notes", Types: []string{"note"}},
		{Name: "projects", Types: []string{"project"}},
		{Name: "about", Kind: KindPage, Port: 8080},
	}}
	if err := Init(dir, InitOptions{Title: "Me", Sections: cfg.Sections, Layout: LayoutDomains}); err != nil {
		t.Fatal(err)
	}
	return f, dir, cfg
}

func TestInitDomains(t *testing.T) {
	_, dir, _ := domainsSite(t)
	got := files(t, dir)
	want := []string{".gitignore", "config.yaml", "sections/about/config.yaml", "sections/home/config.yaml",
		"sections/notes/config.yaml", "sections/projects/config.yaml", "site.toml"}
	if !slices.Equal(got, want) {
		t.Fatalf("files\n got %v\nwant %v", got, want)
	}
	c, err := LoadConfig(dir)
	if err != nil || !c.Domains() {
		t.Fatalf("site.toml: %+v, %v", c, err)
	}
	if u := SectionBaseURL(dir, "about"); u != "http://localhost:8080/" {
		t.Errorf("about baseURL %q", u)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "sections", "home", "config.yaml"))
	var m map[string]any
	if err := yaml.Unmarshal(b, &m); err != nil || m["params"].(map[string]any)["content"] != "home" {
		t.Errorf("home config: %v %v", m, err)
	}

	// Theme line in the shared config.yaml.
	for _, name := range []string{"lunar", "other"} {
		if err := SetTheme(dir, name); err != nil {
			t.Fatal(err)
		}
		if got := CurrentTheme(dir); got != name {
			t.Errorf("CurrentTheme = %q, want %q", got, name)
		}
	}
	b, _ = os.ReadFile(filepath.Join(dir, SharedConfigName))
	if strings.Count(string(b), "theme:") != 1 || CheckConfigText("config.yaml", string(b)) != nil {
		t.Errorf("config.yaml:\n%s", b)
	}
	if err := Init(dir, InitOptions{Layout: LayoutDomains}); err == nil {
		t.Error("init over a site")
	}
}

func TestGenerateDomains(t *testing.T) {
	f, dir, cfg := domainsSite(t)
	b := f.item(t, "garden", "Bee", "", true)
	f.item(t, "garden", "Plan", "See [["+b.ID+"]].", true, func(it *model.Item) {
		if err := items.Convert(it, model.TypeProject); err != nil {
			t.Fatal(err)
		}
	})
	os.WriteFile(filepath.Join(dir, "sections", "notes", "config.yaml"), []byte("baseURL: https://notes.example.org/\n"), 0o644)
	res, err := Generate(ctx, f.db, dir, cfg, exportfmt.Files{}, false)
	if err != nil {
		t.Fatal(err)
	}
	got := files(t, filepath.Join(dir, "sections"))
	for _, want := range []string{
		"home/content/_index.md", "about/content/_index.md",
		"notes/content/notes/_index.md", "notes/content/notes/bee/index.md", "notes/layouts/shortcodes/image.html", "notes/layouts/partials/life-embed.html",
		"projects/content/projects/plan/index.md", "projects/layouts/shortcodes/sheet.html",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	plan, _ := os.ReadFile(filepath.Join(dir, "sections", "projects", "content", "projects", "plan", "index.md"))
	if !strings.Contains(string(plan), "[Bee](https://notes.example.org/notes/bee/)") {
		t.Errorf("link between sections:\n%s", plan)
	}

	var names []string
	for _, s := range cfg.Built(res) {
		names = append(names, s.Name)
	}
	if !slices.Equal(names, []string{"home", "notes", "projects", "about"}) {
		t.Errorf("built %v", names)
	}
}

func TestTargets(t *testing.T) {
	f, dir, cfg := domainsSite(t)
	f.item(t, "garden", "Bee", "", true)
	res, err := Generate(ctx, f.db, dir, cfg, exportfmt.Files{}, false)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "sections", "home", "config.yaml"), []byte("baseURL: https://example.org/\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "sections", "about", "config.yaml"), []byte("title: no address\n"), 0o644)

	nav := func(preview bool) []map[string]string {
		t.Helper()
		ts, err := Targets(dir, cfg, res, "", preview)
		if err != nil {
			t.Fatal(err)
		}
		if len(ts) != 3 || ts[1].Section != "notes" || ts[1].Port != 1314 || ts[2].Port != 8080 ||
			!strings.HasSuffix(ts[1].Public, filepath.Join("public", "notes")) || len(ts[1].Configs) != 3 {
			t.Fatalf("targets %+v", ts)
		}
		b, err := os.ReadFile(ts[0].Configs[0])
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Params struct{ Navigation []map[string]string }
			Menus  struct{ Main []map[string]any }
		}
		if err := yaml.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		if len(m.Menus.Main) != len(m.Params.Navigation) {
			t.Errorf("menus.main %v", m.Menus.Main)
		}
		return m.Params.Navigation
	}
	got := nav(true)
	want := []map[string]string{
		{"name": "Home", "identifier": "home", "url": "http://localhost:1313/"},
		{"name": "Notes", "identifier": "notes", "url": "http://localhost:1314/"},
		{"name": "about", "identifier": "about", "url": "http://localhost:8080/"},
	}
	if !slices.EqualFunc(got, want, mapsEqual) {
		t.Errorf("preview nav\n got %v\nwant %v", got, want)
	}
	got = nav(false)
	want = []map[string]string{ // about has no baseURL: no link
		{"name": "Home", "identifier": "home", "url": "https://example.org/"},
		{"name": "Notes", "identifier": "notes", "url": "http://localhost:1314/"},
	}
	if !slices.EqualFunc(got, want, mapsEqual) {
		t.Errorf("build nav\n got %v\nwant %v", got, want)
	}

	// Layout single: one target, relative menu, the site's own config last.
	single := t.TempDir()
	scfg := &Config{Sections: []Section{{Name: "about", Kind: KindPage}, {Name: "notes", Types: []string{"note"}}, {Name: "ideas", Types: []string{"idea"}}}}
	if err := Init(single, InitOptions{Sections: scfg.Sections}); err != nil {
		t.Fatal(err)
	}
	sres, err := Generate(ctx, f.db, single, scfg, exportfmt.Files{}, false)
	if err != nil {
		t.Fatal(err)
	}
	ts, err := Targets(single, scfg, sres, "", false)
	if err != nil || len(ts) != 1 || filepath.Base(ts[0].Configs[1]) != HugoConfigName {
		t.Fatalf("single targets %+v, %v", ts, err)
	}
	b, _ := os.ReadFile(ts[0].Configs[0])
	if !strings.Contains(string(b), "url: /about/") || !strings.Contains(string(b), "url: /notes/") || strings.Contains(string(b), "ideas") {
		t.Errorf("single nav:\n%s", b)
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestCheckConfigText(t *testing.T) {
	cases := []struct {
		file, text string
		ok         bool
	}{
		{"config.yaml", "baseURL: x\nparams:\n  content: notes\n", true},
		{"config.yaml", "params:\n content: [\n", false},
		{"hugo.toml", "title = 'x'\n[params]\na = 1\n", true},
		{"hugo.toml", "title = \n", false},
		{"hugo.json", `{"title": "x"}`, true},
		{"hugo.ini", "", false},
	}
	for _, c := range cases {
		if err := CheckConfigText(c.file, c.text); (err == nil) != c.ok {
			t.Errorf("%s %q: %v", c.file, c.text, err)
		}
	}
}

func TestConfigFilePath(t *testing.T) {
	_, dir, cfg := domainsSite(t)
	if p, err := ConfigFilePath(dir, cfg, ""); err != nil || p != filepath.Join(dir, "config.yaml") {
		t.Errorf("shared: %s %v", p, err)
	}
	if p, err := ConfigFilePath(dir, cfg, "notes"); err != nil || p != filepath.Join(dir, "sections", "notes", "config.yaml") {
		t.Errorf("notes: %s %v", p, err)
	}
	if _, err := ConfigFilePath(dir, cfg, "../x"); err == nil {
		t.Error("unknown section")
	}
	if _, err := ConfigFilePath(dir, &Config{Sections: cfg.Sections}, "notes"); err == nil {
		t.Error("section config with layout single")
	}
}

// TestHugoDomainsBuild builds a domains site with a theme that, like
// lunar, shows a site by params.content and draws params.navigation.
func TestHugoDomainsBuild(t *testing.T) {
	if _, err := exec.LookPath("hugo"); err != nil {
		t.Skip("hugo not installed")
	}
	f, dir, cfg := domainsSite(t)
	theme := t.TempDir()
	os.MkdirAll(filepath.Join(theme, "layouts", "_default"), 0o755)
	base := `<nav>{{ range .Site.Params.navigation }}<a id="{{ .identifier }}" href="{{ .url }}">{{ .name }}</a>{{ end }}</nav>` +
		`<main data-content="{{ .Site.Params.content }}">{{ block "main" . }}{{ end }}</main>`
	os.WriteFile(filepath.Join(theme, "layouts", "_default", "baseof.html"), []byte(base), 0o644)
	os.WriteFile(filepath.Join(theme, "layouts", "index.html"), []byte(`{{ define "main" }}{{ .Content }}{{ range where .Site.RegularPages "Section" .Site.Params.content }}<a class="page" href="{{ .RelPermalink }}">{{ .Title }}</a>{{ end }}{{ end }}`), 0o644)
	os.WriteFile(filepath.Join(theme, "layouts", "_default", "single.html"), []byte(`{{ define "main" }}<h1>{{ .Title }}</h1>{{ .Content }}{{ end }}`), 0o644)
	os.WriteFile(filepath.Join(theme, "layouts", "_default", "list.html"), []byte(`{{ define "main" }}{{ .Content }}{{ end }}`), 0o644)
	name, err := InstallTheme(ctx, dir, theme)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetTheme(dir, name); err != nil {
		t.Fatal(err)
	}
	// Your params win over the generated menu; the section's over the shared.
	os.WriteFile(filepath.Join(dir, "sections", "about", "config.yaml"), []byte(
		"baseURL: http://localhost:8080/\nparams:\n  content: about\n  navigation:\n    - {name: Back, identifier: back, url: /}\n"), 0o644)

	f.item(t, "garden", "Bee", "Buzz", true)
	res, err := Generate(ctx, f.db, dir, cfg, exportfmt.Files{}, false)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "sections", "home", "content", "_index.md"), []byte("---\ntitle: Home\n---\nWelcome home.\n"), 0o644)
	ts, err := Targets(dir, cfg, res, "", false)
	if err != nil {
		t.Fatal(err)
	}
	// An earlier single-site build's output, and a dot file of yours.
	os.MkdirAll(filepath.Join(dir, "public", "categories"), 0o755)
	os.WriteFile(filepath.Join(dir, "public", "index.html"), []byte("old"), 0o644)
	os.WriteFile(filepath.Join(dir, "public", ".keep"), nil, 0o644)
	var out bytes.Buffer
	if err := BuildTargets(ctx, cfg, ts, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	read := func(p ...string) string {
		b, err := os.ReadFile(filepath.Join(append([]string{dir, "public"}, p...)...))
		if err != nil {
			t.Fatalf("%v\n%s", err, out.String())
		}
		return string(b)
	}
	var left []string
	entries, _ := os.ReadDir(filepath.Join(dir, "public"))
	for _, e := range entries {
		left = append(left, e.Name())
	}
	if !slices.Equal(left, []string{".keep", "about", "home", "notes"}) {
		t.Errorf("public/ holds %v", left)
	}
	home := read("home", "index.html")
	for _, want := range []string{`data-content="home"`, "Welcome home.", `<a id="notes" href="http://localhost:1314/">Notes</a>`, `<a id="about" href="http://localhost:8080/">about</a>`} {
		if !strings.Contains(home, want) {
			t.Errorf("home lacks %s\n%s", want, home)
		}
	}
	if strings.Contains(home, `id="projects"`) {
		t.Errorf("empty section in the menu\n%s", home)
	}
	notes := read("notes", "index.html")
	if !strings.Contains(notes, `data-content="notes"`) || !strings.Contains(notes, `<a class="page" href="/notes/bee/">Bee</a>`) {
		t.Errorf("notes index\n%s", notes)
	}
	if bee := read("notes", "notes", "bee", "index.html"); !strings.Contains(bee, "<h1>Bee</h1>") {
		t.Errorf("bee\n%s", bee)
	}
	if about := read("about", "index.html"); !strings.Contains(about, `<a id="back" href="/">Back</a>`) || strings.Contains(about, `id="home"`) {
		t.Errorf("about menu not yours\n%s", about)
	}
}

// TestHugoPath: hugo runs with its own folder first on PATH, so Dart Sass
// installed next to it is found by an app whose PATH lacks that folder.
func TestHugoPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake hugo is a shell script")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	dir := t.TempDir()
	fake := filepath.Join(dir, "hugo")
	os.WriteFile(fake, []byte("#!/bin/sh\necho \"$PATH\"\n"), 0o755)
	t.Setenv("PATH", "/usr/bin:/bin")
	var out bytes.Buffer
	if err := runHugo(ctx, &Config{Hugo: fake}, &out); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != dir+":/usr/bin:/bin" {
		t.Errorf("PATH = %q", got)
	}
}

func TestGeneratedConfig(t *testing.T) {
	dir := t.TempDir()
	c := &Config{Layout: LayoutDomains,
		Sections: []Section{{Name: "home", Kind: KindPage}, {Name: "notes", Types: []string{"note"}}}}
	if err := Init(dir, InitOptions{Title: "Ann Lee", Layout: c.Layout, Sections: c.Sections}); err != nil {
		t.Fatal(err)
	}
	p, err := writeGenerated(dir, c, c.Sections, true)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	var m map[string]any
	if err := yaml.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	params, _ := m["params"].(map[string]any)
	// The name, slogan and license are the Hugo config's (decision 0051).
	if m["title"] != nil || params["description"] != nil || params["license"] != nil || params["navigation"] == nil {
		t.Errorf("generated config:\n%s", b)
	}
	// params.build: a build counts, a preview shows the last count as dev.
	readBuild := func(preview bool) BuildInfo {
		t.Helper()
		p, err := writeGenerated(dir, c, c.Sections, preview)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(p)
		var m struct{ Params struct{ Build BuildInfo } }
		if err := yaml.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m.Params.Build
	}
	if b := readBuild(false); b != (BuildInfo{Type: "release", Number: 1}) {
		t.Errorf("first build %+v", b)
	}
	readBuild(false)
	if b := readBuild(true); b != (BuildInfo{Type: "dev", Number: 2}) {
		t.Errorf("preview %+v", b)
	}
	if _, err := exec.LookPath("git"); err == nil {
		git := func(args ...string) {
			cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		git("init", "-q")
		git("commit", "-q", "--allow-empty", "-m", "x")
		if b := readBuild(true); len(b.Commit) < 7 {
			t.Errorf("no commit in %+v", b)
		}
	}

	// Nothing set: the generated config leaves the keys out, so a theme default stays.
	p, _ = writeGenerated(dir, &Config{Layout: LayoutDomains, Sections: c.Sections}, c.Sections, false)
	if b, _ := os.ReadFile(p); strings.Contains(string(b), "\ntitle:") || strings.Contains(string(b), "license:") {
		t.Errorf("empty identity written:\n%s", b)
	}
}

func TestPageFilePath(t *testing.T) {
	secs := []Section{{Name: "about", Kind: KindPage}, {Name: "notes", Types: []string{"note"}}}
	single := &Config{Sections: secs}
	domains := &Config{Layout: LayoutDomains, Sections: secs}
	if p, err := PageFilePath("/s", single, "about"); err != nil || p != filepath.Join("/s", "content", "about", "_index.md") {
		t.Errorf("single: %q %v", p, err)
	}
	if p, err := PageFilePath("/s", domains, "about"); err != nil || p != filepath.Join("/s", "sections", "about", "content", "_index.md") {
		t.Errorf("domains: %q %v", p, err)
	}
	if _, err := PageFilePath("/s", single, "notes"); err == nil {
		t.Error("an items section has a page file")
	}
	if _, err := PageFilePath("/s", single, "nope"); err == nil {
		t.Error("an unknown section has a page file")
	}
	if got := PageStarter(Section{Name: "about", Title: `Me "here"`}); got != "---\ntitle: \"Me \\\"here\\\"\"\n---\n" {
		t.Errorf("starter %q", got)
	}
}

func TestIntroFilePath(t *testing.T) {
	secs := []Section{{Name: "about", Kind: KindPage}, {Name: "notes", Types: []string{"note"}}}
	if p, err := IntroFilePath("/s", &Config{Sections: secs}, "notes"); err != nil || p != filepath.Join("/s", "content", "notes", "_index.md") {
		t.Errorf("single: %q %v", p, err)
	}
	if p, err := IntroFilePath("/s", &Config{Layout: LayoutDomains, Sections: secs}, "notes"); err != nil || p != filepath.Join("/s", "sections", "notes", "content", "notes", "_index.md") {
		t.Errorf("domains: %q %v", p, err)
	}
	if _, err := IntroFilePath("/s", &Config{Sections: secs}, "about"); err == nil {
		t.Error("a page section has an introduction")
	}
	if _, err := IntroFilePath("/s", &Config{Sections: secs}, "nope"); err == nil {
		t.Error("an unknown section has an introduction")
	}
}

// A section with menu = false is built but not in the generated menu, and
// params.mainURL keeps the home section's address (decision 0133).
func TestMenuAndMainURL(t *testing.T) {
	dir := t.TempDir()
	home := Section{Name: "home", Kind: KindPage}
	home.SetInMenu(false)
	c := &Config{Layout: LayoutDomains, Sections: []Section{home, {Name: "notes", Types: []string{"note"}}}}
	if err := SaveConfig(dir, c); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ConfigName))
	if strings.Count(string(b), "\nmenu = false\n") != 1 {
		t.Errorf("site.toml:\n%s", b)
	}
	read, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if read.Sections[0].InMenu() || !read.Sections[1].InMenu() {
		t.Errorf("read back %+v", read.Sections)
	}
	p, err := writeGenerated(dir, read, read.Sections, true)
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Params struct {
			MainURL    string              `yaml:"mainURL"`
			Navigation []map[string]string `yaml:"navigation"`
		}
		Menus struct{ Main []navEntry }
	}
	g, _ := os.ReadFile(p)
	if err := yaml.Unmarshal(g, &m); err != nil {
		t.Fatal(err)
	}
	if m.Params.MainURL != "http://localhost:1313/" || len(m.Params.Navigation) != 1 || m.Params.Navigation[0]["identifier"] != "notes" ||
		len(m.Menus.Main) != 1 {
		t.Errorf("generated:\n%s", g)
	}
	// One site: no main URL to give.
	if u := mainURL(dir, &Config{Sections: c.Sections}, false); u != "" {
		t.Errorf("single layout mainURL %q", u)
	}
}
