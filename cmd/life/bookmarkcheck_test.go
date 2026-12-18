package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Links are checked and the library's views list what was found; copies of
// one address merge (decision 0119).
func TestBookmarkCheckViewsMerge(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<head><title>ok</title></head>")) })
	mux.HandleFunc("/gone", http.NotFound)
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/new", http.StatusMovedPermanently) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := newCLI(t)
	var added struct {
		ID   string
		Meta map[string]any
	}
	if err := json.Unmarshal([]byte(c.ok("bookmark", "add", srv.URL+"/", "--title", "Home", "--json")), &added); err != nil {
		t.Fatal(err)
	}
	if added.Meta["added_via"] != "cli" {
		t.Errorf("added_via %v", added.Meta)
	}
	c.ok("bookmark", "add", srv.URL+"/gone", "--title", "Gone page")
	c.ok("bookmark", "add", srv.URL+"/old", "--title", "Old page")
	c.ok("bookmark", "add", "javascript:void(0)", "--title", "Bookmarklet")

	_, errOut, code := c.runIn("", "bookmark", "check")
	if code != 0 || !strings.Contains(errOut, "checking 3 address(es)") || !strings.Contains(errOut, "1 ok, 1 moved, 1 gone") {
		t.Fatalf("check: %d %s", code, errOut)
	}
	out := c.ok("bookmark", "check", "--all", "--json")
	var bad []checkJSON
	if err := json.Unmarshal([]byte(out), &bad); err != nil {
		t.Fatal(err)
	}
	if len(bad) != 2 || bad[0].Title != "Gone page" || bad[0].Code != 404 || bad[1].Status != "moved" || bad[1].FinalURL != srv.URL+"/new" {
		t.Errorf("check --all --json: %+v", bad)
	}
	// Nothing due right after.
	if _, errOut, _ := c.runIn("", "bookmark", "check"); !strings.Contains(errOut, "checking 0 address(es)") {
		t.Errorf("second check: %s", errOut)
	}

	if out := c.ok("bookmark", "list", "--view", "broken"); !strings.Contains(out, "Gone page") || strings.Contains(out, "Home") {
		t.Errorf("--view broken:\n%s", out)
	}
	if out := c.ok("bookmark", "list", "--view", "unsorted", "--limit", "1", "--sort", "title"); !strings.Contains(out, "Bookmarklet") || strings.Contains(out, "Gone") {
		t.Errorf("--view unsorted --limit 1:\n%s", out)
	}
	c.fails(2, "bookmark", "list", "--view", "nope")

	// Copies of one address: set a second bookmark's URL to the first's.
	c.ok("bookmark", "add", srv.URL+"/copy", "--title", "Copy")
	c.ok("bookmark", "set", "Copy", "url="+srv.URL)
	if out := c.ok("bookmark", "list", "--view", "duplicates"); !strings.Contains(out, "Home") || !strings.Contains(out, "Copy") {
		t.Fatalf("--view duplicates:\n%s", out)
	}
	c.fails(5, "bookmark", "merge", "Home", "Gone page")
	_, errOut, code = c.runIn("", "bookmark", "merge", "Home", "Copy")
	if code != 0 || !strings.Contains(errOut, "merged 1 bookmark(s) into") {
		t.Fatalf("merge: %d %s", code, errOut)
	}
	if out := c.ok("bookmark", "list", "--view", "duplicates"); strings.Contains(out, "Home") {
		t.Errorf("still duplicates:\n%s", out)
	}
}
