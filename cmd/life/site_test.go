package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSiteCLI(t *testing.T) {
	c := newCLI(t)
	c.ok("collections", "new", "garden", "--kind", "notebook")
	n := id(c.ok("note", "new", "Hello world", "--collection", "garden", "--no-edit"))
	id(c.ok("note", "new", "Not published", "--collection", "garden", "--no-edit"))
	m := id(c.ok("memo", "Inbox memo"))

	c.ok("note", "publish", n)
	if _, errOut, _ := c.runIn("", "note", "publish", n); !strings.Contains(errOut, "already published") {
		t.Errorf("second publish: %s", errOut)
	}
	if out := c.ok("note", "show", n); !strings.Contains(out, "publish: true") {
		t.Errorf("show:\n%s", out)
	}
	c.ok("memo", "publish", m)

	dir := filepath.Join(c.home, "site")
	c.fails(exitError, "site", "build", dir) // no site yet
	c.fails(exitNotFound, "site", "init", dir, "--notebook", "nope")
	c.ok("site", "init", dir, "--title", "Garden", "--description", "Notes that grow.", "--license", "MIT", "--notebook", "garden")
	if b, _ := os.ReadFile(filepath.Join(dir, "hugo.toml")); !strings.Contains(string(b), `title = "Garden"`) ||
		!strings.Contains(string(b), "[params]\ndescription = \"Notes that grow.\"\nlicense = \"MIT\"\n") {
		t.Errorf("hugo.toml:\n%s", b)
	}
	c.fails(exitError, "site", "init", dir)
	c.fails(exitUsage, "site", "theme", dir) // no theme yet

	var res struct {
		Pages []struct {
			ID, URL string
		} `json:"pages"`
		Elsewhere []string `json:"elsewhere"`
	}
	if err := json.Unmarshal([]byte(c.ok("site", "build", dir, "--dry-run", "--format", "json")), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Pages) != 1 || res.Pages[0].ID != n || res.Pages[0].URL != "/garden/hello-world/" {
		t.Errorf("pages %+v", res.Pages)
	}
	if len(res.Elsewhere) != 1 || res.Elsewhere[0] != m {
		t.Errorf("elsewhere %v", res.Elsewhere)
	}
	if _, err := os.Stat(filepath.Join(dir, "content", "garden", "hello-world")); err == nil {
		t.Error("dry run wrote content")
	}

	_, errOut, code := c.runIn("", "site", "build", dir, "--no-hugo")
	if code != exitOK || !strings.Contains(errOut, "1 pages") || !strings.Contains(errOut, "Inbox memo") {
		t.Fatalf("build: %d %s", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "content", "garden", "hello-world", "index.md")); err != nil {
		t.Fatal(err)
	}

	c.ok("note", "unpublish", n)
	if out := c.ok("note", "show", n); strings.Contains(out, "publish:") {
		t.Errorf("unpublish kept the key:\n%s", out)
	}
	c.ok("site", "build", dir, "--no-hugo")
	if _, err := os.Stat(filepath.Join(dir, "content", "garden", "hello-world")); !os.IsNotExist(err) {
		t.Errorf("unpublished page still there: %v", err)
	}

	os.WriteFile(filepath.Join(dir, "site.toml"), []byte("[[section]]\nname = 'Bad Name'\nnotebooks = ['garden']\n"), 0o644)
	c.fails(exitInvalid, "site", "build", dir)
}

// TestSiteByType: without --notebook, a site has a section per type and
// takes published items from every notebook.
func TestSiteByType(t *testing.T) {
	c := newCLI(t)
	c.ok("collections", "new", "garden", "--kind", "notebook")
	n := id(c.ok("note", "new", "A note", "--collection", "garden", "--no-edit"))
	p := id(c.ok("project", "new", "A project", "--no-edit"))
	c.ok("note", "publish", n)
	c.ok("project", "publish", p)
	dir := filepath.Join(c.home, "site")
	c.ok("site", "init", dir)
	b, _ := os.ReadFile(filepath.Join(dir, "site.toml"))
	if !strings.Contains(string(b), "types = ['article']") {
		t.Errorf("site.toml:\n%s", b)
	}
	var res struct {
		Pages []struct{ URL string } `json:"pages"`
	}
	json.Unmarshal([]byte(c.ok("site", "build", dir, "--dry-run", "--format", "json")), &res)
	if len(res.Pages) != 2 || res.Pages[0].URL != "/notes/a-note/" || res.Pages[1].URL != "/projects/a-project/" {
		t.Errorf("pages %+v", res.Pages)
	}
}

func TestSiteDomainsCLI(t *testing.T) {
	c := newCLI(t)
	n := id(c.ok("note", "new", "Hello world", "--no-edit"))
	c.ok("note", "publish", n)

	dir := filepath.Join(c.home, "site")
	c.fails(exitUsage, "site", "init", dir, "--domains", "--base-url", "https://example.org/")
	c.ok("site", "init", dir, "--domains", "--page", "about")
	b, err := os.ReadFile(filepath.Join(dir, "site.toml"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	home, about, notes := strings.Index(s, "name = 'home'"), strings.Index(s, "name = 'about'"), strings.Index(s, "name = 'notes'")
	if !strings.Contains(s, "layout = 'domains'") || home < 0 || about < home || notes < about {
		t.Errorf("site.toml:\n%s", s)
	}
	for _, p := range []string{"config.yaml", "sections/home/config.yaml", "sections/about/config.yaml", "sections/notes/config.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Error(err)
		}
	}
	c.ok("site", "build", dir, "--no-hugo")
	for _, p := range []string{"sections/home/content/_index.md", "sections/about/content/_index.md", "sections/notes/content/notes/hello-world/index.md"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Error(err)
		}
	}
}

func TestSiteLayoutCLI(t *testing.T) {
	c := newCLI(t)
	dir := filepath.Join(c.home, "site")
	c.ok("site", "init", dir, "--page", "about")
	os.MkdirAll(filepath.Join(dir, "content", "about"), 0o755)
	os.WriteFile(filepath.Join(dir, "content", "about", "_index.md"), []byte("about me"), 0o644)
	c.fails(exitUsage, "site", "layout", dir, "both")

	out := c.ok("site", "layout", dir, "domains", "--dry-run")
	if !strings.Contains(out, "move  content/about/_index.md -> sections/about/content/_index.md") {
		t.Errorf("dry run:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "sections")); err == nil {
		t.Error("the dry run moved files")
	}
	c.ok("site", "layout", dir, "domains")
	if b, _ := os.ReadFile(filepath.Join(dir, "sections", "about", "content", "_index.md")); string(b) != "about me" {
		t.Errorf("about page after the switch: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "site.toml")); !strings.Contains(string(b), "layout = 'domains'") {
		t.Errorf("site.toml:\n%s", b)
	}
	c.fails(exitError, "site", "layout", dir, "domains") // already

	var plan struct {
		To    string
		Moves []struct{ From, To string }
	}
	if err := json.Unmarshal([]byte(c.ok("site", "layout", dir, "single", "--format", "json")), &plan); err != nil || plan.To != "single" || len(plan.Moves) == 0 {
		t.Errorf("json plan %+v %v", plan, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "content", "about", "_index.md")); string(b) != "about me" {
		t.Errorf("about page back: %q", b)
	}
}

func TestSiteGitHubCLI(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	c := newCLI(t)
	dir := filepath.Join(c.home, "site")
	c.ok("site", "init", dir)
	c.fails(exitError, "site", "push", dir) // not set up
	c.fails(exitUsage, "site", "github", dir, "not a repo")
	c.fails(exitError, "site", "github", dir) // no remote origin to read it from
	out := c.ok("site", "github", dir, "me/garden")
	for _, p := range []string{".github/workflows/site.yml", "deploy/Dockerfile", "deploy/compose.yaml", "deploy/garden-update.timer"} {
		if !strings.Contains(out, p+"\n") {
			t.Errorf("%s not listed:\n%s", p, out)
		}
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Error(err)
		}
	}
	if out := c.ok("site", "github", dir); out != "" {
		t.Errorf("second run wrote:\n%s", out)
	}
}
