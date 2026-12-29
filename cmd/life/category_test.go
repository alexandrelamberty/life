package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Notes have a category (decision 0041): set, filtered on, listed.
func TestNoteCategory(t *testing.T) {
	c := newCLI(t)
	gitID := strings.TrimSpace(c.ok("note", "new", "Git", "--no-edit"))
	vimID := strings.TrimSpace(c.ok("note", "new", "Vim", "--no-edit"))
	c.ok("note", "new", "Plain", "--no-edit")
	c.ok("note", "set", gitID, "category=software engineering/tools")
	c.ok("note", "set", vimID, "category=Software Engineering")

	if got := c.ok("note", "show", gitID); !strings.Contains(got, "category: software engineering / tools\n") {
		t.Errorf("show:\n%s", got)
	}
	if got := c.ok("note", "list", "--category", "SOFTWARE ENGINEERING", "--format", "plain"); !strings.Contains(got, gitID) ||
		!strings.Contains(got, vimID) || strings.Contains(got, "Plain") {
		t.Errorf("list by category:\n%s", got)
	}
	if got := c.ok("note", "list", "--category", "Software Engineering / Tools", "--format", "plain"); strings.Contains(got, vimID) {
		t.Errorf("lower level matched its parent:\n%s", got)
	}
	var cats []struct {
		Category string `json:"category"`
		Count    int    `json:"count"`
	}
	json.Unmarshal([]byte(c.ok("note", "categories", "--json")), &cats)
	if len(cats) != 2 || cats[0].Category != "Software Engineering" || cats[1].Count != 1 {
		t.Errorf("categories: %+v", cats)
	}
	c.fails(exitInvalid, "note", "set", gitID, "category=a\x01b")
}

// Projects and articles have a category too (decision 0080); each type
// lists its own.
func TestProjectAndArticleCategory(t *testing.T) {
	c := newCLI(t)
	garden := strings.TrimSpace(c.ok("project", "new", "Garden", "--no-edit"))
	shed := strings.TrimSpace(c.ok("project", "new", "Shed", "--no-edit"))
	art := strings.TrimSpace(c.ok("article", "new", "Pruning roses", "--no-edit"))
	note := strings.TrimSpace(c.ok("note", "new", "Soil", "--no-edit"))
	c.ok("project", "set", garden, "category=home/garden")
	c.ok("project", "set", shed, "category=Home")
	c.ok("article", "set", art, "category=Home / Garden")
	c.ok("note", "set", note, "category=Home")

	if got := c.ok("project", "show", garden); !strings.Contains(got, "category: home / garden\n") {
		t.Errorf("show:\n%s", got)
	}
	if got := c.ok("project", "list", "--category", "home / garden", "--format", "plain"); !strings.Contains(got, garden) || strings.Contains(got, shed) {
		t.Errorf("project list by category:\n%s", got)
	}
	if got := c.ok("article", "list", "--category", "HOME", "--format", "plain"); !strings.Contains(got, art) {
		t.Errorf("article list by category:\n%s", got)
	}
	var cats []struct {
		Category string `json:"category"`
		Count    int    `json:"count"`
	}
	json.Unmarshal([]byte(c.ok("project", "categories", "--json")), &cats)
	if len(cats) != 2 || cats[0].Category != "Home" || cats[1].Category != "home / garden" {
		t.Errorf("project categories: %+v", cats)
	}
	if got := c.ok("article", "categories", "--format", "plain"); got != "Home / Garden\t1\n" {
		t.Errorf("article categories: %q", got)
	}
	c.fails(exitInvalid, "article", "set", art, "category=a\x01b")
	c.fails(exitUsage, "idea", "categories")
}

// The category tree and its commands (decision 0081): add makes an empty
// category, mv and rm rewrite the items of one type only.
func TestCategoryTreeCommands(t *testing.T) {
	c := newCLI(t)
	rake := strings.TrimSpace(c.ok("note", "new", "Rake", "--no-edit"))
	saw := strings.TrimSpace(c.ok("note", "new", "Saw", "--no-edit"))
	shed := strings.TrimSpace(c.ok("project", "new", "Shed", "--no-edit"))
	c.ok("note", "set", rake, "category=Home / Garden")
	c.ok("note", "set", saw, "category=Home / Garden / Tools")
	c.ok("project", "set", shed, "category=Home")
	c.ok("note", "categories", "add", "Drafts")

	if got, want := c.ok("note", "categories", "tree", "--format", "plain"),
		"Drafts\t0 (empty)\nHome\t2\n  Garden\t2\n    Tools\t1\n"; got != want {
		t.Errorf("tree:\n%q\nwant\n%q", got, want)
	}
	var res struct {
		From, To string
		Items    int
	}
	json.Unmarshal([]byte(c.ok("note", "categories", "mv", "home", "House", "--json")), &res)
	if res.From != "home" || res.To != "House" || res.Items != 2 {
		t.Errorf("mv: %+v", res)
	}
	if got := c.ok("note", "show", saw); !strings.Contains(got, "category: House / Garden / Tools\n") {
		t.Errorf("show after mv:\n%s", got)
	}
	if got := c.ok("project", "show", shed); !strings.Contains(got, "category: Home\n") {
		t.Errorf("mv changed a project:\n%s", got)
	}
	c.ok("note", "categories", "rm", "House / Garden")
	if got := c.ok("note", "show", saw); !strings.Contains(got, "category: House / Tools\n") {
		t.Errorf("show after rm:\n%s", got)
	}
	c.ok("note", "categories", "rm", "House", "--to", "Drafts")
	c.ok("note", "categories", "rm", "drafts", "--none")
	if got, want := c.ok("note", "categories", "tree", "--format", "plain"), "Tools\t1\n"; got != want {
		t.Errorf("tree after rm:\n%q", got)
	}
	c.fails(exitNotFound, "note", "categories", "rm", "Nowhere")
	c.fails(exitUsage, "note", "categories", "rm", "Tools", "--to", "x", "--none")
	c.fails(exitInvalid, "note", "categories", "mv", "Tools", "Tools / Old")
	c.fails(exitUsage, "note", "categories", "mv", "Tools")
}

func TestImportMarkdown(t *testing.T) {
	c := newCLI(t)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "linux", "fonts"), 0o755)
	os.WriteFile(filepath.Join(dir, "linux", "fonts", "README.md"),
		[]byte("---\ntitle: Linux Fonts\ndescription: | Fonts\ncategory: Linux\ntags: [\"\"]\n---\n# Linux Fonts\n\nfc-list ![g](glyphs.png)\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "linux", "fonts", "loose.pdf"), []byte("%PDF-1.4\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "linux", "fonts", "glyphs.png"), []byte("\x89PNG\r\n\x1a\n0"), 0o644)

	out := c.ok("import", "--markdown", dir, "--dry-run", "--format", "plain")
	if !strings.Contains(out, "add\tlinux/fonts/README.md\tLinux Fonts\tLinux\t1 file(s); frontmatter read leniently") {
		t.Errorf("dry run:\n%s", out)
	}
	if got := c.ok("note", "list", "--format", "plain"); got != "" {
		t.Errorf("dry run wrote:\n%s", got)
	}
	c.ok("import", "--markdown", dir, "--notebook", "kb")
	if got := c.ok("note", "list", "--category", "linux", "--collection", "kb", "--format", "plain"); !strings.Contains(got, "Linux Fonts") {
		t.Errorf("after import:\n%s", got)
	}
	var rep struct {
		Added, Existing int
	}
	json.Unmarshal([]byte(c.ok("import", "--markdown", dir, "--notebook", "kb", "--json")), &rep)
	var dry struct{ Skipped []string }
	json.Unmarshal([]byte(c.ok("import", "--markdown", dir, "--notebook", "kb", "--dry-run", "--json")), &dry)
	if len(dry.Skipped) != 0 { // the note was imported before: its folder is not read again
		t.Errorf("skipped again: %+v", dry)
	}
	if rep.Added != 0 || rep.Existing != 1 {
		t.Errorf("again: %+v", rep)
	}
	c.fails(exitUsage, "import", dir, "--notebook", "kb")
	c.fails(exitUsage, "import", dir, "--type", "project")
	c.fails(exitUsage, "import", "--markdown", dir, "--type", "board")
}

// --type imports the files as another item type (decision 0084).
func TestImportMarkdownType(t *testing.T) {
	c := newCLI(t)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "home", "garden"), 0o755)
	os.MkdirAll(filepath.Join(dir, "work"), 0o755)
	os.WriteFile(filepath.Join(dir, "home", "garden", "shed.md"), []byte("---\nstatus: active\n---\n# Shed\n\nBuild it.\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "work", "plan.md"), []byte("# Plan\n"), 0o644)

	c.ok("import", "--markdown", dir, "--type", "project")
	if got := c.ok("project", "list", "--format", "plain"); !strings.Contains(got, "Shed") || !strings.Contains(got, "active") {
		t.Errorf("projects:\n%s", got)
	}
	dir2 := t.TempDir()
	os.MkdirAll(filepath.Join(dir2, "home", "garden"), 0o755)
	os.MkdirAll(filepath.Join(dir2, "work"), 0o755)
	os.WriteFile(filepath.Join(dir2, "home", "garden", "pond.md"), []byte("# Pond\n"), 0o644)
	os.WriteFile(filepath.Join(dir2, "work", "desk.md"), []byte("# Desk\n"), 0o644)
	c.ok("import", "--markdown", dir2, "--type", "idea")
	if got := c.ok("idea", "list", "--tag", "home/garden", "--format", "plain"); !strings.Contains(got, "Pond") {
		t.Errorf("ideas:\n%s", got)
	}
}
