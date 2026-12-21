package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"life/core/model"
)

const itemCols = `id, collection_id, type, title, tags, links, pinned, archived, meta, extra, body,
	schema_ver, created, updated, rev, deleted`

func scanItem(row interface{ Scan(...any) error }) (*model.Item, error) {
	var it model.Item
	var tags, links, meta, extra string
	if err := row.Scan(&it.ID, &it.CollectionID, &it.Type, &it.Title, &tags, &links, &it.Pinned, &it.Archived,
		&meta, &extra, &it.Body, &it.SchemaVer, &it.Created, &it.Updated, &it.Rev, &it.Deleted); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(tags), &it.Tags); err != nil {
		return nil, fmt.Errorf("store: item %s tags: %w", it.ID, err)
	}
	if err := json.Unmarshal([]byte(links), &it.Links); err != nil {
		return nil, fmt.Errorf("store: item %s links: %w", it.ID, err)
	}
	m, err := model.DecodeMeta(it.Type, []byte(meta))
	if err != nil {
		return nil, fmt.Errorf("store: item %s: %w", it.ID, err)
	}
	it.Meta = m
	dec := json.NewDecoder(bytes.NewReader([]byte(extra)))
	dec.UseNumber() // exact numbers (see model.Item.UnmarshalJSON)
	if err := dec.Decode(&it.Extra); err != nil {
		return nil, fmt.Errorf("store: item %s extra: %w", it.ID, err)
	}
	if it.Extra == nil {
		it.Extra = map[string]any{}
	}
	if it.Tags == nil {
		it.Tags = []string{}
	}
	if it.Links == nil {
		it.Links = []model.Ref{}
	}
	return &it, nil
}

// StatusClause is the SQL condition for items in state status, its columns
// prefixed with p ("i." or ""): an idea's or project's status, a bookmark's
// read_status, or a website item's draft, scheduled or published
// (decision 0127). A website item's status is read as a draft when its
// meta has none (schema 1), and a published one with a date after today is
// scheduled, not published. today "" is today on this computer.
func StatusClause(p, status string, today model.Date) (string, []any) {
	if today == "" {
		today = model.DateOf(time.Now())
	}
	webTypes := strings.Repeat("?,", len(model.WebTypes)-1) + "?"
	var args []any
	for _, t := range model.WebTypes {
		args = append(args, t)
	}
	web := p + "type IN (" + webTypes + ")"
	pub := `coalesce(json_extract(` + p + `meta, '$.published'), '')`
	switch status {
	case string(model.WebDraft):
		return web + ` AND coalesce(nullif(json_extract(` + p + `meta, '$.status'), ''), 'draft') = 'draft'`, args
	case "scheduled":
		return web + ` AND json_extract(` + p + `meta, '$.status') = 'published' AND ` + pub + ` > ?`, append(args, today)
	case string(model.WebPublished):
		return web + ` AND json_extract(` + p + `meta, '$.status') = 'published' AND ` + pub + ` <= ?`, append(args, today)
	}
	return `NOT ` + web + ` AND coalesce(json_extract(` + p + `meta, '$.status'), json_extract(` + p + `meta, '$.read_status')) = ?`,
		append(args, status)
}

func getItem(ctx context.Context, q querier, id string) (*model.Item, error) {
	it, err := scanItem(q.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE id = ? AND deleted = 0`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return it, err
}

// Item returns a live item.
func (db *DB) Item(ctx context.Context, id string) (*model.Item, error) { return getItem(ctx, db, id) }

// Item returns a live item inside the transaction.
func (t *Tx) Item(id string) (*model.Item, error) { return getItem(t.ctx, t.q(), id) }

// Archived selects archived items in a list.
type Archived int

const (
	ArchivedExclude Archived = iota // default lists hide archived items
	ArchivedOnly
	ArchivedInclude
)

// ItemFilter selects items. Zero values mean "any".
type ItemFilter struct {
	Type     model.ItemType
	NotTypes []model.ItemType // leave these types out (an "all items" list without bookmarks and feeds, decision 0114)
	Tags     []string         // every tag must match; a tag also matches its children (dev matches dev/go)
	Status   string           // idea/project status, website status (draft, scheduled, published), bookmark read_status
	// Today is the day a website status is read on (scheduled = a publish
	// date after it); "" = today on this computer.
	Today        model.Date
	Category     string // a category; also matches its lower levels, case ignored (decisions 0041, 0080)
	NoCategory   bool   // only items without a category (a saved filter, decision 0099)
	CollectionID string
	Archived     Archived
	IDPrefix     string // upper-cased before matching
	TitleLike    string // case-insensitive substring of the title (or memo first line)
	// Text keeps items whose title or body holds every word of it, case
	// ignored (ASCII letters; the list's filter field, decision 0107); on a
	// whiteboard, also the words written on it (board_text, decision 0108).
	Text        string
	Pinned      bool   // only pinned items
	PinnedFirst bool   // pinned items before the others, each part in Sort's order (decision 0061)
	Boards      Boards // whiteboards (notes with board: true, decision 0089): all, only, or none
	DueBy       string // a YYYY-MM-DD date: only items with a meta due date on or before it (reminders, decision 0091)
	// UpdatedFrom and UpdatedBefore keep items changed in [from, before);
	// a zero time leaves that side open (a period of a saved filter,
	// decision 0099).
	UpdatedFrom   time.Time
	UpdatedBefore time.Time
	// CreatedFrom and CreatedBefore keep items created in [from, before)
	// (the journal's "This day", decision 0101).
	CreatedFrom   time.Time
	CreatedBefore time.Time
	Sort          string // one of ItemSorts; "" = "updated"
	Limit         int

	withDeleted bool // include tombstones (internal: moving a notebook's items)
}

// Boards selects whiteboards in an item list (decision 0089): notes whose
// extra holds board: true.
type Boards int

const (
	BoardsInclude Boards = iota // boards and other items alike
	BoardsOnly                  // only whiteboards
	BoardsExclude               // no whiteboards
)

// ItemSorts are the orders of an item list (ItemFilter.Sort), the default
// first: updated and created newest first, title A to Z (a memo by its
// first line), and each the other way round with -asc or -desc.
var ItemSorts = []string{"updated", "updated-asc", "created", "created-asc", "title", "title-desc"}

var itemOrders = map[string]string{
	"":            "updated DESC, id",
	"updated":     "updated DESC, id",
	"updated-asc": "updated, id",
	"created":     "created DESC, id",
	"created-asc": "created, id",
	"title":       "lower(CASE WHEN title != '' THEN title ELSE body END), id",
	"title-desc":  "lower(CASE WHEN title != '' THEN title ELSE body END) DESC, id",
}

// ValidItemSort checks a sort order ("" is the default).
func ValidItemSort(s string) error {
	if _, ok := itemOrders[s]; !ok {
		return &model.ValidationError{Field: "sort", Msg: fmt.Sprintf("%q: want %s", s, strings.Join(ItemSorts, ", "))}
	}
	return nil
}

// Items lists live items.
func (db *DB) Items(ctx context.Context, f ItemFilter) ([]*model.Item, error) {
	return listItems(ctx, db, f)
}

// Items lists live items inside the transaction.
func (t *Tx) Items(f ItemFilter) ([]*model.Item, error) { return listItems(t.ctx, t.q(), f) }

func listItems(ctx context.Context, q querier, f ItemFilter) ([]*model.Item, error) {
	where, args := itemWhere(f)
	if err := ValidItemSort(f.Sort); err != nil {
		return nil, err
	}
	order := itemOrders[f.Sort]
	if f.PinnedFirst {
		order = "pinned DESC, " + order
	}
	query := `SELECT ` + itemCols + ` FROM items WHERE ` + strings.Join(where, " AND ") + ` ORDER BY ` + order
	if f.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", f.Limit)
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// CountItems is how many live items f selects; its Sort and Limit are
// ignored.
func (db *DB) CountItems(ctx context.Context, f ItemFilter) (int, error) {
	where, args := itemWhere(f)
	var n int
	err := db.QueryRowContext(ctx, `SELECT count(*) FROM items WHERE `+strings.Join(where, " AND "), args...).Scan(&n)
	return n, err
}

// ItemCounts are the sizes of the menu's lists (decision 0099): live,
// unarchived items by type, whiteboards apart from the other notes, and by
// notebook.
type ItemCounts struct {
	Total        int
	ByType       map[model.ItemType]int // notes without the whiteboards
	Boards       int
	ByCollection map[string]int // by notebook ID, whiteboards included
}

// ItemCounts counts the live, unarchived items in one query.
func (db *DB) ItemCounts(ctx context.Context) (*ItemCounts, error) {
	rows, err := db.QueryContext(ctx, `SELECT type, json_extract(extra, '$.board') IS 1, collection_id, count(*)
		FROM items WHERE deleted = 0 AND archived = 0 GROUP BY 1, 2, 3`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	c := &ItemCounts{ByType: map[model.ItemType]int{}, ByCollection: map[string]int{}}
	for rows.Next() {
		var typ model.ItemType
		var board bool
		var coll string
		var n int
		if err := rows.Scan(&typ, &board, &coll, &n); err != nil {
			return nil, err
		}
		c.Total += n
		c.ByCollection[coll] += n
		if board {
			c.Boards += n
		} else {
			c.ByType[typ] += n
		}
	}
	return c, rows.Err()
}

// itemWhere is the WHERE clause of f, its conditions joined by AND.
func itemWhere(f ItemFilter) ([]string, []any) {
	where := []string{"deleted = 0"}
	if f.withDeleted {
		where = where[:0]
	}
	var args []any
	if f.Type != "" {
		where = append(where, "type = ?")
		args = append(args, f.Type)
	}
	for _, t := range f.NotTypes {
		where = append(where, "type <> ?")
		args = append(args, t)
	}
	for _, t := range f.Tags {
		where = append(where, `EXISTS (SELECT 1 FROM json_each(items.tags) WHERE value = ? OR substr(value, 1, ?) = ?)`)
		args = append(args, t, len(t)+1, t+"/")
	}
	if f.Status != "" {
		w, a := StatusClause("", f.Status, f.Today)
		where = append(where, w)
		args = append(args, a...)
	}
	if c := strings.ToLower(model.NormalizeCategory(f.Category)); c != "" {
		where = append(where, `(lower(json_extract(meta, '$.category')) = ? OR substr(lower(json_extract(meta, '$.category')), 1, ?) = ?)`)
		args = append(args, c, len(c)+3, c+" / ")
	}
	if f.NoCategory {
		where = append(where, `coalesce(json_extract(meta, '$.category'), '') = ''`)
	}
	if !f.UpdatedFrom.IsZero() {
		where = append(where, "updated >= ?")
		args = append(args, model.FormatTime(f.UpdatedFrom))
	}
	if !f.UpdatedBefore.IsZero() {
		where = append(where, "updated < ?")
		args = append(args, model.FormatTime(f.UpdatedBefore))
	}
	if !f.CreatedFrom.IsZero() {
		where = append(where, "created >= ?")
		args = append(args, model.FormatTime(f.CreatedFrom))
	}
	if !f.CreatedBefore.IsZero() {
		where = append(where, "created < ?")
		args = append(args, model.FormatTime(f.CreatedBefore))
	}
	if f.CollectionID != "" {
		where = append(where, "collection_id = ?")
		args = append(args, f.CollectionID)
	}
	switch f.Archived {
	case ArchivedExclude:
		where = append(where, "archived = 0")
	case ArchivedOnly:
		where = append(where, "archived = 1")
	}
	if f.IDPrefix != "" {
		where = append(where, "substr(id, 1, ?) = ?")
		args = append(args, len(f.IDPrefix), strings.ToUpper(f.IDPrefix))
	}
	for _, w := range strings.Fields(f.Text) {
		// A whiteboard's words count as its text (decision 0108), and a
		// link's URL (articles, bookmarks, feeds; decision 0114).
		where = append(where, `(instr(lower(title), lower(?)) > 0 OR instr(lower(body), lower(?)) > 0
			OR instr(lower(coalesce(json_extract(extra, '$.board_text'), '')), lower(?)) > 0
			OR instr(lower(coalesce(json_extract(meta, '$.url'), '')), lower(?)) > 0)`)
		args = append(args, w, w, w, w)
	}
	if f.TitleLike != "" {
		// instr on lower() is a plain substring test: no LIKE wildcards to escape.
		where = append(where, `instr(lower(CASE WHEN title != '' THEN title ELSE body END), lower(?)) > 0`)
		args = append(args, f.TitleLike)
	}
	if f.Pinned {
		where = append(where, "pinned = 1")
	}
	if f.DueBy != "" {
		where = append(where, "coalesce(json_extract(meta, '$.due'), '') != '' AND json_extract(meta, '$.due') <= ?")
		args = append(args, f.DueBy)
	}
	switch f.Boards {
	case BoardsOnly:
		where = append(where, "json_extract(extra, '$.board') IS 1")
	case BoardsExclude:
		where = append(where, "json_extract(extra, '$.board') IS NOT 1")
	}
	if len(where) == 0 {
		where = append(where, "1")
	}
	return where, args
}

// PutItem validates and inserts or replaces an item, then logs it (outbox
// row on a client; changes row and new rev on the server) and rebuilds its
// links and search entry, all in this transaction. The caller sets Updated;
// on a client the item keeps its Rev, the base the change was made on.
func (t *Tx) PutItem(it *model.Item) error {
	if err := it.Validate(); err != nil {
		return err
	}
	c, err := t.Collection(it.CollectionID)
	if errors.Is(err, ErrNotFound) || (err == nil && c.Kind != model.KindNotebook) {
		return &model.ValidationError{Field: "collection", Msg: fmt.Sprintf("%s is not a notebook", it.CollectionID)}
	}
	if err != nil {
		return err
	}
	if it.Extra == nil {
		it.Extra = map[string]any{}
	}
	it.Deleted = false
	if t.role == RoleServer {
		if it.Rev, err = t.logChange(model.EntityItem, it.ID, it.CollectionID, model.OpPut); err != nil {
			return err
		}
	}
	if err := t.writeItem(it); err != nil {
		return err
	}
	if t.role == RoleServer {
		return nil
	}
	return t.enqueue(model.EntityItem, it.ID, model.OpPut, it.Rev, it)
}

// writeItem upserts the row as given (tombstones included) and keeps the
// derived tables current. It writes no log row.
func (t *Tx) writeItem(it *model.Item) error {
	tags, err := jsonText(it.Tags)
	if err != nil {
		return err
	}
	if it.Tags == nil {
		tags = "[]"
	}
	links, err := jsonText(it.Links)
	if err != nil {
		return err
	}
	if it.Links == nil {
		links = "[]"
	}
	meta, err := jsonText(it.Meta)
	if err != nil {
		return err
	}
	extra := "{}"
	if len(it.Extra) > 0 {
		if extra, err = jsonText(it.Extra); err != nil {
			return err
		}
	}
	err = t.exec(`INSERT INTO items(id, collection_id, type, title, tags, links, pinned, archived,
			meta, extra, body, schema_ver, created, updated, rev, deleted)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET collection_id = excluded.collection_id, type = excluded.type,
			title = excluded.title, tags = excluded.tags, links = excluded.links, pinned = excluded.pinned,
			archived = excluded.archived, meta = excluded.meta, extra = excluded.extra, body = excluded.body,
			schema_ver = excluded.schema_ver, created = excluded.created, updated = excluded.updated,
			rev = excluded.rev, deleted = excluded.deleted`,
		it.ID, it.CollectionID, it.Type, it.Title, tags, links, it.Pinned, it.Archived,
		meta, extra, it.Body, it.SchemaVer, it.Created, it.Updated, it.Rev, it.Deleted)
	if err != nil {
		return err
	}
	if it.Deleted {
		return t.unindex(it.ID)
	}
	return t.indexItem(it)
}

// DeleteItem soft-deletes an item (a tombstone, section 6): the row stays with
// deleted = 1, its links and search entry are removed, and the delete is
// logged. On the server the tombstone gets a new rev.
func (t *Tx) DeleteItem(id string, at model.Timestamp) error {
	it, err := t.Item(id)
	if err != nil {
		return err
	}
	it.Deleted, it.Updated = true, at
	if t.role == RoleServer {
		if it.Rev, err = t.logChange(model.EntityItem, id, it.CollectionID, model.OpDelete); err != nil {
			return err
		}
	}
	if err := t.exec(`UPDATE items SET deleted = 1, updated = ?, rev = ? WHERE id = ?`, at, it.Rev, id); err != nil {
		return err
	}
	if err := t.unindex(id); err != nil {
		return err
	}
	if t.role == RoleServer {
		return nil
	}
	return t.enqueue(model.EntityItem, id, model.OpDelete, it.Rev, it)
}

// ItemAny returns an item by ID, tombstones included.
func (t *Tx) ItemAny(id string) (*model.Item, error) { return getItemAny(t.ctx, t.q(), id) }

// ItemAny returns an item by ID, tombstones included.
func (db *DB) ItemAny(ctx context.Context, id string) (*model.Item, error) {
	return getItemAny(ctx, db, id)
}

func getItemAny(ctx context.Context, q querier, id string) (*model.Item, error) {
	it, err := scanItem(q.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return it, err
}

// TagCount is a tag and the number of live items that carry it.
type TagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

// Tags returns every tag on live items (archived included) with its count,
// sorted by tag.
func (db *DB) Tags(ctx context.Context) ([]TagCount, error) {
	rows, err := db.QueryContext(ctx, `SELECT j.value, count(*) FROM items, json_each(items.tags) AS j
		WHERE items.deleted = 0 GROUP BY j.value ORDER BY j.value`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TagCount{}
	for rows.Next() {
		var tc TagCount
		if err := rows.Scan(&tc.Tag, &tc.Count); err != nil {
			return nil, err
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}

// CategoryCount is a category and the number of live items in it.
type CategoryCount struct {
	Category string `json:"category"`
	Count    int    `json:"count"`
}

// Categories returns the categories of live items of the types given
// (archived included) with their counts, sorted case-insensitively; no type
// means every type that has categories (decisions 0041, 0080).
func (db *DB) Categories(ctx context.Context, types ...model.ItemType) ([]CategoryCount, error) {
	if len(types) == 0 {
		types = model.CategorizedTypes
	}
	ph := strings.TrimSuffix(strings.Repeat("?, ", len(types)), ", ")
	args := make([]any, 0, len(types))
	for _, t := range types {
		args = append(args, string(t))
	}
	rows, err := db.QueryContext(ctx, `SELECT json_extract(meta, '$.category') AS c, count(*) FROM items
		WHERE deleted = 0 AND type IN (`+ph+`) AND coalesce(c, '') != '' GROUP BY c ORDER BY lower(c), c`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CategoryCount{}
	for rows.Next() {
		var cc CategoryCount
		if err := rows.Scan(&cc.Category, &cc.Count); err != nil {
			return nil, err
		}
		out = append(out, cc)
	}
	return out, rows.Err()
}

// ItemsByExtra maps the values of the extra frontmatter key on live items
// to the items' IDs: how an import finds what it imported before.
func (db *DB) ItemsByExtra(ctx context.Context, key string) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT json_extract(extra, '$.' || json_quote(?)), id FROM items
		WHERE deleted = 0 AND json_type(extra, '$.' || json_quote(?)) = 'text'`, key, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var v, id string
		if err := rows.Scan(&v, &id); err != nil {
			return nil, err
		}
		out[v] = id
	}
	return out, rows.Err()
}
