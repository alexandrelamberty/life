package services

import (
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
	os.WriteFile(filepath.Join(d, "layouts", "_default", "list.html"), []byte("{{ range .Pages }}{{ .Title }}{{ end }}"), 0o644)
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
	st = must[*SiteState](t)(a.Site.Create("", "", nil))
	if len(st.Sections) != 5 || st.Sections[1].Name != "notes" || strings.Join(st.Sections[1].Types, ",") != "note" {
		t.Errorf("type sections %+v", st.Sections)
	}
	if len(st.Pages) != 2 || len(st.Elsewhere) != 0 {
		t.Errorf("by type: pages %+v elsewhere %+v", st.Pages, st.Elsewhere)
	}
	must[*SiteState](t)(a.Site.SetDir(dir))
	if _, err := a.Site.Create("Garden", "", []string{"nope"}); err == nil {
		t.Error("created with an unknown notebook")
	}
	st = must[*SiteState](t)(a.Site.Create("Garden", "", []string{"garden"}))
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
	must[*SiteState](t)(a.Site.Create("Garden", "", []string{"garden"}))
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
