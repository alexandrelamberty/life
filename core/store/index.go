package store

import (
	"context"
	"strings"

	"life/core/doc"
	"life/core/ical"
	"life/core/model"
)

// Link kinds in the links table (section 13).
const (
	LinkExplicit = "explicit" // the item's links field
	LinkWiki     = "wikilink" // [[id]] in the body
)

// indexItem rebuilds the derived rows of an item: its links and its search
// entry (section 13: "rebuilt on each write").
func (t *Tx) indexItem(it *model.Item) error {
	if err := t.unindex(it.ID); err != nil {
		return err
	}
	ins := func(dst model.Ref, kind string) error {
		_, err := t.tx.ExecContext(t.ctx, `INSERT OR IGNORE INTO links(src_id, dst_ref, kind) VALUES (?, ?, ?)`,
			it.ID, dst.String(), kind)
		return err
	}
	for _, l := range it.Links {
		if err := ins(l, LinkExplicit); err != nil {
			return err
		}
	}
	for _, l := range doc.WikiLinks(it.Body) {
		if err := ins(l, LinkWiki); err != nil {
			return err
		}
	}
	_, err := t.tx.ExecContext(t.ctx, `INSERT INTO search_fts(ref, kind, title, body, tags) VALUES (?, ?, ?, ?, ?)`,
		it.ID, string(it.Type), it.Title, searchBody(it), strings.Join(it.Tags, " "))
	return err
}

// searchBody is what search reads of an item: its body, and on a
// whiteboard the words written on it (board_text, decision 0108).
func searchBody(it *model.Item) string {
	if s, ok := it.Extra["board_text"].(string); ok && s != "" {
		return it.Body + "\n\n" + s
	}
	return it.Body
}

func (t *Tx) unindex(id string) error {
	if _, err := t.tx.ExecContext(t.ctx, `DELETE FROM links WHERE src_id = ?`, id); err != nil {
		return err
	}
	_, err := t.tx.ExecContext(t.ctx, `DELETE FROM search_fts WHERE ref = ?`, id)
	return err
}

// Reindex rebuilds the links table and the search index from the items and
// DAV objects (`life doctor --reindex`). It is derived data, so it writes no outbox rows.
func (db *DB) Reindex(ctx context.Context) error {
	return db.Update(ctx, func(t *Tx) error {
		if _, err := t.tx.ExecContext(ctx, `DELETE FROM links`); err != nil {
			return err
		}
		if _, err := t.tx.ExecContext(ctx, `DELETE FROM search_fts`); err != nil {
			return err
		}
		items, err := listItems(ctx, t.tx, ItemFilter{Archived: ArchivedInclude})
		if err != nil {
			return err
		}
		for _, it := range items {
			if err := t.indexItem(it); err != nil {
				return err
			}
		}
		objs, err := listDav(ctx, t.tx, `deleted = 0`)
		if err != nil {
			return err
		}
		for _, o := range objs {
			parsed, perr := ical.Parse([]byte(o.Raw), hrefUID(o.Href))
			if perr != nil {
				parsed = nil
			}
			if err := t.indexDav(o, parsed); err != nil {
				return err
			}
		}
		return nil
	})
}

// IndexStats counts live items and DAV objects, search entries and link rows, so `life
// doctor` can spot a stale index.
type IndexStats struct {
	Items, DavObjects, SearchRows, MissingSearch, Links, StaleLinks int
}

// CheckIndex compares the derived tables with the items.
func (db *DB) CheckIndex(ctx context.Context) (IndexStats, error) {
	var s IndexStats
	err := db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM items WHERE deleted = 0),
		(SELECT count(*) FROM dav_objects WHERE deleted = 0),
		(SELECT count(*) FROM search_fts),
		(SELECT count(*) FROM items WHERE deleted = 0 AND id NOT IN (SELECT ref FROM search_fts)) +
		(SELECT count(*) FROM dav_objects WHERE deleted = 0 AND id NOT IN (SELECT ref FROM search_fts)),
		(SELECT count(*) FROM links),
		(SELECT count(*) FROM links WHERE src_id NOT IN (SELECT id FROM items WHERE deleted = 0)
			AND src_id NOT IN (SELECT id FROM dav_objects WHERE deleted = 0))`).
		Scan(&s.Items, &s.DavObjects, &s.SearchRows, &s.MissingSearch, &s.Links, &s.StaleLinks)
	return s, err
}

// Link is a row of the links table seen from one side.
type Link struct {
	Src  string `json:"src"`
	Dst  string `json:"dst"`
	Kind string `json:"kind"`
}

// Outgoing returns the links of an item, ordered by kind then target.
func (db *DB) Outgoing(ctx context.Context, id string) ([]Link, error) {
	return db.links(ctx, `SELECT src_id, dst_ref, kind FROM links WHERE src_id = ? ORDER BY kind, dst_ref`, id)
}

// Backlinks returns the links that point at ref from live items.
func (db *DB) Backlinks(ctx context.Context, ref string) ([]Link, error) {
	return db.links(ctx, `SELECT l.src_id, l.dst_ref, l.kind FROM links l
		WHERE l.dst_ref = ? AND (EXISTS (SELECT 1 FROM items i WHERE i.id = l.src_id AND i.deleted = 0)
			OR EXISTS (SELECT 1 FROM dav_objects d WHERE d.id = l.src_id AND d.deleted = 0))
		ORDER BY l.src_id, l.kind`, ref)
}

func (db *DB) links(ctx context.Context, query, arg string) ([]Link, error) {
	rows, err := db.QueryContext(ctx, query, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Link{}
	for rows.Next() {
		var l Link
		if err := rows.Scan(&l.Src, &l.Dst, &l.Kind); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
