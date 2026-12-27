package mcp

import (
	"life/core/model"
	"life/core/store"
)

// The pages toolset: the website's pages you write in Life, the home page,
// about, a CV (decision 0129).

var pageKind = itemKind{Type: model.TypePage, One: "page", Many: "pages",
	Fields: webFields + ", section (the site section it belongs to; empty = the site's home), " +
		"path (its place in that section, such as about or work/cv; empty = the section's own page), " +
		"menu (true puts it in the site's main menu), weight (its order in the menu, -10000 to 10000)"}

type pagesListInput struct {
	listCommon
	Status string `json:"status,omitempty" jsonschema:"only pages in this state: draft, scheduled (published with a later date) or published (on the site)"`
}

func init() {
	register(Toolset{
		Name:        "pages",
		Description: "Pages: the website's pages the user writes in Life (home, about, a CV), each in a section at a path, with status, publish date, summary, cover and menu entry.",
		Tools: []Tool{
			listTool(pageKind, "Filter by notebook, tags, title, status or archive state.",
				func(in pagesListInput, f *store.ItemFilter) error {
					if err := webStatusFilter(in.Status); err != nil {
						return err
					}
					f.Status = in.Status
					return nil
				}),
			searchTool(pageKind),
			getTool(pageKind),
			createTool(pageKind, nil),
			updateTool(pageKind),
			webSetStatusTool(pageKind),
			archiveTool(pageKind),
			notebooksTool,
			tagsTool,
		},
	})
}
