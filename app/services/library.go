package services

// The Bookmarks screen's library and triage (decision 0119): a page of
// bookmarks for any view, folder and filters, a bookmark opened in place,
// the triage card of an unsorted one with its suggestions, merging copies
// and fixing moved links.

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"life/core/bookmarks"
	"life/core/items"
	"life/core/model"
	"life/core/store"
)

// BookmarkQuery picks a page of the library.
type BookmarkQuery struct {
	View   string `json:"view"`   // all (""), unsorted, later, week, duplicates, broken, archived
	Folder string `json:"folder"` // a category; "" = every folder
	Exact  bool   `json:"exact"`  // the folder alone, not its subfolders
	Tag    string `json:"tag"`    // a tag; its child tags match too
	Site   string `json:"site"`   // a host (bookmarks.Host)
	Status string `json:"status"` // later, reading, read, none; "" = any
	Added  string `json:"added"`  // week, month, year; "" = any time
	// Query matches every word in the title, address, notes or folder,
	// case ignored; a word starting with # is a tag.
	Query    string `json:"query"`
	Notebook string `json:"notebook"` // a notebook's slug; "" = all
	Sort     string `json:"sort"`     // folder (default), title, site, added, tags, link, opened
	Desc     bool   `json:"desc"`
	Offset   int    `json:"offset"`
	Limit    int    `json:"limit"` // 0 = all
}

// BookmarkRow is one bookmark of the library.
type BookmarkRow struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	URL        string   `json:"url"`
	Host       string   `json:"host"`
	Category   string   `json:"category"`
	Folder     string   `json:"folder"` // the category's last level
	Tags       []string `json:"tags"`
	Created    string   `json:"created"`
	ReadStatus string   `json:"read_status"`
	AddedVia   string   `json:"added_via"`
	Archived   bool     `json:"archived"`
	Pinned     bool     `json:"pinned"`
	Duplicate  bool     `json:"duplicate"`
	Unsorted   bool     `json:"unsorted"`
	Link       string   `json:"link"` // the last check: ok, moved, gone, error, restricted, skipped; "" = never checked
	Code       int      `json:"code"`
	Broken     bool     `json:"broken"`
	FinalURL   string   `json:"final_url"` // where a moved link leads
	Opened     string   `json:"opened"`    // last opened from Life
	Excerpt    string   `json:"excerpt"`   // the first line of the notes
	// Preview: /preview/<id> may have the page's picture: the last check
	// found one, or the page was never checked and is checked when asked.
	Preview bool `json:"preview"`
}

// BookmarkPage is a page of the library.
type BookmarkPage struct {
	Rows    []BookmarkRow `json:"rows"`
	Total   int           `json:"total"`   // rows matching, on every page
	Folders int           `json:"folders"` // folders those rows are in
}

// LinkChecks is the state of the link checks (decision 0119).
type LinkChecks struct {
	Available bool   `json:"available"` // this device checks links (the desktop)
	Enabled   bool   `json:"enabled"`   // app.link_checks
	Running   bool   `json:"running"`
	Done      int    `json:"done"`  // of the run under way
	Total     int    `json:"total"` // of the run under way
	Last      string `json:"last"`  // when a run last ended
	Offline   bool   `json:"offline"`
}

// BookmarksOverview is the side column's numbers.
type BookmarksOverview struct {
	Views  map[string]int `json:"views"` // by view, archived included
	Tags   []Tag          `json:"tags"`  // the most used tags of live bookmarks
	Checks LinkChecks     `json:"checks"`
}

// topTags is how many tags the side column shows.
const topTags = 12

// library loads the bookmarks the view options show (decision 0119): those
// under a hidden root are left out of every list, view, count and triage.
func (s *BookmarkService) library(ctx context.Context) (*bookmarks.Library, error) {
	return bookmarks.LoadLibrary(ctx, s.a.c.DB, s.options(ctx).Hidden...)
}

// Overview counts the views and the most used tags.
func (s *BookmarkService) Overview() (*BookmarksOverview, error) {
	ctx := context.Background()
	l, err := s.library(ctx)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, r := range l.Rows {
		if r.Archived {
			continue
		}
		for _, t := range r.Tags {
			counts[t]++
		}
	}
	tags := make([]Tag, 0, len(counts))
	for n, c := range counts {
		tags = append(tags, Tag{Name: n, Count: c})
	}
	sort.Slice(tags, func(i, j int) bool {
		if tags[i].Count != tags[j].Count {
			return tags[i].Count > tags[j].Count
		}
		return tags[i].Name < tags[j].Name
	})
	if len(tags) > topTags {
		tags = tags[:topTags]
	}
	return &BookmarksOverview{Views: l.Counts(time.Now()), Tags: tags, Checks: s.checks.state()}, nil
}

// match reports whether r passes q's filters other than the view.
func (q BookmarkQuery) match(r *bookmarks.Row, notebook string, now time.Time) bool {
	if q.Folder != "" {
		f, c := strings.ToLower(q.Folder), strings.ToLower(r.Category)
		if c != f && (q.Exact || !strings.HasPrefix(c, f+" / ")) {
			return false
		}
	}
	if q.Tag != "" && !hasTag(r.Tags, q.Tag) {
		return false
	}
	if q.Site != "" && bookmarks.Host(r.URL) != strings.ToLower(q.Site) {
		return false
	}
	switch q.Status {
	case "later":
		if r.ReadStatus != model.ReadUnread {
			return false
		}
	case "reading", "read":
		if string(r.ReadStatus) != q.Status {
			return false
		}
	case "none":
		if r.ReadStatus != "" {
			return false
		}
	}
	if d := addedWithin[q.Added]; d > 0 && r.Created.Before(now.Add(-d)) {
		return false
	}
	if notebook != "" && r.Notebook != notebook {
		return false
	}
	for _, w := range strings.Fields(strings.ToLower(q.Query)) {
		if strings.HasPrefix(w, "#") && len(w) > 1 {
			if !hasTag(r.Tags, w[1:]) {
				return false
			}
			continue
		}
		if !strings.Contains(strings.ToLower(r.Title), w) && !strings.Contains(strings.ToLower(r.URL), w) &&
			!strings.Contains(strings.ToLower(r.Body), w) && !strings.Contains(strings.ToLower(r.Category), w) {
			return false
		}
	}
	return true
}

var addedWithin = map[string]time.Duration{"week": bookmarks.Week, "month": 31 * 24 * time.Hour, "year": 365 * 24 * time.Hour}

// hasTag reports whether tags has t or a child of it (dev matches dev/go).
func hasTag(tags []string, t string) bool {
	t = strings.ToLower(t)
	for _, x := range tags {
		x = strings.ToLower(x)
		if x == t || strings.HasPrefix(x, t+"/") {
			return true
		}
	}
	return false
}

// linkOrder sorts links worst first.
var linkOrder = map[string]int{"gone": 0, "error": 1, "moved": 2, "restricted": 3, "ok": 4, "skipped": 5, "": 6}

// less orders two rows by key: the key's value, then title, then ID.
func less(a, b *bookmarks.Row, key string) int {
	cmp := func(x, y string) int { return strings.Compare(strings.ToLower(x), strings.ToLower(y)) }
	c := 0
	switch key {
	case "title":
	case "site":
		c = cmp(bookmarks.Host(a.URL), bookmarks.Host(b.URL))
	case "added":
		c = a.Created.Compare(b.Created)
	case "tags":
		c = cmp(strings.Join(a.Tags, " "), strings.Join(b.Tags, " "))
		if (len(a.Tags) == 0) != (len(b.Tags) == 0) { // untagged last
			c = map[bool]int{true: 1, false: -1}[len(a.Tags) == 0]
		}
	case "link":
		c = linkOrder[a.State.Status] - linkOrder[b.State.Status]
	case "opened":
		c = strings.Compare(a.State.Opened, b.State.Opened)
	default: // folder
		c = cmp(a.Category, b.Category)
	}
	if c == 0 {
		c = cmp(a.Title, b.Title)
	}
	if c == 0 {
		c = strings.Compare(a.ID, b.ID)
	}
	return c
}

func (s *BookmarkService) row(r *bookmarks.Row) BookmarkRow {
	levels := model.CategoryLevels(r.Category)
	folder := ""
	if len(levels) > 0 {
		folder = levels[len(levels)-1]
	}
	excerpt, _, _ := strings.Cut(strings.TrimSpace(r.Body), "\n")
	tags := r.Tags
	if tags == nil {
		tags = []string{}
	}
	return BookmarkRow{
		ID: r.ID, Title: r.Title, URL: r.URL, Host: bookmarks.Host(r.URL), Category: r.Category, Folder: folder, Tags: tags,
		Created: s.a.ts(r.Created), ReadStatus: string(r.ReadStatus), AddedVia: r.AddedVia, Archived: r.Archived, Pinned: r.Pinned,
		Duplicate: r.Duplicate, Unsorted: bookmarks.Unsorted(r.Category), Link: r.State.Status, Code: r.State.Code,
		Broken: r.Broken(), FinalURL: r.State.FinalURL, Opened: stampLocal(s.a, r.State.Opened), Excerpt: excerpt,
		Preview: s.mayPreview(r),
	}
}

// mayPreview reports whether r may have a picture at /preview/<id>.
func (s *BookmarkService) mayPreview(r *bookmarks.Row) bool {
	return r.State.Image != "" || (r.State.Checked == "" && s.checksOn() && webURL(r.URL))
}

// stampLocal is a stored RFC 3339 time in the app's zone; "" stays "".
func stampLocal(a *App, s string) string {
	if s == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return ""
	}
	return a.ts(t)
}

// rows filters and sorts the library for q (no paging).
func (s *BookmarkService) rows(ctx context.Context, l *bookmarks.Library, q BookmarkQuery) ([]*bookmarks.Row, error) {
	if err := bookmarks.CheckView(q.View); err != nil {
		return nil, err
	}
	notebook := ""
	if q.Notebook != "" {
		c, err := s.a.c.DB.CollectionBySlug(ctx, model.KindNotebook, q.Notebook)
		if err != nil {
			return nil, err
		}
		notebook = c.ID
	}
	now := time.Now()
	var out []*bookmarks.Row
	for _, r := range l.Rows {
		if bookmarks.InView(r, q.View, now) && q.match(r, notebook, now) {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		c := less(out[i], out[j], q.Sort)
		if q.Desc {
			return c > 0
		}
		return c < 0
	})
	return out, nil
}

// Library returns a page of the bookmarks q picks (decision 0119).
func (s *BookmarkService) Library(q BookmarkQuery) (*BookmarkPage, error) {
	ctx := context.Background()
	l, err := s.library(ctx)
	if err != nil {
		return nil, err
	}
	rs, err := s.rows(ctx, l, q)
	if err != nil {
		return nil, err
	}
	folders := map[string]bool{}
	for _, r := range rs {
		folders[strings.ToLower(r.Category)] = true
	}
	page := &BookmarkPage{Rows: []BookmarkRow{}, Total: len(rs), Folders: len(folders)}
	from := min(max(q.Offset, 0), len(rs))
	to := len(rs)
	if q.Limit > 0 {
		to = min(from+q.Limit, len(rs))
	}
	for _, r := range rs[from:to] {
		page.Rows = append(page.Rows, s.row(r))
	}
	return page, nil
}

// BookmarkDetail is a bookmark opened in place.
type BookmarkDetail struct {
	Row         BookmarkRow    `json:"row"`
	Notebook    string         `json:"notebook"` // its name
	Body        string         `json:"body"`
	Description string         `json:"description"` // the page's, from the last check
	Preview     bool           `json:"preview"`     // the page may have a picture: /preview/<id> (as BookmarkRow.Preview)
	Checked     string         `json:"checked"`
	Error       string         `json:"error"`
	Links       []LinkedObject `json:"links"`     // what it links to
	Backlinks   []LinkedObject `json:"backlinks"` // what links to it
	Copies      []BookmarkRow  `json:"copies"`    // other bookmarks of the same address
}

// Detail returns the bookmark id with all this device knows of it.
func (s *BookmarkService) Detail(id string) (*BookmarkDetail, error) {
	ctx := context.Background()
	l, err := s.library(ctx)
	if err != nil {
		return nil, err
	}
	r := l.Row(id)
	if r == nil { // under a hidden root, opened by its link
		if l, err = bookmarks.LoadLibrary(ctx, s.a.c.DB); err != nil {
			return nil, err
		}
		if r = l.Row(id); r == nil {
			return nil, store.ErrNotFound
		}
	}
	d := &BookmarkDetail{Row: s.row(r), Notebook: s.a.Items.notebooks(ctx)[r.Notebook], Body: r.Body,
		Description: r.State.Description, Preview: s.mayPreview(r), Checked: stampLocal(s.a, r.State.Checked),
		Error: r.State.Error, Copies: []BookmarkRow{}}
	if d.Links, err = s.a.Items.Outgoing(id); err != nil {
		return nil, err
	}
	if d.Backlinks, err = s.a.Items.Backlinks(id); err != nil {
		return nil, err
	}
	for _, o := range l.Rows {
		if o.ID != id && !o.Archived && r.Key != "" && o.Key == r.Key {
			d.Copies = append(d.Copies, s.row(o))
		}
	}
	return d, nil
}

// TriageCard is an unsorted bookmark with what helps file it.
type TriageCard struct {
	Detail   BookmarkDetail `json:"detail"`
	Folders  []string       `json:"folders"`   // suggested, best first (keys 1–3)
	Tags     []string       `json:"tags"`      // suggested tags it does not have
	SameSite []BookmarkRow  `json:"same_site"` // sorted bookmarks of its site, a few
	Similar  []BookmarkRow  `json:"similar"`   // unsorted ones to file with it
}

// sameSiteShown caps the same-site bookmarks a triage card shows.
const sameSiteShown = 3

// triageAhead is how many of the next unsorted bookmarks a triage card
// has checked ahead, so their pictures are there when reached.
const triageAhead = 3

// Triage returns the triage card of bookmark id (decision 0119): suggested
// folders and tags, sorted bookmarks of the same site, and the other
// unsorted ones that can be filed with it.
func (s *BookmarkService) Triage(id string) (*TriageCard, error) {
	ctx := context.Background()
	d, err := s.Detail(id)
	if err != nil {
		return nil, err
	}
	l, err := s.library(ctx)
	if err != nil {
		return nil, err
	}
	r := l.Row(id)
	if r == nil {
		return nil, store.ErrNotFound
	}
	x := bookmarks.NewIndex(l.Saved())
	card := &TriageCard{Detail: *d, Folders: x.Folders(r.Saved, 3), Tags: x.Tags(r.Saved, 4), SameSite: []BookmarkRow{}, Similar: []BookmarkRow{}}
	if card.Folders == nil {
		card.Folders = []string{}
	}
	if card.Tags == nil {
		card.Tags = []string{}
	}
	host := bookmarks.Host(r.URL)
	var queue []bookmarks.Saved
	now := time.Now()
	for _, o := range l.Rows {
		if o.ID == id || o.Archived {
			continue
		}
		if bookmarks.InView(o, bookmarks.ViewUnsorted, now) {
			queue = append(queue, o.Saved)
		} else if host != "" && bookmarks.Host(o.URL) == host && o.Key != r.Key && len(card.SameSite) < sameSiteShown {
			card.SameSite = append(card.SameSite, s.row(o))
		}
	}
	for _, sid := range x.Similar(r.Saved, queue) {
		card.Similar = append(card.Similar, s.row(l.Row(sid)))
	}
	// The next cards' pages, checked ahead when they never were.
	// Triage shows the queue oldest first.
	byAge := slices.Clone(queue)
	slices.SortStableFunc(byAge, func(a, b bookmarks.Saved) int { return a.Created.Compare(b.Created) })
	var ahead []string
	for _, q := range byAge {
		if o := l.Row(q.ID); o != nil && o.State.Checked == "" && webURL(o.URL) {
			ahead = append(ahead, o.URL)
			if len(ahead) == triageAhead {
				break
			}
		}
	}
	s.warm(ahead)
	return card, nil
}

// Opened records that bookmarks were opened from Life (the page opens the
// address itself): "Visited" in the library, "Never opened" in triage.
func (s *BookmarkService) Opened(ids []string) error {
	ctx := context.Background()
	now := time.Now()
	for _, id := range ids {
		it, err := s.a.c.DB.Item(ctx, id)
		if err != nil {
			return err
		}
		if u := model.URLOf(it.Meta); u != "" {
			if err := s.a.c.DB.MarkOpened(ctx, items.URLKey(u), now); err != nil {
				return err
			}
		}
	}
	return nil
}

// Merge merges copies of one address into keep (decision 0119): their
// tags, links and notes go to keep, they are deleted.
func (s *BookmarkService) Merge(keep string, ids []string) (*Item, error) {
	ctx := context.Background()
	it, err := bookmarks.MergeInto(ctx, s.a.c.Items, keep, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if id != keep {
			s.a.dropBuffer(id)
		}
	}
	s.a.changed()
	return s.a.Items.item(ctx, it), nil
}

// FixURL gives a moved bookmark the address it now leads to (the last
// check's). Refused when another bookmark has that address: merge them.
func (s *BookmarkService) FixURL(id string) (*Item, error) {
	ctx := context.Background()
	it, err := s.a.c.DB.Item(ctx, id)
	if err != nil {
		return nil, err
	}
	st, err := s.a.c.DB.BookmarkState(ctx, items.URLKey(model.URLOf(it.Meta)))
	if err != nil {
		return nil, err
	}
	if st.Status != string(bookmarks.LinkMoved) || st.FinalURL == "" {
		return nil, &model.ValidationError{Field: "url", Msg: "the link has not moved"}
	}
	if found, err := s.a.c.Items.ByURL(ctx, model.TypeBookmark, st.FinalURL, id); err != nil {
		return nil, err
	} else if found != nil {
		return nil, &model.ValidationError{Field: "url", Msg: "another bookmark has " + st.FinalURL + ": " + found.Title}
	}
	exprs := []string{"url=" + st.FinalURL}
	if site := siteOf(st.FinalURL); site != "" {
		exprs = append(exprs, "site="+site)
	}
	out, err := s.a.Items.Set(id, exprs)
	if err != nil {
		return nil, err
	}
	// The new address answered in that check.
	_ = s.a.c.DB.PutLinkCheck(ctx, items.URLKey(st.FinalURL), store.LinkCheck{Status: string(bookmarks.LinkOK), Code: st.Code,
		Description: st.Description, Image: st.Image}, time.Now())
	return out, nil
}

// TriageGroup is unsorted bookmarks that share their best folder.
type TriageGroup struct {
	Folder string        `json:"folder"` // "" = no suggestion
	Rows   []BookmarkRow `json:"rows"`
}

// TriageGroups puts the unsorted bookmarks in groups by their best
// suggested folder, for filing many at once (triage's Batch mode): the
// biggest groups first, then by folder; the bookmarks without a suggestion
// last. Each group's bookmarks are oldest first.
func (s *BookmarkService) TriageGroups() ([]TriageGroup, error) {
	ctx := context.Background()
	l, err := s.library(ctx)
	if err != nil {
		return nil, err
	}
	x := bookmarks.NewIndex(l.Saved())
	queue := l.View(bookmarks.ViewUnsorted, time.Now())
	sort.SliceStable(queue, func(i, j int) bool { return less(queue[i], queue[j], "added") < 0 })
	by := map[string]*TriageGroup{}
	var order []string
	for _, r := range queue {
		folder := ""
		if f := x.Folders(r.Saved, 1); len(f) > 0 {
			folder = f[0]
		}
		g := by[folder]
		if g == nil {
			g = &TriageGroup{Folder: folder, Rows: []BookmarkRow{}}
			by[folder] = g
			order = append(order, folder)
		}
		g.Rows = append(g.Rows, s.row(r))
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := by[order[i]], by[order[j]]
		if (a.Folder == "") != (b.Folder == "") {
			return b.Folder == ""
		}
		if len(a.Rows) != len(b.Rows) {
			return len(a.Rows) > len(b.Rows)
		}
		return strings.ToLower(a.Folder) < strings.ToLower(b.Folder)
	})
	out := make([]TriageGroup, 0, len(order))
	for _, f := range order {
		out = append(out, *by[f])
	}
	return out, nil
}
