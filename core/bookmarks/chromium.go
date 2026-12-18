package bookmarks

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"time"
)

// chromiumNode is a node of a Chromium Bookmarks file.
type chromiumNode struct {
	Type         string         `json:"type"` // url or folder
	Name         string         `json:"name"`
	URL          string         `json:"url"`
	DateAdded    string         `json:"date_added"`
	DateModified string         `json:"date_modified"`
	DateLastUsed string         `json:"date_last_used"`
	Children     []chromiumNode `json:"children"`
}

// chromiumRoots maps the roots of a Bookmarks file to their names, in the
// order the browser shows them.
var chromiumRoots = []struct{ key, name string }{
	{"bookmark_bar", RootToolbar}, {"other", RootOther}, {"synced", RootMobile},
}

// ReadChromium reads the Bookmarks file of a Chromium-family browser
// (a JSON tree under "roots").
func ReadChromium(r io.Reader) ([]Bookmark, error) {
	var f struct {
		Roots map[string]json.RawMessage `json:"roots"`
	}
	if err := json.NewDecoder(r).Decode(&f); err != nil {
		return nil, fmt.Errorf("bookmarks: read Chromium bookmarks: %w", err)
	}
	if f.Roots == nil {
		return nil, fmt.Errorf("bookmarks: not a Chromium Bookmarks file (no roots)")
	}
	var out []Bookmark
	for _, root := range chromiumRoots {
		raw, ok := f.Roots[root.key]
		if !ok {
			continue
		}
		var n chromiumNode
		if err := json.Unmarshal(raw, &n); err != nil {
			return nil, fmt.Errorf("bookmarks: read Chromium root %s: %w", root.key, err)
		}
		out = walkChromium(out, n.Children, []string{root.name})
	}
	return out, nil
}

func walkChromium(out []Bookmark, nodes []chromiumNode, folder []string) []Bookmark {
	for _, n := range nodes {
		switch n.Type {
		case "folder":
			out = walkChromium(out, n.Children, append(append([]string(nil), folder...), folderName(n.Name)))
		case "url":
			if skipped(n.URL) {
				continue
			}
			mod := webkit(n.DateModified)
			if mod.IsZero() {
				mod = webkit(n.DateAdded)
			}
			out = append(out, Bookmark{Title: n.Name, URL: n.URL, Folder: folder, Added: webkit(n.DateAdded), Modified: mod})
		}
	}
	return out
}

func webkit(s string) (t time.Time) {
	us, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return t
	}
	return fromWebkit(us)
}
