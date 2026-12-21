package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"life/core/model"
)

// itemJSON is the stable JSON form of an item for --json (documented in
// docs/setup.md). Type fields are always present, null when unset.
type itemJSON struct {
	ID         string         `json:"id"`
	Type       model.ItemType `json:"type"`
	Title      string         `json:"title"`
	Collection string         `json:"collection"`
	Tags       []string       `json:"tags"`
	Links      []string       `json:"links"`
	Pinned     bool           `json:"pinned"`
	Archived   bool           `json:"archived"`
	Meta       map[string]any `json:"meta"`
	Extra      map[string]any `json:"extra"`
	Body       string         `json:"body"`
	Created    string         `json:"created"`
	Updated    string         `json:"updated"`
	Rev        int64          `json:"rev"`
}

func toJSON(it *model.Item, collection string) itemJSON {
	out := itemJSON{
		ID: it.ID, Type: it.Type, Title: it.Title, Collection: collection, Tags: it.Tags, Links: []string{},
		Pinned: it.Pinned, Archived: it.Archived, Meta: map[string]any{}, Extra: it.Extra, Body: it.Body,
		Created: it.Created.String(), Updated: it.Updated.String(), Rev: it.Rev,
	}
	if out.Tags == nil {
		out.Tags = []string{}
	}
	if out.Extra == nil {
		out.Extra = map[string]any{}
	}
	for _, l := range it.Links {
		out.Links = append(out.Links, l.String())
	}
	for _, f := range model.MetaFields(it.Meta) {
		out.Meta[f.Name] = f.Value()
	}
	return out
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// table writes aligned columns. In plain format it writes tab-separated
// values without a header, for scripts.
type table struct {
	w     io.Writer
	tw    *tabwriter.Writer
	plain bool
}

func (e *env) newTable(header ...string) *table {
	t := &table{w: e.stdout, plain: e.format == "plain"}
	if t.plain {
		return t
	}
	t.tw = tabwriter.NewWriter(e.stdout, 0, 0, 2, ' ', 0)
	t.row(header...)
	return t
}

func (t *table) row(cols ...string) {
	if t.plain {
		fmt.Fprintln(t.w, strings.Join(cols, "\t"))
		return
	}
	for i, c := range cols {
		cols[i] = strings.ReplaceAll(strings.ReplaceAll(c, "\t", " "), "\n", " ")
	}
	fmt.Fprintln(t.tw, strings.Join(cols, "\t"))
}

func (t *table) flush() {
	if t.tw != nil {
		t.tw.Flush()
	}
}

// truncate cuts s to n characters with an ellipsis.
func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

// shortID is the ID prefix shown in tables; any 4+ character prefix works as
// a ref.
func shortID(id string) string {
	if len(id) > 10 {
		return id[:10]
	}
	return id
}

// webStatus is a website item's status for tables: draft, published, or
// scheduled while its date is still to come (decision 0127).
func webStatus(w *model.WebFields) string {
	if w.IsScheduled(model.DateOf(time.Now())) {
		return "scheduled"
	}
	return string(w.Status)
}

// statusOf returns the status-like field of an item for tables.
func statusOf(it *model.Item) string {
	switch m := it.Meta.(type) {
	case *model.IdeaMeta:
		return string(m.Status)
	case *model.ProjectMeta:
		return string(m.Status)
	case *model.ArticleMeta:
		return webStatus(&m.WebFields)
	case *model.PageMeta:
		return webStatus(&m.WebFields)
	case *model.NewsMeta:
		return webStatus(&m.WebFields)
	case *model.WorkMeta:
		return webStatus(&m.WebFields)
	case *model.GalleryMeta:
		return webStatus(&m.WebFields)
	case *model.NoteMeta:
		return m.Category
	case *model.MemoMeta:
		if m.Due != "" {
			return "due " + string(m.Due)
		}
	}
	return ""
}
