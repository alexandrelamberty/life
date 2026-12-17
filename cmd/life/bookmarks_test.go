package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const chromiumBookmarks = `{"roots": {
  "bookmark_bar": {"type": "folder", "name": "Bookmarks bar", "children": [
    {"type": "url", "name": "Go", "url": "https://go.dev/", "date_added": "13379000000000000"},
    {"type": "folder", "name": "Dev", "children": [{"type": "url", "name": "Delve", "url": "https://github.com/go-delve/delve"}]}
  ]},
  "other": {"type": "folder", "name": "Other bookmarks", "children": [{"type": "url", "name": "LWN", "url": "https://lwn.net/"}]},
  "synced": {"type": "folder", "name": "Mobile bookmarks", "children": []}
}}`

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Bookmarks come in from a browser profile or a file, once per URL, and go
// out as an HTML file (decision 0113).
func TestBookmarkImportExport(t *testing.T) {
	c := newCLI(t)
	dir := filepath.Join(c.home, ".config", "chromium")
	if runtime.GOOS == "windows" {
		dir = filepath.Join(c.vars["LOCALAPPDATA"], "Chromium", "User Data")
	}
	writeFile(t, filepath.Join(dir, "Local State"), `{"profile": {"info_cache": {"Default": {"name": "Me"}}}}`)
	writeFile(t, filepath.Join(dir, "Default", "Bookmarks"), chromiumBookmarks)

	var profiles []struct {
		Browser   struct{ ID string }
		Name      string
		Bookmarks *int
	}
	if err := json.Unmarshal([]byte(c.ok("bookmark", "browsers", "--json")), &profiles); err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 1 || profiles[0].Browser.ID != "chromium" || profiles[0].Name != "Me" ||
		profiles[0].Bookmarks == nil || *profiles[0].Bookmarks != 3 {
		t.Fatalf("browsers %+v", profiles)
	}

	_, errOut, code := c.runIn("", "bookmark", "import", "chromium", "--dry-run")
	if code != 0 || !strings.Contains(errOut, "would import 3 bookmark(s) from Chromium (Me) into bookmarks") {
		t.Fatalf("dry run: %d %s", code, errOut)
	}
	if out := c.ok("bookmark", "list"); strings.Contains(out, "Go") {
		t.Fatalf("dry run wrote:\n%s", out)
	}
	_, errOut, _ = c.runIn("", "bookmark", "import", "chromium")
	if !strings.Contains(errOut, "imported 3 bookmark(s)") {
		t.Fatalf("import: %s", errOut)
	}
	tree := c.ok("bookmark", "categories", "tree")
	for _, want := range []string{"Toolbar", "Dev", "Other"} {
		if !strings.Contains(tree, want) {
			t.Errorf("tree lacks %s:\n%s", want, tree)
		}
	}
	_, errOut, _ = c.runIn("", "bookmark", "import", "chromium")
	if !strings.Contains(errOut, "imported 0 bookmark(s)") || !strings.Contains(errOut, "3 saved already") {
		t.Errorf("second import: %s", errOut)
	}

	html := filepath.Join(c.home, "export.html")
	writeFile(t, html, `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<DL><p>
<DT><H3 PERSONAL_TOOLBAR_FOLDER="true">Bookmarks Toolbar</H3>
<DL><p><DT><A HREF="http://www.go.dev">Go again</A><DT><A HREF="https://pkg.go.dev/" TAGS="go">pkg</A></DL><p>
<DT><A HREF="go.dev/relative">Bad</A>
</DL>`)
	out, errOut, code := c.runIn("", "bookmark", "import", html, "--notebook", "links")
	if code != 0 || !strings.Contains(errOut, "imported 1 bookmark(s)") || !strings.Contains(errOut, "1 saved already, 0 duplicate(s), 1 failed") ||
		!strings.Contains(out, "failed") {
		t.Errorf("html import: %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(c.ok("bookmark", "list", "--collection", "links"), "pkg") {
		t.Error("--notebook")
	}
	c.fails(exitUsage, "bookmark", "import", "nosuch-browser")
	c.fails(exitUsage, "bookmark", "import", html, "--profile", "x")
	c.fails(exitNotFound, "bookmark", "import", "chromium", "--profile", "Work")
	c.fails(exitNotFound, "bookmark", "import", "vivaldi")

	file := filepath.Join(c.home, "out.html")
	c.ok("bookmark", "export", file)
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`PERSONAL_TOOLBAR_FOLDER="true"`, `UNFILED_BOOKMARKS_FOLDER="true"`, `HREF="https://go.dev/"`,
		`<H3>Dev</H3>`, `TAGS="go"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("export lacks %s:\n%s", want, b)
		}
	}
	if !strings.Contains(c.ok("bookmark", "export"), "lwn.net") {
		t.Error("export to stdout")
	}
}
