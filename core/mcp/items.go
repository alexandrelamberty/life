package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"life/core/bookmarks"
	"life/core/feeds"
	"life/core/items"
	"life/core/model"
	"life/core/search"
	"life/core/store"
)

// The generic tools of an item type (memo, note, idea, project, article):
// list, search, get, create, update, archive. A toolset takes them from an
// itemKind and adds its own; a type's own list filters come from its list
// input type, which embeds listCommon.

// itemKind names an item type in tool names and texts.
type itemKind struct {
	Type model.ItemType
	One  string // note
	Many string // notes
	// Fields describes the type's own fields for the model: names, formats
	// and allowed values.
	Fields string
}

// a is "a note", "an article".
func (k itemKind) a() string {
	if strings.ContainsRune("aeiou", rune(k.One[0])) {
		return "an " + k.One
	}
	return "a " + k.One
}

func (k itemKind) fieldNames() string {
	return strings.Join(model.MetaFieldNames(k.Type), ", ")
}

// Limits of list and search results.
const (
	defaultLimit = 50
	maxLimit     = 200
)

// itemSummary is an item in a list: everything but the body.
type itemSummary struct {
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	Notebook string         `json:"notebook" jsonschema:"notebook slug"`
	Tags     []string       `json:"tags"`
	Fields   map[string]any `json:"fields" jsonschema:"the type's own fields that are set"`
	Pinned   bool           `json:"pinned"`
	Archived bool           `json:"archived"`
	Updated  string         `json:"updated" jsonschema:"last change, UTC; pass it to the update tool"`
	Excerpt  string         `json:"excerpt,omitempty" jsonschema:"start of the body"`
}

// itemFull is one item with its body.
type itemFull struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Title    string         `json:"title"`
	Notebook string         `json:"notebook" jsonschema:"notebook slug"`
	Tags     []string       `json:"tags"`
	Links    []string       `json:"links" jsonschema:"explicit links: item IDs or dav: references; [[id]] links in the body are links too"`
	Fields   map[string]any `json:"fields" jsonschema:"the type's own fields that are set"`
	Extra    map[string]any `json:"extra,omitempty" jsonschema:"other frontmatter keys"`
	Pinned   bool           `json:"pinned"`
	Archived bool           `json:"archived"`
	Body     string         `json:"body" jsonschema:"Markdown: the part asked for (all of it when short)"`
	Created  string         `json:"created"`
	Updated  string         `json:"updated" jsonschema:"last change, UTC; pass it to the update tool"`

	BodyLength int       `json:"body_length" jsonschema:"characters in the whole body"`
	BodyOffset int       `json:"body_offset" jsonschema:"where the returned body starts, in characters"`
	Truncated  bool      `json:"truncated" jsonschema:"the body goes on after the returned part"`
	NextOffset int       `json:"next_offset,omitempty" jsonschema:"when truncated: the offset that reads on"`
	Outline    []heading `json:"outline" jsonschema:"the headings of the whole body, with their sections' offsets and lengths"`

	Attachments []attachmentInfo `json:"attachments" jsonschema:"the files attached to it, oldest first; attachment_get reads one"`
}

// notebooks maps notebook IDs to slugs.
func notebooks(ctx context.Context, env *Env) (map[string]string, error) {
	cs, err := env.C.DB.Collections(ctx, model.KindNotebook)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(cs))
	for _, c := range cs {
		out[c.ID] = c.Slug
	}
	return out, nil
}

func fields(it *model.Item) map[string]any {
	out := map[string]any{}
	if it.Meta == nil {
		return out
	}
	for _, f := range model.MetaFields(it.Meta) {
		if v := f.Value(); v != nil {
			out[f.Name] = v
		}
	}
	return out
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func summary(it *model.Item, nb map[string]string) itemSummary {
	s := itemSummary{ID: it.ID, Title: it.DisplayTitle(), Notebook: nb[it.CollectionID], Tags: orEmpty(it.Tags),
		Fields: fields(it), Pinned: it.Pinned, Archived: it.Archived, Updated: it.Updated.String()}
	s.Excerpt = excerpt(it.Body, 200)
	return s
}

// excerpt is the start of body on one line, at most n runes.
func excerpt(body string, n int) string {
	s := strings.Join(strings.Fields(body), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func full(it *model.Item, nb map[string]string) itemFull {
	links := []string{}
	for _, l := range it.Links {
		links = append(links, l.String())
	}
	return itemFull{ID: it.ID, Type: string(it.Type), Title: it.DisplayTitle(), Notebook: nb[it.CollectionID],
		Tags: orEmpty(it.Tags), Links: links, Fields: fields(it), Extra: it.Extra, Pinned: it.Pinned,
		Archived: it.Archived, Body: it.Body, Created: it.Created.String(), Updated: it.Updated.String()}
}

// --- list

// listCommon is the input every list tool takes.
type listCommon struct {
	Notebook string   `json:"notebook,omitempty" jsonschema:"only this notebook (slug)"`
	Tags     []string `json:"tags,omitempty" jsonschema:"items with every one of these tags; a tag also matches its children (dev matches dev/go)"`
	Title    string   `json:"title,omitempty" jsonschema:"case-insensitive part of the title"`
	Archived string   `json:"archived,omitempty" jsonschema:"exclude (default), only or include"`
	Sort     string   `json:"sort,omitempty" jsonschema:"updated (default, newest first), created (newest first), title (A to Z), or updated-asc, created-asc, title-desc for the other way round"`
	Limit    int      `json:"limit,omitempty" jsonschema:"at most this many items; default 50, at most 200"`
}

func (l listCommon) common() listCommon { return l }

type listInput interface{ common() listCommon }

type listOutput struct {
	Items []itemSummary `json:"items"`
	More  bool          `json:"more" jsonschema:"more items match than the limit allowed"`
}

func limit(n int) (int, error) {
	switch {
	case n == 0:
		return defaultLimit, nil
	case n < 0 || n > maxLimit:
		return 0, &model.ValidationError{Field: "limit", Msg: fmt.Sprintf("%d: want 1 to %d", n, maxLimit)}
	}
	return n, nil
}

func (l listCommon) filter(ctx context.Context, env *Env, t model.ItemType) (store.ItemFilter, error) {
	f := store.ItemFilter{Type: t, Tags: model.NormalizeTags(l.Tags), TitleLike: l.Title}
	switch l.Archived {
	case "", "exclude":
	case "only":
		f.Archived = store.ArchivedOnly
	case "include":
		f.Archived = store.ArchivedInclude
	default:
		return f, &model.ValidationError{Field: "archived", Msg: fmt.Sprintf("%q: want exclude, only or include", l.Archived)}
	}
	if err := store.ValidItemSort(l.Sort); err != nil {
		return f, err
	}
	f.Sort = l.Sort
	if l.Notebook != "" {
		c, err := env.C.DB.CollectionBySlug(ctx, model.KindNotebook, l.Notebook)
		if errors.Is(err, store.ErrNotFound) {
			return f, &model.ValidationError{Field: "notebook", Msg: fmt.Sprintf("no notebook %q; notebooks_list lists them", l.Notebook)}
		}
		if err != nil {
			return f, err
		}
		f.CollectionID = c.ID
	}
	return f, nil
}

// listTool lists items of k's type; more adds the type's own filters.
func listTool[In listInput](k itemKind, desc string, more func(In, *store.ItemFilter) error) Tool {
	return NewTool(Tool{Name: k.Many + "_list", Title: "List " + k.Many, Access: Read,
		Description: "List " + k.Many + ", newest change first, without their bodies. " + desc},
		func(ctx context.Context, env *Env, in In) (listOutput, error) {
			c := in.common()
			n, err := limit(c.Limit)
			if err != nil {
				return listOutput{}, err
			}
			f, err := c.filter(ctx, env, k.Type)
			if err != nil {
				return listOutput{}, err
			}
			f.Today = env.today() // scheduled is read on the user's day
			if more != nil {
				if err := more(in, &f); err != nil {
					return listOutput{}, err
				}
			}
			f.Limit = n + 1
			its, err := env.C.DB.Items(ctx, f)
			if err != nil {
				return listOutput{}, err
			}
			nb, err := notebooks(ctx, env)
			if err != nil {
				return listOutput{}, err
			}
			out := listOutput{Items: []itemSummary{}, More: len(its) > n}
			for _, it := range its[:min(n, len(its))] {
				out.Items = append(out.Items, summary(it, nb))
			}
			return out, nil
		})
}

// --- search

type searchInput struct {
	Query string `json:"query" jsonschema:"words, \"a phrase\", prefix*, and filters tag:x in:<notebook> is:pinned is:archived before:YYYY-MM-DD after:YYYY-MM-DD"`
	Limit int    `json:"limit,omitempty" jsonschema:"at most this many results; default 50, at most 200"`
}

type searchHit struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Snippet string   `json:"snippet,omitempty" jsonschema:"matching text, matches in [brackets]"`
	Tags    []string `json:"tags"`
	Updated string   `json:"updated"`
}

type searchOutput struct {
	Results []searchHit `json:"results"`
}

func searchTool(k itemKind) Tool {
	return NewTool(Tool{Name: k.Many + "_search", Title: "Search " + k.Many, Access: Read,
		Description: "Full-text search in " + k.Many + " (title, body, tags), best match first. Archived " + k.Many + " are left out unless the query says is:archived."},
		func(ctx context.Context, env *Env, in searchInput) (searchOutput, error) {
			n, err := limit(in.Limit)
			if err != nil {
				return searchOutput{}, err
			}
			q, err := search.Parse(in.Query)
			if err != nil {
				return searchOutput{}, err
			}
			q.Types, q.Kinds, q.Limit = []model.ItemType{k.Type}, nil, n
			rs, err := search.Run(ctx, env.C.DB, q)
			if err != nil {
				return searchOutput{}, err
			}
			out := searchOutput{Results: []searchHit{}}
			for _, r := range rs {
				out.Results = append(out.Results, searchHit{ID: r.Ref, Title: r.Title, Snippet: r.Snippet,
					Tags: orEmpty(r.Tags), Updated: r.Updated.String()})
			}
			return out, nil
		})
}

// --- get

type getInput struct {
	Ref      string `json:"ref" jsonschema:"the full ID, as the tools return it; a title also works"`
	Section  string `json:"section,omitempty" jsonschema:"read only the section under this heading (its subsections included); a title from outline"`
	Offset   int    `json:"offset,omitempty" jsonschema:"start reading the body here, in characters (next_offset of an earlier read)"`
	MaxChars int    `json:"max_chars,omitempty" jsonschema:"at most this many characters of body; default 10000, at most 50000"`
}

// readBody puts the part of the body in asks for into out.
func readBody(out *itemFull, in getInput) error {
	n := in.MaxChars
	switch {
	case n == 0:
		n = defaultMaxChars
	case n < 0 || n > maxMaxChars:
		return &model.ValidationError{Field: "max_chars", Msg: fmt.Sprintf("%d: want 1 to %d", n, maxMaxChars)}
	}
	body := out.Body
	out.Outline = outline(body)
	out.BodyLength = len([]rune(body))
	start, stop := in.Offset, out.BodyLength
	if in.Section != "" {
		h, err := findSection(out.Outline, in.Section)
		if err != nil {
			return err
		}
		start, stop = max(start, h.Offset), h.Offset+h.Length
	}
	p, err := window(body, start, stop, n)
	if err != nil {
		return err
	}
	out.Body, out.BodyOffset, out.Truncated, out.NextOffset = p.Text, p.Offset, p.Truncated, p.Next
	return nil
}

func getTool(k itemKind) Tool {
	return NewTool(Tool{Name: k.One + "_get", Title: "Read " + k.a(), Access: Read,
		Description: "Read one " + k.One + " with every field and its Markdown body, with the outline of the body's headings and the files attached to it. " +
			"A long body comes in parts of at most max_chars (10000) characters: truncated says more follows, next_offset where. " +
			"Read one section by its heading with section, or any part with offset."},
		func(ctx context.Context, env *Env, in getInput) (itemFull, error) {
			it, err := env.C.Items.Resolve(ctx, k.Type, in.Ref)
			if err != nil {
				return itemFull{}, err
			}
			nb, err := notebooks(ctx, env)
			if err != nil {
				return itemFull{}, err
			}
			out := full(it, nb)
			if err := readBody(&out, in); err != nil {
				return itemFull{}, err
			}
			if out.Attachments, err = itemAttachments(ctx, env, it.ID); err != nil {
				return itemFull{}, err
			}
			return out, nil
		})
}

// --- create

type createInput struct {
	Title    string            `json:"title,omitempty" jsonschema:"the title; required except for memos (a memo's title is its first line)"`
	Body     string            `json:"body,omitempty" jsonschema:"Markdown; [[id]] links to another item"`
	Notebook string            `json:"notebook,omitempty" jsonschema:"notebook slug; default: the default notebook"`
	Tags     []string          `json:"tags,omitempty" jsonschema:"lower case; / for levels (dev/go)"`
	Fields   map[string]string `json:"fields,omitempty" jsonschema:"the type's own fields by name"`
}

// setFields turns fields into set expressions, refusing names the type does
// not have.
func setFields(k itemKind, fs map[string]string) ([]string, error) {
	names := model.MetaFieldNames(k.Type)
	var keys []string
	for name := range fs {
		if !slices.Contains(names, name) {
			return nil, &model.ValidationError{Field: "fields", Msg: fmt.Sprintf("%q: %s has the fields %s", name, k.a(), k.fieldNames())}
		}
		keys = append(keys, name)
	}
	slices.Sort(keys)
	var exprs []string
	for _, name := range keys {
		exprs = append(exprs, name+"="+fs[name])
	}
	return exprs, nil
}

// createTool creates items of k's type; before, if set, checks the new
// item before it is saved.
func createTool(k itemKind, before func(context.Context, *Env, *model.Item) error) Tool {
	return NewTool(Tool{Name: k.One + "_create", Title: "Create " + k.a(), Access: Write,
		Description: "Create " + k.a() + ". Its fields: " + k.Fields + ". The user's template for " + k.Many + " applies first."},
		func(ctx context.Context, env *Env, in createInput) (itemSummary, error) {
			exprs, err := setFields(k, in.Fields)
			if err != nil {
				return itemSummary{}, err
			}
			it, slug, err := env.C.NewItem(k.Type)
			if err != nil {
				return itemSummary{}, err
			}
			if t := strings.TrimSpace(in.Title); t != "" {
				it.Title = t
			}
			if in.Body != "" {
				it.Body = in.Body
			}
			it.Tags = model.NormalizeTags(append(it.Tags, in.Tags...))
			if _, err := items.Apply(it, exprs); err != nil {
				return itemSummary{}, err
			}
			if in.Notebook != "" {
				slug = in.Notebook
			}
			if before != nil {
				if err := before(ctx, env, it); err != nil {
					return itemSummary{}, err
				}
			}
			save := env.C.Items.Save
			switch k.Type {
			case model.TypeBookmark: // in the notebook bookmarks by default (decision 0114)
				if m, ok := it.Meta.(*model.BookmarkMeta); ok && m.AddedVia == "" {
					m.AddedVia = model.ViaMCP // decision 0119
				}
				save = func(ctx context.Context, it *model.Item, slug string) error {
					return bookmarks.Save(ctx, env.C.Items, it, slug)
				}
			case model.TypeFeed: // in the notebook feeds by default (decision 0116)
				save = func(ctx context.Context, it *model.Item, slug string) error {
					return feeds.Save(ctx, env.C.Items, it, slug)
				}
			}
			if err := save(ctx, it, slug); err != nil {
				return itemSummary{}, err
			}
			nb, err := notebooks(ctx, env)
			if err != nil {
				return itemSummary{}, err
			}
			return summary(it, nb), nil
		})
}

// --- update

type textEdit struct {
	Old string `json:"old" jsonschema:"text that occurs exactly once in the body"`
	New string `json:"new" jsonschema:"its replacement; empty removes it"`
}

type updateInput struct {
	Ref        string            `json:"ref" jsonschema:"the full ID, as the tools return it; a title also works"`
	Updated    string            `json:"updated" jsonschema:"the updated value you read; the update is refused if the item changed since"`
	Title      *string           `json:"title,omitempty" jsonschema:"new title"`
	Notebook   string            `json:"notebook,omitempty" jsonschema:"move to this notebook (slug)"`
	AddTags    []string          `json:"add_tags,omitempty"`
	RemoveTags []string          `json:"remove_tags,omitempty"`
	Fields     map[string]string `json:"fields,omitempty" jsonschema:"the type's own fields to set; an empty value clears one"`
	Pinned     *bool             `json:"pinned,omitempty"`
	Body       *string           `json:"body,omitempty" jsonschema:"the whole new body; not with edits or append"`
	Edits      []textEdit        `json:"edits,omitempty" jsonschema:"replacements in the body, applied in order"`
	Append     string            `json:"append,omitempty" jsonschema:"text added at the end of the body, after a blank line"`
}

// StaleError says an item changed after the model read it.
type StaleError struct {
	What, Read, Now string
}

func (e *StaleError) Error() string {
	return fmt.Sprintf("the %s changed since you read it (you read updated %s, it is now %s); read it again and redo your change on the new version", e.What, e.Read, e.Now)
}

// editBody applies body changes to body: the whole new body, or edits then
// appended text.
func editBody(body string, whole *string, edits []textEdit, appendText string) (string, error) {
	if whole != nil {
		if len(edits) > 0 || appendText != "" {
			return "", &model.ValidationError{Field: "body", Msg: "give the whole body, or edits and append, not both"}
		}
		return *whole, nil
	}
	for i, e := range edits {
		if e.Old == "" {
			return "", &model.ValidationError{Field: "edits", Msg: fmt.Sprintf("edit %d: old is empty", i+1)}
		}
		if n := strings.Count(body, e.Old); n != 1 {
			return "", &model.ValidationError{Field: "edits", Msg: fmt.Sprintf("edit %d: old occurs %d times in the body; it must occur exactly once (give more of the text around it)", i+1, n)}
		}
		body = strings.Replace(body, e.Old, e.New, 1)
	}
	if appendText != "" {
		body = strings.TrimRight(body, "\n")
		if body != "" {
			body += "\n\n"
		}
		body += strings.TrimRight(appendText, "\n") + "\n"
	}
	return body, nil
}

func updateTool(k itemKind) Tool {
	return NewTool(Tool{Name: k.One + "_update", Title: "Change " + k.a(), Access: Write,
		Description: "Change " + k.a() + ": title, notebook, tags, pinned, its fields (" + k.Fields +
			") and the body (whole, by exact replacements, or by appending). Only what you give changes. Read it with " +
			k.One + "_get first and pass its updated value."},
		func(ctx context.Context, env *Env, in updateInput) (itemSummary, error) {
			found, err := env.C.Items.Resolve(ctx, k.Type, in.Ref)
			if err != nil {
				return itemSummary{}, err
			}
			exprs, err := setFields(k, in.Fields)
			if err != nil {
				return itemSummary{}, err
			}
			if in.Title != nil {
				exprs = append(exprs, "title="+*in.Title)
			}
			if in.Pinned != nil {
				exprs = append(exprs, fmt.Sprintf("pinned=%t", *in.Pinned))
			}
			if len(in.AddTags) > 0 {
				exprs = append(exprs, "tags+="+strings.Join(in.AddTags, ","))
			}
			if len(in.RemoveTags) > 0 {
				exprs = append(exprs, "tags-="+strings.Join(model.NormalizeTags(in.RemoveTags), ","))
			}
			bodyChange := in.Body != nil || len(in.Edits) > 0 || in.Append != ""
			if len(exprs) == 0 && in.Notebook == "" && !bodyChange {
				return itemSummary{}, &model.ValidationError{Field: "update", Msg: "nothing to change"}
			}
			var it *model.Item
			err = env.C.DB.Update(ctx, func(tx *store.Tx) error {
				// Compare and change in one transaction: a sync or another
				// program cannot slip in between.
				cur, err := tx.Item(found.ID)
				if err != nil {
					return err
				}
				if cur.Updated.String() != in.Updated {
					return &StaleError{What: k.One, Read: in.Updated, Now: cur.Updated.String()}
				}
				if _, err := items.Apply(cur, exprs); err != nil {
					return err
				}
				if cur.Body, err = editBody(cur.Body, in.Body, in.Edits, in.Append); err != nil {
					return err
				}
				it = cur
				return env.C.Items.SaveTx(tx, cur, in.Notebook)
			})
			if err != nil {
				return itemSummary{}, err
			}
			nb, err := notebooks(ctx, env)
			if err != nil {
				return itemSummary{}, err
			}
			return summary(it, nb), nil
		})
}

// --- archive

type archiveInput struct {
	Ref      string `json:"ref" jsonschema:"the full ID, as the tools return it; a title also works"`
	Archived *bool  `json:"archived,omitempty" jsonschema:"false takes it out of the archive; default true"`
}

type archiveOutput struct {
	ID       string `json:"id"`
	Archived bool   `json:"archived"`
	Changed  bool   `json:"changed" jsonschema:"false when it already was"`
	Updated  string `json:"updated"`
}

func archiveTool(k itemKind) Tool {
	return NewTool(Tool{Name: k.One + "_archive", Title: "Archive " + k.a(), Access: Write, Idempotent: true,
		Description: "Archive " + k.a() + " (hidden from lists, kept, searchable with is:archived), or take it out of the archive."},
		func(ctx context.Context, env *Env, in archiveInput) (archiveOutput, error) {
			it, err := env.C.Items.Resolve(ctx, k.Type, in.Ref)
			if err != nil {
				return archiveOutput{}, err
			}
			want := in.Archived == nil || *in.Archived
			changed, err := env.C.Items.SetArchived(ctx, it, want)
			if err != nil {
				return archiveOutput{}, err
			}
			return archiveOutput{ID: it.ID, Archived: it.Archived, Changed: changed, Updated: it.Updated.String()}, nil
		})
}

// --- shared: notebooks and tags, offered by every item toolset

type noInput struct{}

type notebook struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Default     bool   `json:"default" jsonschema:"new items go here when no notebook is named"`
}

type notebooksOutput struct {
	Notebooks []notebook `json:"notebooks"`
}

var notebooksTool = NewTool(Tool{Name: "notebooks_list", Title: "List notebooks", Access: Read, Shared: true,
	Description: "List the notebooks items live in, by slug."},
	func(ctx context.Context, env *Env, _ noInput) (notebooksOutput, error) {
		cs, err := env.C.DB.Collections(ctx, model.KindNotebook)
		if err != nil {
			return notebooksOutput{}, err
		}
		def, err := env.C.Items.DefaultNotebookSlug(ctx)
		if err != nil {
			return notebooksOutput{}, err
		}
		out := notebooksOutput{Notebooks: []notebook{}}
		for _, c := range cs {
			out.Notebooks = append(out.Notebooks, notebook{Slug: c.Slug, Name: c.DisplayName, Description: c.Description, Default: c.Slug == def})
		}
		return out, nil
	})

type tagsOutput struct {
	Tags []store.TagCount `json:"tags"`
}

var tagsTool = NewTool(Tool{Name: "tags_list", Title: "List tags", Access: Read, Shared: true,
	Description: "List the tags of all items with how many items carry each."},
	func(ctx context.Context, env *Env, _ noInput) (tagsOutput, error) {
		ts, err := env.C.DB.Tags(ctx)
		return tagsOutput{Tags: ts}, err
	})
