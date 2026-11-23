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
		t, err := model.ParseItemType(strings.ToLower(val))
		if err != nil {
			return true, err
		}
		q.Types = append(q.Types, t)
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
	Kind    string          `json:"kind"` // item type (DAV kinds from M4)
	Title   string          `json:"title"`
	Snippet string          `json:"snippet,omitempty"`
	Tags    []string        `json:"tags"`
	Updated model.Timestamp `json:"updated"`
}

// Column weights for bm25: ref, kind, title, body, tags. Title matches rank
// highest (section 13).
const bm25 = `bm25(search_fts, 0, 0, 10.0, 1.0, 4.0)`

// Run executes q. Results are ranked by bm25 with a small boost for recent
// updates; a query with no text lists matching items, newest first.
func Run(ctx context.Context, db *store.DB, q Query) ([]Result, error) {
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
			return nil, &model.ValidationError{Field: "in", Msg: fmt.Sprintf("no notebook %q", q.Collection)}
		}
		if err != nil {
			return nil, err
		}
		where = append(where, "i.collection_id = ?")
		args = append(args, c.ID)
	}
	where = append(where, "i.deleted = 0")

	var query string
	if len(q.Terms) == 0 {
		query = `SELECT i.id, i.type, i.title, i.body, '', i.tags, i.updated FROM items i
			WHERE ` + strings.Join(where, " AND ") + ` ORDER BY i.updated DESC, i.id`
	} else {
		// Recency boost: up to 20% for an item updated now, fading over months.
		query = `SELECT i.id, i.type, i.title, i.body, snippet(search_fts, -1, '[', ']', '…', 12), i.tags, i.updated
			FROM search_fts JOIN items i ON i.id = search_fts.ref
			WHERE search_fts MATCH ? AND ` + strings.Join(where, " AND ") + `
			ORDER BY ` + bm25 + ` * (1.0 + 0.2 / (1.0 + (julianday(?) - julianday(i.updated)) / 30.0)), i.id`
		args = append([]any{q.ftsExpr()}, append(args, model.FormatTime(time.Now()))...)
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
		if err := rows.Scan(&r.Ref, &r.Kind, &title, &body, &r.Snippet, &tags, &r.Updated); err != nil {
			return nil, err
		}
		r.Title = (&model.Item{Title: title, Body: body}).DisplayTitle()
		r.Tags = splitTags(tags)
		out = append(out, r)
	}
	return out, rows.Err()
}

// splitTags decodes the JSON tag array of a row.
func splitTags(s string) []string {
	out := []string{}
	json.Unmarshal([]byte(s), &out) // written by the store; malformed means no tags
	return out
}
