package site

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"life/core/doc"
	"life/core/model"
	"life/core/store"
)

// Page is a published item and where it goes.
type Page struct {
	Item    *model.Item
	Section string // section name
	Slug    string // the page bundle's folder, unique in its section
}

// URL is the page's path from the site root: /<section>/<slug>/.
func (p Page) URL() string { return "/" + p.Section + "/" + p.Slug + "/" }

// Selection is what a build publishes.
type Selection struct {
	Pages []Page
	// Elsewhere are items marked published whose notebook feeds no
	// section: reported, never published.
	Elsewhere []*model.Item
}

// Select finds the pages of the site: items marked published, live, in a
// notebook a section names. Archived items only where the section allows.
// The order is stable: by section (config order), then created, then ID.
func Select(ctx context.Context, db *store.DB, c *Config) (*Selection, error) {
	nbSection := map[string]Section{} // notebook ID → section
	for _, s := range c.Sections {
		for _, slug := range s.Notebooks {
			col, err := db.CollectionBySlug(ctx, model.KindNotebook, slug)
			if errors.Is(err, store.ErrNotFound) {
				return nil, &model.ValidationError{Field: ConfigName, Msg: fmt.Sprintf("section %q: no notebook %q", s.Name, slug)}
			}
			if err != nil {
				return nil, err
			}
			nbSection[col.ID] = s
		}
	}
	all, err := db.Items(ctx, store.ItemFilter{Archived: store.ArchivedInclude, Sort: "created"})
	if err != nil {
		return nil, err
	}
	sel := &Selection{}
	bySection := map[string][]*model.Item{}
	for _, it := range all {
		if !IsPublished(it) {
			continue
		}
		s, ok := nbSection[it.CollectionID]
		if !ok {
			sel.Elsewhere = append(sel.Elsewhere, it)
			continue
		}
		if it.Archived && !s.IncludeArchived {
			continue
		}
		bySection[s.Name] = append(bySection[s.Name], it)
	}
	for _, s := range c.Sections {
		its := bySection[s.Name]
		slices.SortFunc(its, func(a, b *model.Item) int {
			if c := a.Created.Compare(b.Created.Time); c != 0 {
				return c
			}
			return strings.Compare(a.ID, b.ID)
		})
		used := map[string]bool{}
		for _, it := range its {
			slug := PageSlug(it)
			if used[slug] {
				slug += "-" + strings.ToLower(it.ID[len(it.ID)-6:])
			}
			used[slug] = true
			sel.Pages = append(sel.Pages, Page{Item: it, Section: s.Name, Slug: slug})
		}
	}
	return sel, nil
}

// PageSlug is the page folder name: the extra key `slug` when it is a valid
// one, else the title's slug, else the lower-cased ID.
func PageSlug(it *model.Item) string {
	if s, ok := it.Extra["slug"].(string); ok && sectionName.MatchString(s) {
		return s
	}
	if s := doc.Slug(it.DisplayTitle()); s != "" && s != "untitled" {
		return s
	}
	return strings.ToLower(it.ID)
}
