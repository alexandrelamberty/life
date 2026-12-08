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

func TestImportMarkdown(t *testing.T) {
	c := newCLI(t)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "linux", "fonts"), 0o755)
	os.WriteFile(filepath.Join(dir, "linux", "fonts", "README.md"),
		[]byte("---\ntitle: Linux Fonts\ndescription: | Fonts\ncategory: Linux\ntags: [\"\"]\n---\n# Linux Fonts\n\nfc-list\n"), 0o644)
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
	if rep.Added != 0 || rep.Existing != 1 {
		t.Errorf("again: %+v", rep)
	}
	c.fails(exitUsage, "import", dir, "--notebook", "kb")
}
