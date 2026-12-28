package services

import (
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"life/core/site"
)

// siteApp is an app with a notebook "garden" holding a published note and
// a published memo in the inbox.
func siteApp(t *testing.T, mod func(*Options)) (*App, string) {
	t.Helper()
	a, _ := newApp(t, newEnv(t), mod)
	must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "notebook", Name: "garden"}))
	n := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Bonsai watering", Notebook: "garden"}))
	must[*Item](t)(a.Items.Publish(n.ID, true))
	m := must[*Item](t)(a.Items.Create(NewItem{Type: "memo", Title: "Inbox memo"}))
	must[*Item](t)(a.Items.Publish(m.ID, true))
	return a, n.ID
}

// minimalTheme is a folder with the layouts a site needs.
func minimalTheme(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "layouts", "_default"), 0o755)
	os.WriteFile(filepath.Join(d, "layouts", "_default", "single.html"), []byte("<h1>{{ .Title }}</h1>{{ .Content }}"), 0o644)
	os.WriteFile(filepath.Join(d, "layouts", "_default", "list.html"), []byte("<title>{{ .Title }}</title>{{ range .Pages }}{{ .Title }}{{ end }}"), 0o644)
	return d
}

func TestSiteSetup(t *testing.T) {
	a, noteID := siteApp(t, nil)
	st := must[*SiteState](t)(a.Site.State())
	if st.Dir != "" || st.Exists {
		t.Fatalf("fresh state %+v", st)
	}
	if _, err := a.Site.Build(); !errors.Is(err, ErrNoSite) {
		t.Errorf("build without a site: %v", err)
	}

	dir := filepath.Join(t.TempDir(), "garden site")
	st = must[*SiteState](t)(a.Site.SetDir(dir))
	if st.Dir != dir || st.Exists {
		t.Fatalf("after SetDir %+v", st)
	}
	// Without notebooks: a section per type, from every notebook.
	byType := filepath.Join(t.TempDir(), "by type")
	must[*SiteState](t)(a.Site.SetDir(byType))
	st = must[*SiteState](t)(a.Site.Create("", "", nil, ""))
	// Whiteboards come before notes, so boards go to their own section (decision 0132).
	if len(st.Sections) != len(site.TypeSections()) || st.Sections[1].Name != "whiteboards" || st.Sections[2].Name != "notes" || strings.Join(st.Sections[2].Types, ",") != "note" {
		t.Errorf("type sections %+v", st.Sections)
	}
	if len(st.Pages) != 2 || len(st.Elsewhere) != 0 {
		t.Errorf("by type: pages %+v elsewhere %+v", st.Pages, st.Elsewhere)
	}
	must[*SiteState](t)(a.Site.SetDir(dir))
	if _, err := a.Site.Create("Garden", "", []string{"nope"}, ""); err == nil {
		t.Error("created with an unknown notebook")
	}
	st = must[*SiteState](t)(a.Site.Create("Garden", "", []string{"garden"}, ""))
	if !st.Exists || len(st.Sections) != 1 || st.Sections[0].Name != "garden" || st.Sections[0].Title != "garden" {
		t.Fatalf("after Create %+v", st)
	}
	if len(st.Pages) != 1 || st.Pages[0].ID != noteID || st.Pages[0].URL != "/garden/bonsai-watering/" {
		t.Errorf("pages %+v", st.Pages)
	}
	if len(st.Elsewhere) != 1 || st.Elsewhere[0].Title != "Inbox memo" {
		t.Errorf("elsewhere %+v", st.Elsewhere)
	}

	// The theme page of Settings saves prefs from an older copy: the site
	// folder stays.
	must[struct{}](t)(struct{}{}, a.Settings.SetPrefs(Prefs{Theme: "dark"}))
	if st := must[*SiteState](t)(a.Site.State()); st.Dir != dir {
		t.Errorf("SetPrefs cleared the site folder: %q", st.Dir)
	}

	// Sections: invalid ones are refused and site.toml is unchanged.
	if _, err := a.Site.SaveSections([]SiteSection{{Name: "Bad Name", Notebooks: []string{"garden"}}}); err == nil {
		t.Error("bad section saved")
	}
	st = must[*SiteState](t)(a.Site.SaveSections([]SiteSection{{Name: "notes", Title: "Notes", Notebooks: []string{"garden", "inbox"}}}))
	if len(st.Pages) != 2 || len(st.Elsewhere) != 0 {
		t.Errorf("after adding inbox: pages %+v elsewhere %+v", st.Pages, st.Elsewhere)
	}

	// An items section's introduction: the starter, then yours, kept by builds.
	in := must[*SitePageText](t)(a.Site.SectionIntro("notes"))
	if in.Text != "---\ntitle: \"Notes\"\n---\n" || in.File != filepath.Join(dir, "content", "notes", "_index.md") {
		t.Errorf("intro starter %+v", in)
	}
	intro := "---\ntitle: Notes\n---\nWhat I learn, as I learn it.\n"
	must[*SitePageText](t)(a.Site.SaveSectionIntro("notes", intro))
	must[*SiteBuild](t)(a.Site.Refresh())
	if b, _ := os.ReadFile(in.File); string(b) != intro {
		t.Errorf("intro after a build %q", b)
	}

	// A theme from a folder.
	st = must[*SiteState](t)(a.Site.InstallTheme(minimalTheme(t)))
	if st.Theme == "" || st.ThemeSource == "" {
		t.Errorf("theme %+v", st)
	}
	if _, err := a.Site.InstallTheme(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("missing theme installed")
	}
	// Reinstalling the recorded source works.
	must[*SiteState](t)(a.Site.InstallTheme(""))

	// A broken site.toml is shown, not failed.
	os.WriteFile(filepath.Join(dir, "site.toml"), []byte("[[section]]\nname = 'x'\nnotebooks = []\n"), 0o644)
	st = must[*SiteState](t)(a.Site.State())
	if st.Error == "" || !st.Exists {
		t.Errorf("broken site.toml: %+v", st)
	}
	// and can be fixed from the page.
	st = must[*SiteState](t)(a.Site.SaveSections([]SiteSection{{Name: "x", Notebooks: []string{"garden"}}}))
	if st.Error != "" {
		t.Errorf("after fix: %s", st.Error)
	}

	// Refresh writes the content without hugo.
	b := must[*SiteBuild](t)(a.Site.Refresh())
	if b.Pages != 1 || b.Written == 0 {
		t.Errorf("refresh %+v", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "content", "x", "bonsai-watering", "index.md")); err != nil {
		t.Error(err)
	}
}

func TestSiteNotOnPhone(t *testing.T) {
	a, _ := newApp(t, newEnv(t), func(o *Options) { o.Platform = AndroidPlatform })
	if _, err := a.Site.State(); !errors.Is(err, ErrNotOnPlatform) {
		t.Errorf("State: %v", err)
	}
	if _, err := a.Site.Build(); !errors.Is(err, ErrNotOnPlatform) {
		t.Errorf("Build: %v", err)
	}
}

func TestSiteBuildAndServe(t *testing.T) {
	if _, err := exec.LookPath("hugo"); err != nil {
		t.Skip("hugo not installed")
	}
	var opened []string
	a, _ := siteApp(t, func(o *Options) { o.OpenFile = func(p string) error { opened = append(opened, p); return nil } })
	dir := filepath.Join(t.TempDir(), "site")
	must[*SiteState](t)(a.Site.SetDir(dir))
	must[*SiteState](t)(a.Site.Create("Garden", "", []string{"garden"}, ""))
	must[*SiteState](t)(a.Site.InstallTheme(minimalTheme(t)))

	b := must[*SiteBuild](t)(a.Site.Build())
	html, err := os.ReadFile(filepath.Join(b.Public, "garden", "bonsai-watering", "index.html"))
	if err != nil || !strings.Contains(string(html), "<h1>Bonsai watering</h1>") {
		t.Fatalf("built page: %q %v\n%s", html, err, b.Output)
	}
	must[struct{}](t)(struct{}{}, a.Site.OpenFolder())
	if len(opened) != 1 || opened[0] != b.Public {
		t.Errorf("opened %v", opened)
	}

	url := must[string](t)(a.Site.Serve(14313 + os.Getpid()%1000))
	defer a.Site.StopServe()
	if st := must[*SiteState](t)(a.Site.State()); st.Serving != url {
		t.Errorf("serving %q, want %q", st.Serving, url)
	}
	if again := must[string](t)(a.Site.Serve(0)); again != url {
		t.Errorf("second Serve = %q", again)
	}
	resp, err := http.Get(strings.TrimSuffix(url, "/") + "/garden/bonsai-watering/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "Bonsai watering") {
		t.Errorf("served page: %s", body)
	}
	a.Site.StopServe()
	if st := must[*SiteState](t)(a.Site.State()); st.Serving != "" {
		t.Errorf("still serving %q", st.Serving)
	}
	if _, err := http.Get(url); err == nil {
		t.Error("server still answers")
	}
}

func TestSiteDomains(t *testing.T) {
	a, _ := siteApp(t, nil)
	dir := filepath.Join(t.TempDir(), "site")
	must[*SiteState](t)(a.Site.SetDir(dir))
	st := must[*SiteState](t)(a.Site.Create("Me", "", nil, "domains"))
	if st.Layout != "domains" || len(st.Sections) != len(site.TypeSections())+1 || st.Sections[0].Name != "home" || st.Sections[0].Kind != "page" || st.Sections[1].Kind != "items" {
		t.Fatalf("domains site %+v", st)
	}

	// The title is the shared Hugo config's (decision 0051).
	if b, _ := os.ReadFile(filepath.Join(dir, "config.yaml")); !strings.Contains(string(b), "\ntitle: \"Me\"\n") {
		t.Errorf("config.yaml:\n%s", b)
	}

	// A page section takes no items, whatever the page sends.
	secs := append(st.Sections, SiteSection{Name: "about", Kind: "page", Types: []string{"note"}, Port: 8090})
	st = must[*SiteState](t)(a.Site.SaveSections(secs))
	if s := st.Sections[len(st.Sections)-1]; s.Name != "about" || s.Kind != "page" || len(s.Types) != 0 || s.Port != 8090 {
		t.Errorf("about %+v", s)
	}

	// A page section's files: the starter page, a page under it, a file, data.
	pf := must[*SitePageText](t)(a.Site.ReadPageFile("about", "content/_index.md"))
	if pf.Text != "---\ntitle: \"about\"\n---\n" || pf.File != filepath.Join(dir, "sections", "about", "content", "_index.md") {
		t.Errorf("starter page %+v", pf)
	}
	text := "---\ntitle: About\n---\nAbout *me*: [CV](cv/).\n"
	must[*SitePageText](t)(a.Site.SavePageFile("about", "content/_index.md", text))
	if rel := must[string](t)(a.Site.NewSubpage("about", "cv", "CV")); rel != "content/cv/index.md" {
		t.Errorf("subpage %q", rel)
	}
	src := filepath.Join(t.TempDir(), "photo.jpg")
	os.WriteFile(src, []byte("jpg"), 0o600)
	if got := must[[]string](t)(a.Site.AddPageFiles("about", "content/cv", []string{src})); len(got) != 1 || got[0] != "content/cv/photo.jpg" {
		t.Errorf("added %v", got)
	}
	must[*SitePageText](t)(a.Site.SavePageFile("about", "data/movies.json", `[{"title": "Stalker"}]`))
	var paths []string
	for _, f := range must[[]SitePageFile](t)(a.Site.PageFiles("about")) {
		paths = append(paths, f.Path)
	}
	if want := []string{"content/_index.md", "content/cv/index.md", "content/cv/photo.jpg", "data/movies.json"}; !slices.Equal(paths, want) {
		t.Errorf("page files %v", paths)
	}
	must[*SiteBuild](t)(a.Site.Refresh())
	if b, _ := os.ReadFile(pf.File); string(b) != text {
		t.Errorf("page after a build %q", b)
	}
	if err := a.Site.RemovePageFile("about", "content/cv/photo.jpg"); err != nil {
		t.Error(err)
	}
	if _, err := a.Site.ReadPageFile("notes", "content/_index.md"); err == nil {
		t.Error("an items section has page files")
	}

	shared := must[*SiteConfigFile](t)(a.Site.ConfigFile(""))
	if shared.Path != filepath.Join(dir, "config.yaml") || !strings.Contains(shared.Text, "languageCode: en") {
		t.Errorf("shared config %+v", shared)
	}
	about := must[*SiteConfigFile](t)(a.Site.ConfigFile("about"))
	if !strings.Contains(about.Text, "http://localhost:8090/") || !strings.Contains(about.Text, "content: about") {
		t.Errorf("about config %+v", about)
	}
	if _, err := a.Site.ConfigFile("nope"); err == nil {
		t.Error("config of an unknown section")
	}
	if _, err := a.Site.SaveConfigFile("about", "params: [\n"); err == nil {
		t.Error("broken YAML saved")
	}
	must[*SiteConfigFile](t)(a.Site.SaveConfigFile("about", "baseURL: https://about.example.org/\n"))
	if got := must[*SiteConfigFile](t)(a.Site.ConfigFile("about")); got.Text != "baseURL: https://about.example.org/\n" {
		t.Errorf("saved %q", got.Text)
	}

	if _, err := exec.LookPath("hugo"); err != nil {
		t.Skip("hugo not installed")
	}
	must[*SiteState](t)(a.Site.InstallTheme(minimalTheme(t)))
	b := must[*SiteBuild](t)(a.Site.Build())
	for _, p := range []string{"home/index.html", "about/index.html", "notes/notes/bonsai-watering/index.html", "memos/memos/inbox-memo/index.html"} {
		if _, err := os.Stat(filepath.Join(b.Public, p)); err != nil {
			t.Errorf("%v\n%s", err, b.Output)
		}
	}
	if _, err := os.Stat(filepath.Join(b.Public, "ideas")); err == nil {
		t.Error("empty section built")
	}

	// A preview server per built section, each on its port.
	base := 15313 + os.Getpid()%1000
	st = must[*SiteState](t)(a.Site.State())
	for i := range st.Sections {
		st.Sections[i].Port = base + i
	}
	must[*SiteState](t)(a.Site.SaveSections(st.Sections))
	url := must[string](t)(a.Site.Serve(0))
	defer a.Site.StopServe()
	st = must[*SiteState](t)(a.Site.State())
	if len(st.Previews) != 4 || st.Serving != url || st.Previews[0].Section != "home" {
		t.Fatalf("previews %+v", st.Previews)
	}
	for _, p := range st.Previews {
		resp, err := http.Get(p.URL)
		if err != nil {
			t.Fatalf("%s: %v", p.Section, err)
		}
		resp.Body.Close()
	}
	a.Site.StopServe()
	if st := must[*SiteState](t)(a.Site.State()); len(st.Previews) != 0 || st.Serving != "" {
		t.Errorf("still serving %+v", st.Previews)
	}
}

func TestSiteSwitchLayout(t *testing.T) {
	a, _ := siteApp(t, nil)
	dir := filepath.Join(t.TempDir(), "site")
	must[*SiteState](t)(a.Site.SetDir(dir))
	must[*SiteState](t)(a.Site.Create("Me", "https://me.org/", nil, "single"))
	os.MkdirAll(filepath.Join(dir, "content"), 0o755)
	os.WriteFile(filepath.Join(dir, "content", "_index.md"), []byte("home"), 0o644)

	p := must[*SiteLayoutPlan](t)(a.Site.PlanLayout("domains"))
	if p.To != "domains" || len(p.Moves) != 1 || p.Moves[0].To != "sections/home/content/_index.md" || len(p.Conflicts) != 0 {
		t.Fatalf("plan %+v", p)
	}
	st := must[*SiteState](t)(a.Site.SwitchLayout("domains"))
	if st.Layout != "domains" || st.Sections[0].Name != "home" {
		t.Fatalf("state %+v", st)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "sections", "home", "config.yaml")); !strings.Contains(string(b), `baseURL: "https://me.org/"`) {
		t.Errorf("home's config.yaml:\n%s", b)
	}
	if _, err := a.Site.PlanLayout("domains"); err == nil {
		t.Error("plan to the layout it has")
	}
	st = must[*SiteState](t)(a.Site.SwitchLayout("single"))
	if st.Layout != "single" {
		t.Errorf("back: %+v", st)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "content", "_index.md")); string(b) != "home" {
		t.Errorf("home page back: %q", b)
	}
}

// Settings → Website → Move pages into Life (decision 0129).
func TestSiteImportPages(t *testing.T) {
	a, _ := siteApp(t, nil)
	dir := filepath.Join(t.TempDir(), "site")
	must[*SiteState](t)(a.Site.SetDir(dir))
	must[*SiteState](t)(a.Site.Create("Garden", "", nil, ""))
	if err := os.MkdirAll(filepath.Join(dir, "content"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "content", "about.md"), []byte("---\ntitle: About\n---\nMe.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dry := must[*site.PageImport](t)(a.Site.ImportPages(true))
	if len(dry.Pages) != 1 || dry.Pages[0].Path != "about" || dry.Pages[0].ID != "" {
		t.Fatalf("dry %+v", dry)
	}
	res := must[*site.PageImport](t)(a.Site.ImportPages(false))
	if len(res.Pages) != 1 || res.Pages[0].ID == "" {
		t.Fatalf("import %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, "content", "about.md")); !os.IsNotExist(err) {
		t.Errorf("about.md still there: %v", err)
	}
	st := must[*SiteState](t)(a.Site.State())
	if !slices.ContainsFunc(st.Pages, func(p SitePage) bool { return p.URL == "/about/" && p.Type == "page" }) {
		t.Errorf("pages %+v", st.Pages)
	}
}

// A section out of the menu round-trips through site.toml (decision 0133).
func TestSiteSectionMenu(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	dir := filepath.Join(t.TempDir(), "site")
	must[*SiteState](t)(a.Site.SetDir(dir))
	st := must[*SiteState](t)(a.Site.Create("Garden", "", nil, ""))
	secs := st.Sections
	secs[0].NoMenu = true
	st = must[*SiteState](t)(a.Site.SaveSections(secs))
	if !st.Sections[0].NoMenu || st.Sections[1].NoMenu {
		t.Errorf("sections %+v", st.Sections)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "site.toml"))
	if !strings.Contains(string(b), "\nmenu = false\n") {
		t.Errorf("site.toml:\n%s", b)
	}
}

// TestSitePush: Publish builds, commits and pushes; without life site github
// or a public address it refuses.
func TestSitePush(t *testing.T) {
	for _, bin := range []string{"hugo", "git"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip(bin + " not installed")
		}
	}
	var opened []string
	a, _ := siteApp(t, func(o *Options) { o.OpenFile = func(p string) error { opened = append(opened, p); return nil } })
	dir, remote := filepath.Join(t.TempDir(), "site"), t.TempDir()
	must[*SiteState](t)(a.Site.SetDir(dir))
	must[*SiteState](t)(a.Site.Create("Garden", "https://garden.example.org/", []string{"garden"}, ""))
	must[*SiteState](t)(a.Site.InstallTheme(minimalTheme(t)))
	if _, err := a.Site.Push(); !errors.Is(err, site.ErrNoGitHub) {
		t.Errorf("push without GitHub: %v", err)
	}

	cfg := filepath.Join(remote, "gitconfig")
	os.WriteFile(cfg, []byte("[user]\nname = T\nemail = t@example.org\n[url \""+filepath.ToSlash(remote)+"/r.git\"]\npushInsteadOf = git@github.com:me/garden.git\n"), 0o644)
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	if out, err := exec.Command("git", "init", "--bare", filepath.Join(remote, "r.git")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if _, err := a.Site.SetupGitHub("garden"); err == nil {
		t.Error("a repository without its owner was accepted")
	}
	st := must[*SiteState](t)(a.Site.SetupGitHub(" me/garden "))
	if st.GitHub != "me/garden" || len(st.Images) != 1 ||
		st.Images[0] != (SiteImage{Name: "ghcr.io/me/garden", Address: "https://garden.example.org/", Port: 8081}) {
		t.Errorf("state: github %q images %+v", st.GitHub, st.Images)
	}
	must[struct{}](t)(struct{}{}, a.Site.OpenServerFiles())
	if len(opened) != 1 || opened[0] != filepath.Join(dir, "deploy") {
		t.Errorf("opened %v", opened)
	}
	b := must[*SiteBuild](t)(a.Site.Push())
	if b.Commit == "" || b.Actions != "https://github.com/me/garden/actions" || b.Pages != 1 {
		t.Errorf("push %+v", b)
	}
	if b := must[*SiteBuild](t)(a.Site.Push()); b.Commit != "" {
		t.Errorf("second push made a commit: %+v", b)
	}
}
