// Package search runs local full-text search over the SQLite FTS5 index
// (section 13). It works offline on every client.
package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"life/core/model"
	"life/core/store"
)

// Query is a parsed search: free text for FTS plus filters that become SQL
// conditions.
type Query struct {
	Terms      []Term
	Types      []model.ItemType
	Kinds      []string // event, task, journal, contact (type: filter)
	Tags       []string // each must match; a tag matches its children too
	Status     string
	Archived   store.Archived // default: archived items are hidden
	Pinned     bool
	Before     model.Date // created before this date (exclusive)
	After      model.Date // created on or after this date
	Collection string     // notebook slug
	Limit      int
}

// Term is one free-text term: a word, a "phrase", or a prefix (proj*).
type Term struct {
	Text   string
	Phrase bool
	Prefix bool
}

// Parse reads the query syntax of section 13: free text plus the filters
// type: tag: status: is:archived is:pinned before: after: in:. Words in
// double quotes form a phrase; a trailing * makes a prefix query. Unknown
// `word:value` tokens are searched as text.
func Parse(s string) (Query, error) {
	var q Query
	for _, tok := range tokenize(s) {
		if tok.quoted {
			q.Terms = append(q.Terms, Term{Text: tok.text, Phrase: true})
			continue
		}
		key, val, ok := strings.Cut(tok.text, ":")
		if ok && val != "" {
			handled, err := q.filter(strings.ToLower(key), val)
			if err != nil {
				return Query{}, err
			}
			if handled {
				continue
			}
		}
		t := Term{Text: tok.text}
		if strings.HasSuffix(t.Text, "*") {
			t.Text, t.Prefix = strings.TrimRight(t.Text, "*"), true
		}
		if t.Text != "" {
			q.Terms = append(q.Terms, t)
		}
	}
	return q, nil
}

func (q *Query) filter(key, val string) (bool, error) {
	switch key {
	case "type":
		if err := q.AddType(val); err != nil {
			return true, err
		}
	case "tag":
		q.Tags = append(q.Tags, model.NormalizeTag(val))
	case "status":
		q.Status = strings.ToLower(val)
	case "is":
		switch strings.ToLower(val) {
		case "archived":
			q.Archived = store.ArchivedOnly
		case "pinned":
			q.Pinned = true
		default:
			return true, &model.ValidationError{Field: "is", Msg: fmt.Sprintf("%q: want archived or pinned", val)}
		}
	case "before", "after":
		d := model.Date(val)
		if err := d.Validate(); err != nil || d == "" {
			return true, &model.ValidationError{Field: key, Msg: fmt.Sprintf("%q: want YYYY-MM-DD", val)}
		}
		if key == "before" {
			q.Before = d
		} else {
			q.After = d
		}
	case "in":
		q.Collection = val
	default:
		return false, nil
	}
	return true, nil
}

// DavKinds are the type: values of events, tasks, journal entries and
// contacts.
var DavKinds = []string{"event", "task", "journal", "contact"}

// AddType adds a type: filter: an item type or a DAV kind.
func (q *Query) AddType(val string) error {
	v := strings.ToLower(val)
	for _, k := range DavKinds {
		if v == k {
			q.Kinds = append(q.Kinds, k)
			return nil
		}
	}
	t, err := model.ParseItemType(v)
	if err != nil {
		return &model.ValidationError{Field: "type", Msg: fmt.Sprintf("%q: want an item type or %s", val, strings.Join(DavKinds, ", "))}
	}
	q.Types = append(q.Types, t)
	return nil
}

// itemsOnly reports whether a filter only items have is set.
func (q Query) itemsOnly() bool {
	return q.Status != "" || q.Archived != store.ArchivedExclude || q.Pinned || q.Collection != ""
}

type token struct {
	text   string
	quoted bool
}

func tokenize(s string) []token {
	var out []token
	var cur strings.Builder
	inQuote := false
	flush := func(quoted bool) {
		if cur.Len() > 0 || quoted {
			if t := strings.TrimSpace(cur.String()); t != "" {
				out = append(out, token{t, quoted})
			}
		}
		cur.Reset()
	}
	for _, r := range s {
		switch {
		case r == '"':
			flush(inQuote)
			inQuote = !inQuote
		case unicode.IsSpace(r) && !inQuote:
			flush(false)
		default:
			cur.WriteRune(r)
		}
	}
	flush(inQuote)
	return out
}

// ftsExpr builds an FTS5 MATCH expression in which every term is a quoted
// string, so user input never reaches FTS5 syntax (column filters, NEAR,
// AND/OR/NOT).
func (q Query) ftsExpr() string {
	parts := make([]string, 0, len(q.Terms))
	for _, t := range q.Terms {
		p := `"` + strings.ReplaceAll(t.Text, `"`, `""`) + `"`
		if t.Prefix {
			p += "*"
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, " ")
}

// Result is one search hit.
type Result struct {
	Ref     string          `json:"ref"`
	Kind    string          `json:"kind"` // item type, or event, task, journal, contact
	Title   string          `json:"title"`
	Snippet string          `json:"snippet,omitempty"`
	Tags    []string        `json:"tags"`
	Updated model.Timestamp `json:"updated"`
}

// Column weights for bm25: ref, kind, title, body, tags. Title matches rank
// highest (section 13).
const bm25 = `bm25(search_fts, 0, 0, 10.0, 1.0, 4.0)`

// Run executes q over items and, unless a filter only items have is used,
// events, tasks, journal entries and contacts (their categories are their
// tags). Results are ranked by bm25 with a small boost for recent updates; a
// query with no text lists matches newest first.
func Run(ctx context.Context, db *store.DB, q Query) ([]Result, error) {
	withItems := len(q.Types) > 0 || len(q.Kinds) == 0
	withDav := (len(q.Kinds) > 0 || len(q.Types) == 0) && (!q.itemsOnly() || len(q.Kinds) > 0)
	if len(q.Kinds) > 0 && q.itemsOnly() {
		return nil, &model.ValidationError{Field: "type", Msg: "status:, is: and in: apply to items only"}
	}
	var parts []string
	var args []any
	text := len(q.Terms) > 0
	now := model.FormatTime(time.Now())
	if withItems {
		part, a, err := q.itemPart(ctx, db, text, now)
		if err != nil {
			return nil, err
		}
		parts, args = append(parts, part), append(args, a...)
	}
	if withDav {
		part, a := q.davPart(text, now)
		parts, args = append(parts, part), append(args, a...)
	}
	query := strings.Join(parts, " UNION ALL ")
	if text {
		query += " ORDER BY score, id"
	} else {
		query += " ORDER BY updated DESC, id"
	}
	if q.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", q.Limit)
	}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer rows.Close()
	out := []Result{}
	for rows.Next() {
		var r Result
		var title, body, tags string
		var score float64
		if err := rows.Scan(&r.Ref, &r.Kind, &title, &body, &r.Snippet, &tags, &r.Updated, &score); err != nil {
			return nil, err
		}
		r.Title = (&model.Item{Title: title, Body: body}).DisplayTitle()
		r.Tags = splitTags(tags)
		out = append(out, r)
	}
	return out, rows.Err()
}

// Recency boost: up to 20% for an object updated now, fading over months.
func rank(updated string) string {
	return bm25 + ` * (1.0 + 0.2 / (1.0 + (julianday(?) - julianday(` + updated + `)) / 30.0))`
}

func (q Query) itemPart(ctx context.Context, db *store.DB, text bool, now string) (string, []any, error) {
	var where []string
	var args []any
	if len(q.Types) > 0 {
		where = append(where, "i.type IN ("+strings.Repeat("?,", len(q.Types)-1)+"?)")
		for _, t := range q.Types {
			args = append(args, t)
		}
	}
	for _, t := range q.Tags {
		where = append(where, `EXISTS (SELECT 1 FROM json_each(i.tags) WHERE value = ? OR substr(value, 1, ?) = ?)`)
		args = append(args, t, len(t)+1, t+"/")
	}
	if q.Status != "" {
		where = append(where, `coalesce(json_extract(i.meta, '$.status'), json_extract(i.meta, '$.read_status')) = ?`)
		args = append(args, q.Status)
	}
	switch q.Archived {
	case store.ArchivedExclude:
		where = append(where, "i.archived = 0")
	case store.ArchivedOnly:
		where = append(where, "i.archived = 1")
	}
	if q.Pinned {
		where = append(where, "i.pinned = 1")
	}
	if q.Before != "" {
		where = append(where, "i.created < ?")
		args = append(args, string(q.Before))
	}
	if q.After != "" {
		where = append(where, "i.created >= ?")
		args = append(args, string(q.After))
	}
	if q.Collection != "" {
		c, err := db.CollectionBySlug(ctx, model.KindNotebook, q.Collection)
		if errors.Is(err, store.ErrNotFound) {
			return "", nil, &model.ValidationError{Field: "in", Msg: fmt.Sprintf("no notebook %q", q.Collection)}
		}
		if err != nil {
			return "", nil, err
		}
		where = append(where, "i.collection_id = ?")
		args = append(args, c.ID)
	}
	where = append(where, "i.deleted = 0")
	if !text {
		return `SELECT i.id AS id, i.type AS kind, i.title, i.body, '', i.tags, i.updated AS updated, 0.0 AS score
			FROM items i WHERE ` + strings.Join(where, " AND "), args, nil
	}
	return `SELECT i.id AS id, i.type AS kind, i.title, i.body, snippet(search_fts, -1, '[', ']', '…', 12), i.tags,
			i.updated AS updated, ` + rank("i.updated") + ` AS score
		FROM search_fts JOIN items i ON i.id = search_fts.ref
		WHERE search_fts MATCH ? AND ` + strings.Join(where, " AND "),
		append([]any{now, q.ftsExpr()}, args...), nil
}

// davKindSQL maps a component to its kind.
const davKindSQL = `CASE d.component WHEN 'VEVENT' THEN 'event' WHEN 'VTODO' THEN 'task'
	WHEN 'VJOURNAL' THEN 'journal' ELSE 'contact' END`

func (q Query) davPart(text bool, now string) (string, []any) {
	var where []string
	var args []any
	if len(q.Kinds) > 0 {
		where = append(where, davKindSQL+" IN ("+strings.Repeat("?,", len(q.Kinds)-1)+"?)")
		for _, k := range q.Kinds {
			args = append(args, k)
		}
	}
	for _, t := range q.Tags {
		where = append(where, `EXISTS (SELECT 1 FROM json_each(d.categories) WHERE lower(value) = ? OR substr(lower(value), 1, ?) = ?)`)
		args = append(args, t, len(t)+1, t+"/")
	}
	if q.Before != "" {
		where = append(where, "d.created < ?")
		args = append(args, string(q.Before))
	}
	if q.After != "" {
		where = append(where, "d.created >= ?")
		args = append(args, string(q.After))
	}
	where = append(where, "d.deleted = 0")
	if !text {
		return `SELECT d.id AS id, ` + davKindSQL + ` AS kind, coalesce(d.summary, ''), '', '', d.categories,
			d.updated AS updated, 0.0 AS score FROM dav_objects d WHERE ` + strings.Join(where, " AND "), args
	}
	return `SELECT d.id AS id, ` + davKindSQL + ` AS kind, coalesce(d.summary, ''), '',
			snippet(search_fts, -1, '[', ']', '…', 12), d.categories, d.updated AS updated, ` + rank("d.updated") + ` AS score
		FROM search_fts JOIN dav_objects d ON d.id = search_fts.ref
		WHERE search_fts MATCH ? AND ` + strings.Join(where, " AND "),
		append([]any{now, q.ftsExpr()}, args...)
}

// splitTags decodes the JSON tag array of a row.
func splitTags(s string) []string {
	out := []string{}
	json.Unmarshal([]byte(s), &out) // written by the store; malformed means no tags
	return out
}
