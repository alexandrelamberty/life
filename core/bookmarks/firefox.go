package bookmarks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // the pure-Go driver, as everywhere in core (D10)
)

// The GUIDs of Firefox's root folders; their titles are translated, the
// GUIDs are not.
const (
	ffRoot    = "root________"
	ffMenu    = "menu________"
	ffToolbar = "toolbar_____"
	ffOther   = "unfiled_____"
	ffMobile  = "mobile______"
	ffTags    = "tags________"
)

var firefoxRoots = map[string]string{ffToolbar: RootToolbar, ffMenu: RootMenu, ffOther: RootOther, ffMobile: RootMobile}

// firefoxRootOrder is the order the roots are read in, as Firefox shows them.
var firefoxRootOrder = []string{ffToolbar, ffMenu, ffOther, ffMobile}

// ReadFirefox reads the bookmarks of a Firefox profile's places.sqlite. It
// copies the file (and its write-ahead log) to a temporary folder first:
// a running Firefox keeps the file open, and nothing here may touch it.
// Firefox tags become the bookmarks' tags.
func ReadFirefox(ctx context.Context, places string) ([]Bookmark, error) {
	dir, err := os.MkdirTemp("", "life-places-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	cp := filepath.Join(dir, "places.sqlite")
	if err := copyFile(places, cp); err != nil {
		return nil, fmt.Errorf("bookmarks: copy %s: %w", places, err)
	}
	for _, ext := range []string{"-wal", "-shm"} {
		if err := copyFile(places+ext, cp+ext); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("bookmarks: copy %s: %w", places+ext, err)
		}
	}
	db, err := sql.Open("sqlite", "file:"+cp+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return readPlaces(ctx, db)
}

type ffNode struct {
	id, parent       int64
	typ              int // 1 bookmark, 2 folder, 3 separator
	title, guid, url string
	added, modified  int64
	place            int64
	children         []*ffNode
}

// readPlaces reads the bookmark tree from an open places database.
func readPlaces(ctx context.Context, db *sql.DB) ([]Bookmark, error) {
	rows, err := db.QueryContext(ctx, `SELECT b.id, b.type, b.parent, coalesce(b.title, ''), coalesce(b.dateAdded, 0),
		coalesce(b.lastModified, 0), coalesce(b.guid, ''), coalesce(b.fk, 0), coalesce(p.url, '')
		FROM moz_bookmarks b LEFT JOIN moz_places p ON p.id = b.fk
		ORDER BY b.parent, b.position, b.id`)
	if err != nil {
		return nil, fmt.Errorf("bookmarks: not a Firefox places database: %w", err)
	}
	defer rows.Close()
	byID := map[int64]*ffNode{}
	var all []*ffNode
	for rows.Next() {
		n := &ffNode{}
		if err := rows.Scan(&n.id, &n.typ, &n.parent, &n.title, &n.added, &n.modified, &n.guid, &n.place, &n.url); err != nil {
			return nil, err
		}
		byID[n.id] = n
		all = append(all, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	roots := map[string]*ffNode{}
	for _, n := range all {
		if p := byID[n.parent]; p != nil && p != n {
			p.children = append(p.children, n)
		}
		if n.guid != "" {
			roots[n.guid] = n
		}
	}
	// Tags: each folder under the tags root is a tag; its children point at
	// the places that have it.
	tags := map[int64][]string{}
	if tr := roots[ffTags]; tr != nil {
		for _, tag := range tr.children {
			for _, c := range tag.children {
				if c.place != 0 && tag.title != "" {
					tags[c.place] = append(tags[c.place], tag.title)
				}
			}
		}
	}
	var out []Bookmark
	var walk func(n *ffNode, folder []string)
	walk = func(n *ffNode, folder []string) {
		for _, c := range n.children {
			switch c.typ {
			case 2:
				walk(c, append(append([]string(nil), folder...), folderName(c.title)))
			case 1:
				if skipped(c.url) {
					continue
				}
				title := c.title
				out = append(out, Bookmark{Title: title, URL: c.url, Folder: folder, Tags: tags[c.place],
					Added: fromMicros(c.added), Modified: fromMicros(c.modified)})
			}
		}
	}
	if roots[ffRoot] == nil && roots[ffToolbar] == nil {
		return nil, fmt.Errorf("bookmarks: no bookmark roots in this places database")
	}
	for _, g := range firefoxRootOrder {
		if r := roots[g]; r != nil {
			walk(r, []string{firefoxRoots[g]})
		}
	}
	return out, nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
