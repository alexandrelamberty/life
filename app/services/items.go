package services

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"life/core/collections"
	"life/core/doc"
	"life/core/editflow"
	"life/core/items"
	"life/core/model"
	"life/core/render"
	"life/core/site"
	"life/core/store"
)

// ItemService serves memos, notes, ideas, projects and articles.
type ItemService struct{ a *App }

// Field is one type-specific field (meta), by its frontmatter name.
type Field struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"` // text | date | int | list
	Value string `json:"value"`
	// Values are a list field's values (decision 0065); Value holds them
	// separated by spaces, as Set takes them.
	Values []string `json:"values,omitempty"`
}

// Item is an item for the item view and properties panel.
type Item struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Title    string   `json:"title"` // the display title (memo: first line)
	RawTitle string   `json:"raw_title"`
	Notebook string   `json:"notebook"`
	Tags     []string `json:"tags"`
	Links    []string `json:"links"`
	Pinned   bool     `json:"pinned"`
	Archived bool     `json:"archived"`
	// Published: on the website: marked with the globe (extra key publish,
	// decision 0042), or for a website item, published and not scheduled
	// (decision 0127).
	Published bool `json:"published"`
	// Web: a website item, published by its status, not the globe.
	Web bool `json:"web"`
	// Scheduled: a website item published on a later day.
	Scheduled bool `json:"scheduled"`
	// Board: a whiteboard, a note marked board: true (decision 0089).
	Board   bool    `json:"board"`
	Fields  []Field `json:"fields"`
	Body    string  `json:"body"`
	Created string  `json:"created"`
	Updated string  `json:"updated"`
	Rev     int64   `json:"rev"`
	Editing bool    `json:"editing"` // an edit buffer exists (open here, elsewhere, or left by a crash)
}

// ItemSummary is a row of an item list.
type ItemSummary struct {
	ID        string   `json:"id"`
	Type      string   `json:"type"`
	Title     string   `json:"title"`
	Notebook  string   `json:"notebook"`
	Tags      []string `json:"tags"`
	Pinned    bool     `json:"pinned"`
	Archived  bool     `json:"archived"`
	Published bool     `json:"published"`
	Board     bool     `json:"board"`              // a whiteboard (decision 0089)
	Picture   string   `json:"picture,omitempty"`  // a whiteboard's picture (board.svg) for its thumbnail; "" before its first save (decision 0108)
	Status    string   `json:"status,omitempty"`   // idea/project status; a website item's draft, scheduled or published; a bookmark's read_status
	Due       string   `json:"due,omitempty"`      // memo/project due date
	Date      string   `json:"date,omitempty"`     // a website item's publish date (decision 0127)
	Category  string   `json:"category,omitempty"` // notes, projects, articles, bookmarks, feeds (decisions 0041, 0080)
	URL       string   `json:"url,omitempty"`      // an article's, bookmark's or feed's (decision 0114)
	Created   string   `json:"created"`
	Updated   string   `json:"updated"`
	Excerpt   string   `json:"excerpt"`
}

// ItemFilter selects items for a list.
type ItemFilter struct {
	Type     string   `json:"type"` // "" = all types
	Tags     []string `json:"tags"`
	Status   string   `json:"status"`
	Category string   `json:"category"` // items in it or a lower level of it (decisions 0041, 0080)
	// NoCategory keeps items without a category (decision 0099).
	NoCategory bool `json:"no_category,omitempty"`
	// Text keeps items whose title or body holds every word of it, case
	// ignored (the list's filter field, decision 0107).
	Text     string `json:"text,omitempty"`
	Notebook string `json:"notebook"`
	Archived string `json:"archived"` // "" = hide archived, "include", "only"
	Pinned   bool   `json:"pinned"`   // only pinned items
	// Boards: "" = whiteboards with the other notes, "only", "exclude" (decision 0089).
	Boards string `json:"boards"`
	// PinnedFirst lists pinned items before the others (decision 0061).
	PinnedFirst bool `json:"pinned_first"`
	// UpdatedFrom and UpdatedBefore keep items changed in [from, before),
	// RFC 3339 times; "" leaves that side open (a saved filter's period,
	// decision 0099).
	UpdatedFrom   string `json:"updated_from,omitempty"`
	UpdatedBefore string `json:"updated_before,omitempty"`
	Sort          string `json:"sort"` // store.ItemSorts: updated (default), updated-asc, created, created-asc, title, title-desc
	Limit         int    `json:"limit"`
}

func (s *ItemService) ctx() context.Context { return context.Background() }

func (s *ItemService) notebooks(ctx context.Context) map[string]string {
	out := map[string]string{}
	cs, _ := s.a.c.DB.Collections(ctx, model.KindNotebook)
	for _, c := range cs {
		out[c.ID] = c.Slug
	}
	return out
}

// List lists items, newest first unless sorted otherwise.
func (s *ItemService) List(f ItemFilter) ([]ItemSummary, error) {
	ctx := s.ctx()
	sf, err := s.storeFilter(ctx, f)
	if err != nil {
		return nil, err
	}
	list, err := s.a.c.DB.Items(ctx, sf)
	if err != nil {
		return nil, err
	}
	nb, title := s.notebooks(ctx), s.a.linkTitles(ctx)
	out := []ItemSummary{}
	for _, it := range list {
		sum := s.summary(it, nb, title)
		if sum.Board {
			// The gallery shows each board's picture (decision 0108).
			if pic, err := s.a.c.Items.BoardPicture(ctx, it.ID); err == nil && pic != nil {
				sum.Picture = pic.ID
			}
		}
		out = append(out, sum)
	}
	return out, nil
}

// storeFilter is the store's filter for f.
func (s *ItemService) storeFilter(ctx context.Context, f ItemFilter) (store.ItemFilter, error) {
	sf := store.ItemFilter{Tags: f.Tags, Status: f.Status, Today: s.a.day(), Category: f.Category, NoCategory: f.NoCategory, Pinned: f.Pinned, Text: f.Text,
		PinnedFirst: f.PinnedFirst, Sort: f.Sort, Limit: f.Limit}
	if f.Type != "" {
		t, err := model.ParseItemType(f.Type)
		if err != nil {
			return sf, err
		}
		sf.Type = t
	}
	for _, b := range []struct {
		field, v string
		to       *time.Time
	}{{"updated_from", f.UpdatedFrom, &sf.UpdatedFrom}, {"updated_before", f.UpdatedBefore, &sf.UpdatedBefore}} {
		if b.v == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339Nano, b.v)
		if err != nil {
			return sf, &model.ValidationError{Field: b.field, Msg: fmt.Sprintf("%q is not an RFC 3339 time", b.v)}
		}
		*b.to = t
	}
	switch f.Boards {
	case "only":
		sf.Boards = store.BoardsOnly
	case "exclude":
		sf.Boards = store.BoardsExclude
	}
	switch f.Archived {
	case "include":
		sf.Archived = store.ArchivedInclude
	case "only":
		sf.Archived = store.ArchivedOnly
	}
	if f.Notebook != "" {
		c, err := s.a.c.DB.CollectionBySlug(ctx, model.KindNotebook, f.Notebook)
		if err != nil {
			return sf, err
		}
		sf.CollectionID = c.ID
	}
	if f.Type == "" && f.Notebook == "" {
		sf.NotTypes = model.SeparateTypes // the list of all items (decision 0114)
	}
	return sf, nil
}

func (s *ItemService) summary(it *model.Item, nb map[string]string, title func(string) string) ItemSummary {
	sum := ItemSummary{ID: it.ID, Type: string(it.Type), Title: it.DisplayTitle(), Notebook: nb[it.CollectionID],
		Tags: nonNil(it.Tags), Pinned: it.Pinned, Archived: it.Archived, Published: site.OnSite(it, s.a.day()),
		Board: items.IsBoard(it), Created: s.a.ts(it.Created.Time), Updated: s.a.ts(it.Updated.Time), Excerpt: excerpt(it, title)}
	for _, name := range []string{"status", "read_status"} {
		if f, ok := model.MetaFieldByName(it.Meta, name); ok {
			sum.Status = f.String()
		}
	}
	if w, ok := it.Meta.(model.WebMeta); ok {
		sum.Date = string(w.Web().Published)
		if w.Web().IsScheduled(s.a.day()) {
			sum.Status = "scheduled"
		}
	}
	if f, ok := model.MetaFieldByName(it.Meta, "due"); ok {
		sum.Due = f.String()
	}
	if f, ok := model.MetaFieldByName(it.Meta, "category"); ok {
		sum.Category = f.String()
	}
	sum.URL = model.URLOf(it.Meta)
	return sum
}

// excerptLink is a wikilink in a body: [[ref]] or [[ref|label]].
var excerptLink = regexp.MustCompile(`\[\[([^\[\]|\n]+)(?:\|([^\[\]\n]*))?\]\]`)

// plainLinks writes each wikilink of line as words: its label, else the
// title that title gives its ref, else the ref as written.
func plainLinks(line string, title func(ref string) string) string {
	return excerptLink.ReplaceAllStringFunc(line, func(m string) string {
		g := excerptLink.FindStringSubmatch(m)
		if l := strings.TrimSpace(g[2]); l != "" {
			return l
		}
		ref := strings.TrimSpace(g[1])
		if title != nil {
			if t := title(ref); t != "" {
				return t
			}
		}
		return ref
	})
}

// linkTitles returns the title of a wikilink's target, "" when it is not
// found; each ref is looked up once.
func (a *App) linkTitles(ctx context.Context) func(string) string {
	seen := map[string]string{}
	return func(ref string) string {
		if t, ok := seen[ref]; ok {
			return t
		}
		t := ""
		if r, err := model.ParseRef(ref); err == nil {
			if _, _, title, ok := a.resolveRef(ctx, r); ok {
				t = title
			}
		}
		seen[ref] = t
		return t
	}
}

// excerpt is the start of the body as plain-ish text, for list rows;
// wikilinks show as their label or their target's title (title, may be nil).
func excerpt(it *model.Item, title func(ref string) string) string {
	board, gallery := items.IsBoard(it), it.Type == model.TypeGallery
	var parts []string
	n := 0
	for _, line := range strings.Split(it.Body, "\n") {
		if gallery { // a photo line shows as its caption (decision 0132)
			if caption, _, ok := items.PhotoLine(line); ok {
				line = caption
			}
		}
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#>-*"))
		// A whiteboard's picture (decision 0089) is no text to show.
		if line == "" || (it.Title == "" && n == 0 && line == it.DisplayTitle()) || (board && strings.HasPrefix(line, "{{<")) {
			continue
		}
		line = plainLinks(line, title)
		parts = append(parts, line)
		if n += len(line); n > 160 {
			break
		}
	}
	if board {
		// The words on the board after the note's own text (decision 0108).
		for _, line := range strings.Split(items.BoardText(it), "\n") {
			if n > 160 {
				break
			}
			if line = strings.TrimSpace(line); line != "" {
				parts = append(parts, line)
				n += len(line)
			}
		}
	}
	s := strings.Join(parts, " ")
	if r := []rune(s); len(r) > 160 {
		s = string(r[:160]) + "…"
	}
	return s
}

// Get returns an item.
func (s *ItemService) Get(id string) (*Item, error) {
	ctx := s.ctx()
	it, err := s.a.c.Items.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.item(ctx, it), nil
}

func (s *ItemService) item(ctx context.Context, it *model.Item) *Item {
	slug, _ := s.a.c.Items.CollectionSlug(ctx, it.CollectionID)
	out := &Item{ID: it.ID, Type: string(it.Type), Title: it.DisplayTitle(), RawTitle: it.Title, Notebook: slug,
		Tags: nonNil(it.Tags), Links: []string{}, Pinned: it.Pinned, Archived: it.Archived, Published: site.OnSite(it, s.a.day()),
		Web: model.WebType(it.Type), Board: items.IsBoard(it), Fields: []Field{},
		Body: it.Body, Created: s.a.ts(it.Created.Time), Updated: s.a.ts(it.Updated.Time), Rev: it.Rev,
		Editing: s.a.c.Flow.HasBuffer(it.ID)}
	if w, ok := it.Meta.(model.WebMeta); ok {
		out.Scheduled = w.Web().IsScheduled(s.a.day())
	}
	for _, l := range it.Links {
		out.Links = append(out.Links, l.String())
	}
	for _, f := range model.MetaFields(it.Meta) {
		kind := "text"
		switch f.Kind {
		case model.FieldDate:
			kind = "date"
		case model.FieldInt:
			kind = "int"
		case model.FieldList:
			kind = "list"
		}
		out.Fields = append(out.Fields, Field{Name: f.Name, Kind: kind, Value: f.String(), Values: f.List()})
	}
	return out
}

// NewItem is a quick-capture request.
type NewItem struct {
	Type     string   `json:"type"`
	Title    string   `json:"title"` // memos: the body when Body is empty
	Body     string   `json:"body"`
	Notebook string   `json:"notebook"` // "" = the template's, else the default
	Tags     []string `json:"tags"`
}

// Create saves a new item without an editor (quick capture). The user's
// template for the type applies, as in `life <type> new --no-edit`.
func (s *ItemService) Create(in NewItem) (*Item, error) {
	ctx := s.ctx()
	t, err := model.ParseItemType(in.Type)
	if err != nil {
		return nil, err
	}
	it, slug, err := s.a.c.NewItem(t)
	if err != nil {
		return nil, err
	}
	title, body := strings.TrimSpace(in.Title), in.Body
	if t == model.TypeMemo && body == "" {
		title, body = "", title
	}
	if title != "" {
		it.Title = title
	}
	if body != "" {
		it.Body = body
	}
	if len(in.Tags) > 0 {
		it.Tags = model.NormalizeTags(append(it.Tags, in.Tags...))
	}
	if in.Notebook != "" {
		slug = in.Notebook
	}
	if err := s.a.c.Items.Save(ctx, it, slug); err != nil {
		return nil, err
	}
	s.a.changed()
	return s.item(ctx, it), nil
}

// Set changes fields with `life <type> set` expressions (key=value,
// tags+=a,b, tags-=a): the properties panel uses it, so its rules are the
// CLI's.
func (s *ItemService) Set(id string, exprs []string) (*Item, error) {
	ctx := s.ctx()
	it, err := s.a.c.Items.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	res, err := items.Apply(it, exprs)
	if err != nil {
		return nil, err
	}
	if err := s.a.c.Items.Save(ctx, it, res.Collection); err != nil {
		return nil, err
	}
	s.a.changed()
	return s.item(ctx, it), nil
}

// Publish puts an item on the website (on) or takes it off, as `life
// <type> publish|unpublish` does: the user's own items with the globe, the
// extra key publish (decision 0042); a website item by its status, today
// or on the date it has (decision 0127). Nothing is saved when it is
// already as asked.
func (s *ItemService) Publish(id string, on bool) (*Item, error) {
	ctx := s.ctx()
	it, err := s.a.c.Items.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if model.WebType(it.Type) {
		st := model.WebDraft
		if on {
			st = model.WebPublished
		}
		return s.SetWebStatus(id, string(st), "")
	}
	if on && !model.GlobeType(it.Type) {
		return nil, &model.ValidationError{Field: "publish", Msg: fmt.Sprintf("%ss are not published on the website", it.Type)}
	}
	if site.SetPublished(it, on) {
		if err := s.a.c.Items.Save(ctx, it, ""); err != nil {
			return nil, err
		}
		s.a.changed()
	}
	return s.item(ctx, it), nil
}

// SetWebStatus publishes a website item (status published) or makes it a
// draft, on day (YYYY-MM-DD; "" keeps its date, or today when it is
// published without one). A day after today schedules it (decision 0127).
func (s *ItemService) SetWebStatus(id, status, day string) (*Item, error) {
	ctx := s.ctx()
	it, err := s.a.c.Items.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	changed, err := items.SetWebStatus(it, model.WebStatus(status), model.Date(day), s.a.day())
	if err != nil {
		return nil, err
	}
	if changed {
		if err := s.a.c.Items.Save(ctx, it, ""); err != nil {
			return nil, err
		}
		s.a.changed()
	}
	return s.item(ctx, it), nil
}

// Link adds target to an item's links field: an item ID, a DAV object's
// ID (stored as its dav: ref) or a ref.
func (s *ItemService) Link(id, target string) (*Item, error) {
	ref := s.a.refOf(s.ctx(), strings.TrimSpace(target))
	if ref == "" || ref == id {
		return nil, &model.ValidationError{Field: "links", Msg: "an item cannot link to itself"}
	}
	return s.Set(id, []string{"links+=" + ref})
}

// Unlink removes ref from an item's links field. Links written in the
// text ([[id]]) stay: remove them by editing.
func (s *ItemService) Unlink(id, ref string) (*Item, error) {
	return s.Set(id, []string{"links-=" + ref})
}

// Convert changes an item's type (life <type> convert); fields the new type
// lacks are kept in extra.
func (s *ItemService) Convert(id, to string) (*Item, error) {
	ctx := s.ctx()
	t, err := model.ParseItemType(to)
	if err != nil {
		return nil, err
	}
	it, err := s.a.c.Items.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := items.Convert(it, t); err != nil {
		return nil, err
	}
	if err := s.a.c.Items.Save(ctx, it, ""); err != nil {
		return nil, err
	}
	s.a.changed()
	return s.item(ctx, it), nil
}

// Promote creates a project from an idea and links both, as
// life idea promote does; it returns the project.
func (s *ItemService) Promote(id string) (*Item, error) {
	ctx := s.ctx()
	idea, err := s.a.c.Items.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	p, err := s.a.c.Items.Promote(ctx, idea)
	if err != nil {
		return nil, err
	}
	s.a.changed()
	return s.item(ctx, p), nil
}

// MakeWork creates a draft work item from a project, linked to it, as
// life project make-work does (decision 0131); it returns the work.
func (s *ItemService) MakeWork(id string) (*Item, error) {
	ctx := s.ctx()
	p, err := s.a.c.Items.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	w, err := s.a.c.Items.MakeWork(ctx, p)
	if err != nil {
		return nil, err
	}
	s.a.changed()
	return s.item(ctx, w), nil
}

// Delete deletes an item (it syncs as a delete; an edit elsewhere wins).
func (s *ItemService) Delete(id string) error {
	if err := s.a.c.Items.Delete(s.ctx(), id); err != nil {
		return err
	}
	s.a.dropBuffer(id)
	s.a.changed()
	return nil
}

// Rendered is an item body as HTML.
type Rendered struct {
	HTML string `json:"html"`
}

// Render returns the item's body as sanitised HTML, wikilinks resolved.
func (s *ItemService) Render(id string) (*Rendered, error) {
	it, err := s.a.c.Items.Get(s.ctx(), id)
	if err != nil {
		return nil, err
	}
	html, err := s.a.renderBody(it.Body)
	return &Rendered{HTML: html}, err
}

// Preview renders the body of an editor's Life Markdown text (live
// preview). Text that does not parse yet is rendered after its frontmatter.
func (s *ItemService) Preview(content string) (*Rendered, error) {
	html, err := s.a.renderBody(previewBody(content))
	return &Rendered{HTML: html}, err
}

// HeadingOffsets says where the headings of an editor's body are, by their
// id in the rendered HTML: the start of their line in UTF-16 code units, as
// the editor counts. The outline goes there while an item is edited.
func (s *ItemService) HeadingOffsets(body string) map[string]int {
	at := s.a.render.HeadingOffsets(body)
	for id, off := range at {
		at[id] = utf16Len(body[:off])
	}
	return at
}

// ErrItemChanged says an item changed after the page that asked for a
// change read it; the page reads it again.
var ErrItemChanged = errors.New("the item changed since it was shown; it has been reloaded, tick the box again")

// SetTask ticks (checked) or unticks task-list box n of an item's body, the
// data-task number of its rendered HTML (decision 0054). updated is the
// Updated value the page shows: when the item changed since, nothing is
// saved (ErrItemChanged). Only the character between the brackets changes;
// a box already as asked saves nothing.
func (s *ItemService) SetTask(id, updated string, n int, checked bool) (*Item, error) {
	ctx := s.ctx()
	it, err := s.a.c.Items.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.a.ts(it.Updated.Time) != updated {
		return nil, s.a.fail(ErrItemChanged, "items.err.changed")
	}
	body, err := s.a.render.ToggleTask(it.Body, n, checked)
	if err != nil {
		return nil, err
	}
	if body != it.Body {
		it.Body = body
		if err := s.a.c.Items.Save(ctx, it, ""); err != nil {
			return nil, err
		}
		s.a.changed()
	}
	return s.item(ctx, it), nil
}

// TaskEdit is where the editor ticks a box: the character at From (in
// UTF-16 code units, as the editor counts) becomes Insert.
type TaskEdit struct {
	From   int    `json:"from"`
	Insert string `json:"insert"`
}

// PreviewTask finds task-list box n of an editor's Life Markdown text, as
// Preview numbers it, and says which character to change to tick it
// (checked) or untick it; nil when it is already as asked.
func (s *ItemService) PreviewTask(content string, n int, checked bool) (*TaskEdit, error) {
	body := previewBody(content)
	off := strings.LastIndex(content, body) // the body is the text's last part
	if body == "" || off < 0 {
		return nil, render.ErrNoTask
	}
	boxes := s.a.render.TaskBoxes(body)
	if n < 0 || n >= len(boxes) {
		return nil, render.ErrNoTask
	}
	if boxes[n].Checked == checked {
		return nil, nil
	}
	in := " "
	if checked {
		in = "x"
	}
	return &TaskEdit{From: utf16Len(content[:off+boxes[n].Offset]), Insert: in}, nil
}

// utf16Len is the length of s in UTF-16 code units.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// previewBody is the body Preview renders.
func previewBody(content string) string {
	if p, err := doc.Parse([]byte(content), model.TypeNote); err == nil {
		return p.Item.Body
	}
	return stripFrontmatter(content)
}

func stripFrontmatter(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if rest, ok := strings.CutPrefix(s, "---\n"); ok {
		if _, body, ok := strings.Cut(rest, "\n---\n"); ok {
			return body
		}
	}
	return s
}

// LinkedObject is one end of a link, for the backlinks panel.
type LinkedObject struct {
	Ref   string `json:"ref"`
	ID    string `json:"id"`   // the object's ID, to open it; "" = missing
	Kind  string `json:"kind"` // item type, or event, task, journal, contact; "" = missing
	Title string `json:"title"`
	Via   string `json:"via"` // explicit | wikilink | project
}

// Backlinks lists the items and journal entries that link to ref: an item
// ID, a dav: ref, or a DAV object's ID (its links name it by dav: ref).
func (s *ItemService) Backlinks(ref string) ([]LinkedObject, error) {
	ctx := s.ctx()
	ls, err := s.a.c.DB.Backlinks(ctx, s.a.refOf(ctx, ref))
	if err != nil {
		return nil, err
	}
	out := []LinkedObject{}
	for _, l := range ls {
		kind, title := s.a.describe(ctx, l.Src)
		out = append(out, LinkedObject{Ref: l.Src, ID: l.Src, Kind: kind, Title: title, Via: l.Kind})
	}
	return out, nil
}

// Outgoing lists what an item links to; missing targets have Kind "".
func (s *ItemService) Outgoing(id string) ([]LinkedObject, error) {
	ctx := s.ctx()
	ls, err := s.a.c.DB.Outgoing(ctx, id)
	if err != nil {
		return nil, err
	}
	out := []LinkedObject{}
	for _, l := range ls {
		lo := LinkedObject{Ref: l.Dst, Title: l.Dst, Via: l.Kind}
		if r, err := model.ParseRef(l.Dst); err == nil {
			if id, k, t, ok := s.a.resolveRef(ctx, r); ok {
				lo.ID, lo.Kind, lo.Title = id, k, t
			}
		}
		out = append(out, lo)
	}
	return out, nil
}

// Complete suggests items whose title contains text, for `[[` completion.
func (s *ItemService) Complete(text string, limit int) ([]ItemSummary, error) {
	ctx := s.ctx()
	if limit <= 0 {
		limit = 10
	}
	list, err := s.a.c.DB.Items(ctx, store.ItemFilter{TitleLike: strings.TrimSpace(text), Limit: limit, Archived: store.ArchivedInclude})
	if err != nil {
		return nil, err
	}
	nb, title := s.notebooks(ctx), s.a.linkTitles(ctx)
	out := []ItemSummary{}
	for _, it := range list {
		sum := s.summary(it, nb, title)
		if sum.Board {
			// The gallery shows each board's picture (decision 0108).
			if pic, err := s.a.c.Items.BoardPicture(ctx, it.ID); err == nil && pic != nil {
				sum.Picture = pic.ID
			}
		}
		out = append(out, sum)
	}
	return out, nil
}

// Collection is a notebook, calendar or address book.
type Collection struct {
	ID      string `json:"id"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Color   string `json:"color,omitempty"`
	Default bool   `json:"default,omitempty"` // the default for what the list is about (decision 0033)
}

func collectionOf(c *model.Collection) Collection {
	name := c.DisplayName
	if name == "" {
		name = c.Slug
	}
	return Collection{ID: c.ID, Slug: c.Slug, Name: name, Color: c.Color}
}

// Notebooks lists the notebooks.
func (s *ItemService) Notebooks() ([]Collection, error) {
	return s.a.collectionsFor(collections.Notebook)
}

// Tag is a tag with the number of live items carrying it.
type Tag struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Tags lists every tag.
func (s *ItemService) Tags() ([]Tag, error) {
	ts, err := s.a.c.DB.Tags(s.ctx())
	if err != nil {
		return nil, err
	}
	out := []Tag{}
	for _, t := range ts {
		out = append(out, Tag{Name: t.Tag, Count: t.Count})
	}
	return out, nil
}

// Category is a category and how many items of a type have it.
type Category struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Categories lists the categories of items of type t, or of every type
// with categories when t is "" (decisions 0041, 0080).
func (s *ItemService) Categories(t string) ([]Category, error) {
	var types []model.ItemType
	if t != "" {
		if !model.Categorized(model.ItemType(t)) {
			return nil, &model.ValidationError{Field: "type", Msg: fmt.Sprintf("%ss have no category", t)}
		}
		types = []model.ItemType{model.ItemType(t)}
	}
	cs, err := s.a.c.DB.Categories(s.ctx(), types...)
	if err != nil {
		return nil, err
	}
	out := []Category{}
	for _, c := range cs {
		out = append(out, Category{Name: c.Category, Count: c.Count})
	}
	return out, nil
}

// CategoryNode is a level of the category tree (decision 0081).
type CategoryNode struct {
	Name     string         `json:"name"`  // this level: "Tools"
	Path     string         `json:"path"`  // the whole category: "Software / Tools"
	Count    int            `json:"count"` // items in exactly this category
	Total    int            `json:"total"` // items in it and below
	Empty    bool           `json:"empty"` // made on this device, holding no item yet
	Children []CategoryNode `json:"children"`
}

func categoryType(t string) (model.ItemType, error) {
	if !model.Categorized(model.ItemType(t)) {
		return "", &model.ValidationError{Field: "type", Msg: fmt.Sprintf("%ss have no category", t)}
	}
	return model.ItemType(t), nil
}

// CategoryTree is the category tree of items of type t, with this device's
// empty categories (decision 0081).
func (s *ItemService) CategoryTree(t string) ([]CategoryNode, error) {
	typ, err := categoryType(t)
	if err != nil {
		return nil, err
	}
	tree, err := s.a.c.Items.Categories(s.ctx(), typ)
	if err != nil {
		return nil, err
	}
	var conv func(ns []*items.CategoryNode) []CategoryNode
	conv = func(ns []*items.CategoryNode) []CategoryNode {
		out := make([]CategoryNode, 0, len(ns))
		for _, n := range ns {
			out = append(out, CategoryNode{Name: n.Name, Path: n.Path, Count: n.Count, Total: n.Total, Empty: n.Empty, Children: conv(n.Children)})
		}
		return out
	}
	return conv(tree), nil
}

// AddCategory makes an empty category on this device; false when it
// exists already.
func (s *ItemService) AddCategory(t, category string) (bool, error) {
	typ, err := categoryType(t)
	if err != nil {
		return false, err
	}
	return s.a.c.Items.AddCategory(s.ctx(), typ, category)
}

// MoveCategory renames or moves a category with its lower levels, as
// `life <type> categories mv` does; it returns how many items changed.
func (s *ItemService) MoveCategory(t, from, to string) (int, error) {
	typ, err := categoryType(t)
	if err != nil {
		return 0, err
	}
	n, err := s.a.c.Items.MoveCategory(s.ctx(), typ, from, to)
	if err == nil && n > 0 {
		s.a.changed()
	}
	return n, err
}

// RemoveCategory removes a category; its items go to category to ("" =
// none) with its lower levels, as `life <type> categories rm` does.
func (s *ItemService) RemoveCategory(t, category, to string) (int, error) {
	typ, err := categoryType(t)
	if err != nil {
		return 0, err
	}
	n, err := s.a.c.Items.RemoveCategory(s.ctx(), typ, category, to)
	if err == nil && n > 0 {
		s.a.changed()
	}
	return n, err
}

// SetMany applies `set` expressions to several items at once, all or none
// (the selection's actions, decision 0082); it returns how many changed.
func (s *ItemService) SetMany(ids []string, exprs []string) (int, error) {
	n, err := s.a.c.Items.SetMany(s.ctx(), ids, exprs)
	if err == nil && n > 0 {
		s.a.changed()
	}
	return n, err
}

// DeleteMany deletes several items at once, all or none.
func (s *ItemService) DeleteMany(ids []string) error {
	if err := s.a.c.Items.DeleteMany(s.ctx(), ids); err != nil {
		return err
	}
	for _, id := range ids {
		s.a.dropBuffer(id)
	}
	s.a.changed()
	return nil
}

// Editing in the app's editor (decision 0031).

// SubmitResult is how saving an editor's text ended.
type SubmitResult struct {
	Outcome      string   `json:"outcome"` // saved | no changes | aborted | invalid
	ID           string   `json:"id"`
	Error        string   `json:"error,omitempty"` // invalid: what to fix; the text is kept
	Field        string   `json:"field,omitempty"`
	Merged       bool     `json:"merged"`    // the object changed meanwhile; the edit was merged
	Conflicts    []string `json:"conflicts"` // fields or properties changed on both sides (the other value kept)
	ConflictCopy string   `json:"conflict_copy,omitempty"`
}

// Edit opens an item in the app's editor. If an edit of it is already in
// progress (left by a crash, or open elsewhere), that is returned or
// refused with the program that has it.
func (s *ItemService) Edit(id string) (*editflow.Draft, error) {
	it, err := s.a.c.Items.Get(s.ctx(), id)
	if err != nil {
		return nil, err
	}
	return s.a.begin(it.ID, func() (editflow.Draft, error) { return s.a.c.Flow.Begin(s.ctx(), it) })
}

// New opens a new item of type t (from the user's template) in the editor;
// it is created when the text is submitted with changes.
func (s *ItemService) New(t, notebook string) (*editflow.Draft, error) {
	typ, err := model.ParseItemType(t)
	if err != nil {
		return nil, err
	}
	it, slug, err := s.a.c.NewItem(typ)
	if err != nil {
		return nil, err
	}
	if notebook != "" {
		slug = notebook
	}
	d, err := s.a.c.Flow.BeginNew(it, slug)
	return &d, err
}

// OpenExternal edits an item in the external editor (app.editor) and waits
// for it to close.
func (s *ItemService) OpenExternal(id string) (*SubmitResult, error) {
	if !s.a.opts.Platform.ExternalEditor {
		return nil, ErrNotOnPlatform
	}
	it, err := s.a.c.Items.Get(s.ctx(), id)
	if err != nil {
		return nil, err
	}
	res, err := s.a.c.Flow.Edit(s.ctx(), it)
	return s.a.submitResult(id, res, err)
}

// begin starts an edit, or returns the buffer of one already in progress.
func (a *App) begin(id string, start func() (editflow.Draft, error)) (*editflow.Draft, error) {
	d, err := start()
	if errors.Is(err, editflow.ErrInProgress) {
		d, err = a.c.Flow.Draft(id)
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// Drafts lists edits in progress: buffers this app has open, and leftovers
// from a crash (life recover lists the same).
//
// The buffer of an item or DAV object deleted since (by the CLI, or by a
// sync) is removed when it holds no change; with changes it stays listed,
// so typed text is never lost.
func (s *ItemService) Drafts() ([]editflow.Pending, error) {
	ps, err := s.a.c.Flow.Buffers.List()
	out := []editflow.Pending{}
	for _, p := range ps {
		if !p.Changed && p.InUse == nil && s.a.gone(s.ctx(), p) {
			s.a.dropBuffer(p.ID)
			continue
		}
		out = append(out, p)
	}
	return out, err
}

// gone reports whether the item or DAV object of an edit buffer was deleted.
func (a *App) gone(ctx context.Context, p editflow.Pending) bool {
	if p.New {
		return false
	}
	var err error
	if p.Kind != "" {
		_, err = a.c.DB.DavByID(ctx, p.ID)
	} else {
		_, err = a.c.Items.Get(ctx, p.ID)
	}
	return errors.Is(err, store.ErrNotFound)
}

// dropBuffer removes the edit buffer of a deleted item or DAV object, so it
// does not stay under "Edits in progress". A buffer another program has
// open (the CLI's editor) is left to it.
func (a *App) dropBuffer(id string) {
	if a.c.Flow.HasBuffer(id) {
		_ = a.c.Flow.Discard(id)
	}
}

// Draft returns the text of an edit in progress.
func (s *ItemService) Draft(id string) (*editflow.Draft, error) {
	d, err := s.a.c.Flow.Draft(id)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// Keep stores the editor's text in the buffer without saving it, so a crash
// loses nothing. The editor calls it as the user types.
func (s *ItemService) Keep(id, content string) error {
	return s.a.c.Flow.Keep(id, []byte(content))
}

// Submit saves the editor's text (items and DAV objects alike).
func (s *ItemService) Submit(id, content string) (*SubmitResult, error) {
	res, err := s.a.c.Flow.Submit(s.ctx(), id, []byte(content))
	return s.a.submitResult(id, res, err)
}

// Discard drops an edit in progress.
func (s *ItemService) Discard(id string) error { return s.a.c.Flow.Discard(id) }

func (a *App) submitResult(id string, res editflow.Result, err error) (*SubmitResult, error) {
	out := &SubmitResult{ID: id, Conflicts: []string{}}
	var ve *model.ValidationError
	if errors.As(err, &ve) {
		out.Outcome, out.Error, out.Field = "invalid", ve.Error(), ve.Field
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	out.Outcome, out.Merged = res.Outcome.String(), res.Merged
	for _, c := range res.Conflicts {
		out.Conflicts = append(out.Conflicts, c.Field)
	}
	out.Conflicts = append(out.Conflicts, res.Properties...)
	if res.ConflictCopy != nil {
		out.ConflictCopy = res.ConflictCopy.ID
	}
	if res.Outcome == editflow.Saved {
		a.changed()
	}
	return out, nil
}

// renderBody renders Markdown with wikilinks resolved against the database
// and shortcodes' attachments looked up there (decision 0037).
func (a *App) renderBody(body string) (string, error) {
	return a.render.HTML(body, a.renderOptions())
}

// renderOptions resolve wikilinks and describe attachments for the renderer.
func (a *App) renderOptions() render.Options {
	ctx := context.Background()
	return render.Options{
		Resolve: func(r model.Ref) (string, bool) {
			_, _, title, ok := a.resolveRef(ctx, r)
			return title, ok
		},
		AttachmentInfo: func(id string) (render.AttachmentMeta, bool) {
			m, err := a.c.DB.Attachment(ctx, id)
			if err != nil {
				return render.AttachmentMeta{}, false
			}
			return render.AttachmentMeta{Filename: m.Filename, MIME: m.MIME, Size: m.Size}, true
		},
	}
}

// resolveRef finds a link target: its ID, kind and title.
func (a *App) resolveRef(ctx context.Context, r model.Ref) (id, kind, title string, ok bool) {
	if !r.IsDav() {
		it, err := a.c.DB.Item(ctx, r.ItemID)
		if err != nil {
			return "", "", "", false
		}
		return it.ID, string(it.Type), it.DisplayTitle(), true
	}
	c, err := a.c.DB.CollectionBySlug(ctx, r.Kind, r.Slug)
	if err != nil {
		return "", "", "", false
	}
	objs, err := a.c.DB.FindDav(ctx, store.DavFilter{CollectionID: c.ID, UID: r.UID, Limit: 1})
	if err != nil || len(objs) == 0 {
		return "", "", "", false
	}
	return objs[0].ID, davKind(objs[0]), summaryOf(objs[0]), true
}

// Locate finds the object a wikilink names (an item ID or a dav: ref), so
// the app can open it; a DAV object's own ID (from a conflict or a search)
// is found too. A missing target has Kind "".
func (s *ItemService) Locate(ref string) (*LinkedObject, error) {
	r, err := model.ParseRef(ref)
	if err != nil {
		return nil, err
	}
	ctx := s.ctx()
	lo := &LinkedObject{Ref: ref, Title: ref}
	if id, k, t, ok := s.a.resolveRef(ctx, r); ok {
		lo.ID, lo.Kind, lo.Title = id, k, t
	} else if o, err := s.a.c.DB.DavByID(ctx, ref); err == nil && !r.IsDav() {
		lo.ID, lo.Kind, lo.Title = o.ID, davKind(o), summaryOf(o)
	}
	return lo, nil
}

// refOf is what links to an object name: a DAV object's ID becomes its
// dav: ref; anything else is returned as is.
func (a *App) refOf(ctx context.Context, s string) string {
	o, err := a.c.DB.DavByID(ctx, s)
	if err != nil {
		return s
	}
	c, err := a.c.DB.Collection(ctx, o.CollectionID)
	if err != nil {
		return s
	}
	return model.Ref{Kind: c.Kind, Slug: c.Slug, UID: o.UID}.String()
}

// describe names an object by ID: an item or a DAV object.
func (a *App) describe(ctx context.Context, id string) (kind, title string) {
	if it, err := a.c.DB.Item(ctx, id); err == nil {
		return string(it.Type), it.DisplayTitle()
	}
	if o, err := a.c.DB.DavByID(ctx, id); err == nil {
		return davKind(o), summaryOf(o)
	}
	return "", id
}

func davKind(o *model.DavObject) string {
	switch o.Component {
	case model.CompEvent:
		return "event"
	case model.CompTodo:
		return "task"
	case model.CompJournal:
		return "journal"
	}
	return "contact"
}

func summaryOf(o *model.DavObject) string {
	if o.Summary != nil && *o.Summary != "" {
		return *o.Summary
	}
	return "(untitled)"
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
