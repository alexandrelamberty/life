package site

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"life/core/doc"
	"life/core/items"
	"life/core/model"
	"life/core/store"
)

// Page is a published item and where it goes.
type Page struct {
	Item    *model.Item
	Section string // section name; "" = the root of a one-site layout (a page item)
	Slug    string // the page bundle's folder, unique in its section
	// Dir is the page's path from the root of the Hugo site that holds it,
	// without slashes around it: <section>/<slug> for an item, a page
	// item's place (decision 0129), "" for the site's home page.
	Dir string
	// Index: a section's own page (or the home page), a branch bundle
	// (_index.md) rather than a leaf (index.md).
	Index bool
}

// URL is the page's path from its site's root: /<section>/<slug>/.
func (p Page) URL() string {
	if d := p.dir(); d != "" {
		return "/" + d + "/"
	}
	return "/"
}

// dir is Dir, or <section>/<slug> for an item page made without it.
func (p Page) dir() string {
	if p.Dir == "" && !p.Index && p.Slug != "" {
		return strings.TrimPrefix(p.Section+"/"+p.Slug, "/")
	}
	return p.Dir
}

// file is the page's Markdown file name in its folder.
func (p Page) file() string {
	if p.Index {
		return "_index.md"
	}
	return "index.md"
}

// Selection is what a build publishes.
type Selection struct {
	Pages []Page
	// Elsewhere are items marked published that no section takes, and
	// pages whose section does not exist or whose place another page took:
	// reported, never published.
	Elsewhere []*model.Item
	// Scheduled are website items published on a later day: left out
	// until the first build on or after that day (decision 0127), soonest
	// first.
	Scheduled []*model.Item
}

// Select finds the pages of the site: items on the site (OnSite), live, in the
// first section whose types and notebooks match (archived items only where
// that section allows). The order is stable: by section (config order),
// then created, then ID.
func Select(ctx context.Context, db *store.DB, c *Config) (*Selection, error) {
	slugs := map[string]string{} // notebook ID → slug
	cols, err := db.Collections(ctx, model.KindNotebook)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, col := range cols {
		slugs[col.ID] = col.Slug
		known[col.Slug] = true
	}
	for _, s := range c.Sections {
		for _, slug := range s.Notebooks {
			if !known[slug] {
				return nil, &model.ValidationError{Field: ConfigName, Msg: fmt.Sprintf("section %q: no notebook %q", s.Name, slug)}
			}
		}
	}
	all, err := db.Items(ctx, store.ItemFilter{Archived: store.ArchivedInclude, Sort: "created"})
	if err != nil {
		return nil, err
	}
	sel := &Selection{}
	bySection := map[string][]*model.Item{}
	var pageItems []*model.Item
	today := c.today()
	for _, it := range all {
		if w, ok := it.Meta.(model.WebMeta); ok && w.Web().IsScheduled(today) && !it.Archived {
			sel.Scheduled = append(sel.Scheduled, it)
		}
		if !OnSite(it, today) {
			continue
		}
		if it.Type == model.TypePage {
			if !it.Archived { // an archived page is off the site
				pageItems = append(pageItems, it)
			}
			continue
		}
		i := slices.IndexFunc(c.Sections, func(s Section) bool { return s.Matches(it.Type, items.IsBoard(it), slugs[it.CollectionID]) })
		if i < 0 {
			sel.Elsewhere = append(sel.Elsewhere, it)
			continue
		}
		s := c.Sections[i]
		if it.Archived && !s.IncludeArchived {
			continue
		}
		bySection[s.Name] = append(bySection[s.Name], it)
	}
	slices.SortStableFunc(sel.Scheduled, func(a, b *model.Item) int {
		return strings.Compare(string(a.Meta.(model.WebMeta).Web().Published), string(b.Meta.(model.WebMeta).Web().Published))
	})
	// Pages first, oldest first: they choose their place (the first page
	// keeps a place two want), and an item's slug gives way.
	slices.SortFunc(pageItems, byCreated)
	used := map[string]map[string]bool{} // section → first path levels taken
	placed := map[string]bool{}          // section + "/" + dir
	for _, it := range pageItems {
		p, ok := placePage(c, it)
		if !ok || placed[p.Section+"/"+p.Dir] {
			sel.Elsewhere = append(sel.Elsewhere, it)
			continue
		}
		placed[p.Section+"/"+p.Dir] = true
		if pm := it.Meta.(*model.PageMeta); pm.Path != "" {
			if used[p.Section] == nil {
				used[p.Section] = map[string]bool{}
			}
			used[p.Section][strings.Split(pm.Path, "/")[0]] = true
		}
		sel.Pages = append(sel.Pages, p)
	}
	for _, s := range c.Sections {
		its := bySection[s.Name]
		slices.SortFunc(its, byCreated)
		taken := used[s.Name]
		if taken == nil {
			taken = map[string]bool{}
		}
		for _, it := range its {
			slug := PageSlug(it)
			if taken[slug] {
				slug += "-" + strings.ToLower(it.ID[len(it.ID)-6:])
			}
			taken[slug] = true
			sel.Pages = append(sel.Pages, Page{Item: it, Section: s.Name, Slug: slug, Dir: s.Name + "/" + slug})
		}
	}
	return sel, nil
}

// byCreated orders items oldest first, then by ID.
func byCreated(a, b *model.Item) int {
	if c := a.Created.Compare(b.Created.Time); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}

// placePage finds where a page item goes (decision 0129): in its section,
// or at the site's root ("" section; with a site per section, the home
// section's site), as that section's own page (no path) or at its path.
// false when its section is not in site.toml.
func placePage(c *Config, it *model.Item) (Page, bool) {
	m := it.Meta.(*model.PageMeta)
	sec := m.Section
	if sec == "" && c.Domains() {
		sec = HomeSection
	}
	var dir string // the section's own page, from its site's root
	if sec != "" {
		i := slices.IndexFunc(c.Sections, func(s Section) bool { return s.Name == sec })
		if i < 0 {
			return Page{}, false
		}
		if !(c.Domains() && c.Sections[i].IsPage()) {
			dir = sec // a page section with a site of its own is that site's home
		}
	}
	p := Page{Item: it, Section: sec, Dir: dir, Index: m.Path == ""}
	if m.Path != "" {
		p.Dir = strings.TrimPrefix(dir+"/"+m.Path, "/")
		p.Slug = path.Base(m.Path)
	}
	return p, true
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
