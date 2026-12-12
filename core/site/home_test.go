package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHomeSection(t *testing.T) {
	notes := "[[section]]\nname = 'notes'\ntypes = ['note']\n"
	for _, c := range []struct {
		name, toml string
		want       []string // section names after LoadConfig
		added      bool
		err        string
	}{
		{"domains without home", "layout = 'domains'\n" + notes, []string{"home", "notes"}, true, ""},
		{"domains, home last", "layout = 'domains'\n" + notes + "[[section]]\nname = 'home'\nkind = 'page'\n", []string{"home", "notes"}, true, ""},
		{"domains, home first", "layout = 'domains'\n[[section]]\nname = 'home'\nkind = 'page'\n" + notes, []string{"home", "notes"}, false, ""},
		{"domains, home takes items", "layout = 'domains'\n[[section]]\nname = 'home'\ntypes = ['memo']\n", nil, false, "main domain"},
		{"single: no home added", notes, []string{"notes"}, false, ""},
		{"single: a home of items is fine", "[[section]]\nname = 'home'\ntypes = ['memo']\n", []string{"home"}, false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			os.WriteFile(filepath.Join(dir, ConfigName), []byte(c.toml), 0o644)
			cfg, err := LoadConfig(dir)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("error %v, want %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, s := range cfg.Sections {
				got = append(got, s.Name)
			}
			if strings.Join(got, ",") != strings.Join(c.want, ",") || cfg.homeAdded != c.added {
				t.Errorf("sections %v added %v, want %v %v", got, cfg.homeAdded, c.want, c.added)
			}
			if cfg.Domains() && (!cfg.Sections[0].IsPage() || cfg.PreviewPort(0) != 1313) {
				t.Errorf("home %+v port %d", cfg.Sections[0], cfg.PreviewPort(0))
			}
		})
	}
}

// A build of a domains site without home saves it, makes its folder,
// keeps an existing one, links it in the menu, and says so once.
func TestTargetsAddsHome(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ConfigName), []byte("layout = 'domains'\n[[section]]\nname = 'about'\nkind = 'page'\n"), 0o644)
	os.WriteFile(filepath.Join(dir, SharedConfigName), []byte("languageCode: en\n"), 0o644)
	os.MkdirAll(SectionDir(dir, HomeSection), 0o755)
	mine := "baseURL: \"https://example.org/\"\nparams:\n  content: home\n"
	os.WriteFile(filepath.Join(SectionDir(dir, HomeSection), SectionConfigName), []byte(mine), 0o644)
	c, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	res := &Result{}
	ts, err := Targets(dir, c, res, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) != 2 || ts[0].Section != HomeSection || !strings.HasSuffix(ts[0].Public, filepath.Join("public", "home")) {
		t.Errorf("targets %+v", ts)
	}
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], `page section "home" first`) {
		t.Errorf("notes %q", res.Notes)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ConfigName)); !strings.Contains(string(b), "[[section]]\nname = 'home'") &&
		!strings.Contains(string(b), "name = 'home'") {
		t.Errorf("site.toml:\n%s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(SectionDir(dir, HomeSection), SectionConfigName)); string(b) != mine {
		t.Errorf("home's config.yaml changed:\n%s", b)
	}
	if _, err := os.Stat(filepath.Join(SectionDir(dir, "about"), SectionConfigName)); err != nil {
		t.Errorf("about has no config.yaml: %v", err)
	}
	nav := navigation(dir, c, c.Built(res), false)
	if len(nav) == 0 || nav[0].Identifier != HomeSection || nav[0].URL != "https://example.org/" {
		t.Errorf("menu %+v", nav)
	}
	// The next build has nothing to say.
	c, _ = LoadConfig(dir)
	res = &Result{}
	if _, err := Targets(dir, c, res, "", false); err != nil || len(res.Notes) != 0 {
		t.Errorf("second build: notes %q, %v", res.Notes, err)
	}
}
