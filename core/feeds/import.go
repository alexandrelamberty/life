package feeds

import (
	"context"
	"strings"
	"time"

	"life/core/items"
	"life/core/model"
	"life/core/store"
)

// DefaultNotebook is the notebook new feeds go to unless another is named;
// it is made when missing.
const DefaultNotebook = "feeds"

// Action is what an import does with one feed.
type Action string

const (
	ActionAdd       Action = "add"       // a new feed item
	ActionExists    Action = "exists"    // a feed with the same URL is there already
	ActionDuplicate Action = "duplicate" // the file has the URL twice; the first one counts
	ActionFailed    Action = "failed"    // not a valid feed (Detail says why)
)

// ImportEntry is one feed of an import and what was done with it.
type ImportEntry struct {
	Action   Action `json:"action"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Category string `json:"category"`
	ID       string `json:"id,omitempty"` // the new item, or the one that has the URL
	Detail   string `json:"detail,omitempty"`
}

// Report is the result of an import.
type Report struct {
	Notebook   string        `json:"notebook"`
	DryRun     bool          `json:"dry_run"`
	Entries    []ImportEntry `json:"entries"`
	Added      int           `json:"added"`
	Existing   int           `json:"existing"`
	Duplicates int           `json:"duplicates"`
	Failed     int           `json:"failed"`
}

// ImportOptions name the notebook (DefaultNotebook when empty) and whether
// anything is written.
type ImportOptions struct {
	Notebook string
	DryRun   bool
}

// Category is a folder path as a category: its levels joined, the deepest
// dropped while it is longer than a category may be.
func Category(folder []string) string {
	var levels []string
	for _, l := range folder {
		if l = strings.TrimSpace(strings.ReplaceAll(l, "/", "-")); l != "" {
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

// ToItem makes the feed item of an outline: title (the URL when it has
// none), url, site, category, the description as the body. Its kind is
// left for the first read to tell.
func ToItem(o Outline, now time.Time) (*model.Item, error) {
	ts := model.Timestamp{Time: now.UTC().Truncate(time.Millisecond)}
	title := clean(o.Title)
	u := strings.TrimSpace(o.URL)
	if title == "" {
		title = u
	}
	site := webURL(nil, o.Site)
	it := &model.Item{
		ID: model.NewIDAt(now), Type: model.TypeFeed, Title: title, Tags: []string{}, Links: []model.Ref{},
		Extra: map[string]any{}, Body: strings.TrimSpace(o.Description), SchemaVer: model.SchemaVersion,
		Created: ts, Updated: ts,
		Meta: &model.FeedMeta{URL: u, Site: site, Category: Category(o.Folder)},
	}
	if u == "" {
		return it, &model.ValidationError{Field: "url", Msg: "missing"}
	}
	return it, it.Meta.Validate()
}

type planned struct {
	ImportEntry
	item *model.Item
}

// plan decides what happens to each outline: there already (by URLKey,
// against existing), the file's second copy of a URL, invalid, or added.
// It is pure; Import writes what it plans.
func plan(os []Outline, existing map[string]string, now time.Time) []planned {
	seen := map[string]string{}
	out := make([]planned, 0, len(os))
	for i, o := range os {
		e := ImportEntry{Title: clean(o.Title), URL: strings.TrimSpace(o.URL), Category: Category(o.Folder)}
		key := items.URLKey(e.URL)
		if id, ok := existing[key]; ok && e.URL != "" {
			e.Action, e.ID = ActionExists, id
			out = append(out, planned{ImportEntry: e})
			continue
		}
		if id, ok := seen[key]; ok && e.URL != "" {
			e.Action, e.ID = ActionDuplicate, id
			out = append(out, planned{ImportEntry: e})
			continue
		}
		// One millisecond apart, so the IDs keep the file's order.
		it, err := ToItem(o, now.Add(time.Duration(i)*time.Millisecond))
		if err != nil {
			e.Action, e.Detail = ActionFailed, err.Error()
			out = append(out, planned{ImportEntry: e})
			continue
		}
		seen[key] = it.ID
		e.Action, e.ID, e.Title = ActionAdd, it.ID, it.Title
		out = append(out, planned{ImportEntry: e, item: it})
	}
	return out
}

// Import saves the outlines as feed items in a notebook (made when
// missing), all in one transaction, each with its outbox row. A URL any
// feed already has (archived ones too) is not added again.
func Import(ctx context.Context, svc *items.Service, os []Outline, opts ImportOptions) (*Report, error) {
	if opts.Notebook == "" {
		opts.Notebook = DefaultNotebook
	}
	existing, err := urls(ctx, svc)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	steps := plan(os, existing, now)
	rep := &Report{Notebook: opts.Notebook, DryRun: opts.DryRun, Entries: make([]ImportEntry, 0, len(steps))}
	for _, s := range steps {
		rep.Entries = append(rep.Entries, s.ImportEntry)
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

// urls maps the URL key of every feed (archived ones too) to its item.
func urls(ctx context.Context, svc *items.Service) (map[string]string, error) {
	all, err := svc.DB.Items(ctx, store.ItemFilter{Type: model.TypeFeed, Archived: store.ArchivedInclude})
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, it := range all {
		if u := model.URLOf(it.Meta); u != "" {
			if _, ok := out[items.URLKey(u)]; !ok {
				out[items.URLKey(u)] = it.ID
			}
		}
	}
	return out, nil
}

// Save saves a new or changed feed: in notebook slug, or when neither slug
// nor the item names one, in DefaultNotebook, made when missing.
func Save(ctx context.Context, svc *items.Service, it *model.Item, slug string) error {
	if slug != "" || it.CollectionID != "" {
		return svc.Save(ctx, it, slug)
	}
	return svc.SaveIn(ctx, it, DefaultNotebook)
}

// Fill sets what discovery found on a feed item: its url (where the feed
// is), kind and site, and the title when it has none or only its URL.
func Fill(it *model.Item, c Candidate) {
	m, ok := it.Meta.(*model.FeedMeta)
	if !ok {
		return
	}
	old := m.URL
	m.URL, m.Kind = c.URL, model.FeedKind(c.Kind)
	if c.Site != "" {
		m.Site = c.Site
	}
	if t := strings.TrimSpace(it.Title); (t == "" || t == old || t == c.URL) && c.Title != "" {
		it.Title = c.Title
	}
}

// FromItems turns feed items into outlines, for WriteOPML: the category
// gives the folder, the body's first paragraph the description.
func FromItems(its []*model.Item) []Outline {
	var out []Outline
	for _, it := range its {
		m, ok := it.Meta.(*model.FeedMeta)
		if !ok || m.URL == "" {
			continue
		}
		o := Outline{Title: it.Title, URL: m.URL, Site: m.Site, Description: clean(strings.SplitN(strings.TrimSpace(it.Body), "\n\n", 2)[0])}
		if m.Category != "" {
			for _, l := range strings.Split(m.Category, " / ") {
				o.Folder = append(o.Folder, strings.TrimSpace(l))
			}
		}
		out = append(out, o)
	}
	return out
}
