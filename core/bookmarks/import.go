package bookmarks

import (
	"context"
	"net/url"
	"strings"
	"time"

	"life/core/items"
	"life/core/model"
	"life/core/store"
)

// DefaultNotebook is the notebook imported bookmarks go to unless another is
// named; it is made when missing.
const DefaultNotebook = "bookmarks"

// Action is what an import does with one bookmark.
type Action string

const (
	ActionAdd       Action = "add"       // a new bookmark item
	ActionExists    Action = "exists"    // a bookmark with the same URL is saved already
	ActionDuplicate Action = "duplicate" // the source has the URL twice; the first one counts
	ActionFailed    Action = "failed"    // not a valid bookmark (Detail says why)
)

// Entry is one bookmark of an import and what was done with it.
type Entry struct {
	Action   Action `json:"action"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Category string `json:"category"`
	ID       string `json:"id,omitempty"` // the new item, or the one that has the URL
	Detail   string `json:"detail,omitempty"`
}

// Report is the result of an import.
type Report struct {
	Notebook   string  `json:"notebook"`
	DryRun     bool    `json:"dry_run"`
	Entries    []Entry `json:"entries"`
	Added      int     `json:"added"`
	Existing   int     `json:"existing"`
	Duplicates int     `json:"duplicates"`
	Failed     int     `json:"failed"`
}

// ImportOptions name the notebook (DefaultNotebook when empty) and whether
// anything is written.
type ImportOptions struct {
	Notebook string
	DryRun   bool
	Via      string // the new bookmarks' added_via: import:<browser> or import:file (SourceVia, decision 0119)
}

// SourceVia is the added_via of bookmarks imported from file (decision
// 0119): import:<browser> when file is a profile's bookmarks, else by its
// name (places.sqlite is Firefox's, Bookmarks the Chromium family's),
// else import:file.
func SourceVia(file string, profiles []Profile) string {
	for _, p := range profiles {
		if p.File != "" && p.File == file {
			return model.ViaImport + p.Browser.ID
		}
	}
	switch baseOf(file) {
	case "places.sqlite":
		return model.ViaImport + "firefox"
	case "Bookmarks":
		return model.ViaImport + "chromium"
	}
	return model.ViaImport + "file"
}

// baseOf is the last element of a slash or backslash path.
func baseOf(p string) string {
	p = strings.ReplaceAll(p, `\`, "/")
	return p[strings.LastIndex(p, "/")+1:]
}

// planned is an entry and, for an add, its item.
type planned struct {
	Entry
	item *model.Item
}

// Category is a bookmark's folder as a category: its levels joined, the
// deepest dropped while it is longer than a category may be.
func Category(folder []string) string {
	var levels []string
	for _, l := range folder {
		if l = folderName(l); l != "" {
			levels = append(levels, l)
		}
	}
	for len(levels) > 0 {
		c := model.NormalizeCategory(strings.Join(levels, " / "))
		if len(c) <= model.MaxCategory {
			return c
		}
		levels = levels[:len(levels)-1]
	}
	return ""
}

// site is the address of a web URL's site, "" for other URLs.
func site(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// ToItem is the new bookmark item of b, as an import makes it (decision
// 0113); browser sync makes its items the same way.
func ToItem(b Bookmark, now time.Time) (*model.Item, error) { return toItem(b, now) }

// toItem makes the bookmark item of b: title (the URL when it has none),
// url, site, category, tags and description as the body; its ID and created
// time from when it was added (now when unknown).
func toItem(b Bookmark, now time.Time) (*model.Item, error) {
	added := b.Added
	if added.IsZero() || added.After(now) {
		added = now
	}
	ts := model.Timestamp{Time: added.UTC().Truncate(time.Millisecond)}
	title := strings.Join(strings.Fields(b.Title), " ")
	if title == "" {
		title = b.URL
	}
	it := &model.Item{
		ID: model.NewIDAt(added), Type: model.TypeBookmark, Title: title, Tags: model.NormalizeTags(b.Tags),
		Links: []model.Ref{}, Extra: map[string]any{}, Body: strings.TrimSpace(b.Description),
		SchemaVer: model.SchemaVersion, Created: ts, Updated: ts,
		Meta: &model.BookmarkMeta{URL: strings.TrimSpace(b.URL), Site: site(strings.TrimSpace(b.URL)), Category: Category(b.Folder)},
	}
	if it.Tags == nil {
		it.Tags = []string{}
	}
	return it, it.Meta.Validate()
}

// plan decides what happens to each bookmark: saved already (by URLKey,
// against existing), the source's second copy of a URL, invalid, or added.
// It is pure; Import writes what it plans.
func plan(bms []Bookmark, existing map[string]string, now time.Time) []planned {
	seen := map[string]string{} // URL key -> the first entry's item ID
	out := make([]planned, 0, len(bms))
	for _, b := range bms {
		e := Entry{Title: strings.TrimSpace(b.Title), URL: strings.TrimSpace(b.URL), Category: Category(b.Folder)}
		key := items.URLKey(b.URL)
		if id, ok := existing[key]; ok {
			e.Action, e.ID = ActionExists, id
			out = append(out, planned{Entry: e})
			continue
		}
		if id, ok := seen[key]; ok {
			e.Action, e.ID = ActionDuplicate, id
			out = append(out, planned{Entry: e})
			continue
		}
		it, err := toItem(b, now)
		if err != nil {
			e.Action, e.Detail = ActionFailed, err.Error()
			out = append(out, planned{Entry: e})
			continue
		}
		seen[key] = it.ID
		e.Action, e.ID, e.Title = ActionAdd, it.ID, it.Title
		out = append(out, planned{Entry: e, item: it})
	}
	return out
}

// Import saves bookmarks as bookmark items in a notebook (made when
// missing), all in one transaction, each with its outbox row. A URL any
// bookmark already has (archived ones too) is not added again (decision
// 0113).
func Import(ctx context.Context, svc *items.Service, bms []Bookmark, opts ImportOptions) (*Report, error) {
	if opts.Notebook == "" {
		opts.Notebook = DefaultNotebook
	}
	all, err := svc.DB.Items(ctx, store.ItemFilter{Type: model.TypeBookmark, Archived: store.ArchivedInclude})
	if err != nil {
		return nil, err
	}
	existing := map[string]string{}
	for _, it := range all {
		if u := model.URLOf(it.Meta); u != "" {
			if _, ok := existing[items.URLKey(u)]; !ok {
				existing[items.URLKey(u)] = it.ID
			}
		}
	}
	now := time.Now().UTC()
	steps := plan(bms, existing, now)
	rep := &Report{Notebook: opts.Notebook, DryRun: opts.DryRun, Entries: make([]Entry, 0, len(steps))}
	for _, s := range steps {
		rep.Entries = append(rep.Entries, s.Entry)
		switch s.Action {
		case ActionAdd:
			rep.Added++
		case ActionExists:
			rep.Existing++
		case ActionDuplicate:
			rep.Duplicates++
		case ActionFailed:
			rep.Failed++
		}
	}
	if opts.DryRun || rep.Added == 0 {
		return rep, nil
	}
	err = svc.DB.Update(ctx, func(tx *store.Tx) error {
		nb, err := items.NotebookTx(tx, opts.Notebook, now)
		if err != nil {
			return err
		}
		for _, s := range steps {
			if s.item == nil {
				continue
			}
			s.item.CollectionID = nb.ID
			if opts.Via != "" {
				s.item.Meta.(*model.BookmarkMeta).AddedVia = opts.Via
			}
			if err := svc.SaveTx(tx, s.item, ""); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rep, nil
}

// Save saves a new or changed bookmark: in notebook slug, or when neither
// slug nor the item names one, in DefaultNotebook, made when missing — where
// imported bookmarks go too (decision 0114).
func Save(ctx context.Context, svc *items.Service, it *model.Item, slug string) error {
	if slug != "" || it.CollectionID != "" {
		return svc.Save(ctx, it, slug)
	}
	return svc.SaveIn(ctx, it, DefaultNotebook)
}

// FromItems turns bookmark items into bookmarks, for WriteHTML: the category
// gives the folder, the body the description.
func FromItems(its []*model.Item) []Bookmark {
	var out []Bookmark
	for _, it := range its {
		m, ok := it.Meta.(*model.BookmarkMeta)
		if !ok || m.URL == "" {
			continue
		}
		out = append(out, Bookmark{Title: it.Title, URL: m.URL, Folder: model.CategoryLevels(m.Category),
			Tags: it.Tags, Description: it.Body, Added: it.Created.Time, Modified: it.Updated.Time})
	}
	return out
}
