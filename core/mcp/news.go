package mcp

import (
	"life/core/model"
	"life/core/store"
)

// The news toolset: short announcements on the website (decision 0130).

var newsKind = itemKind{Type: model.TypeNews, One: "news", Many: "news",
	Fields: webFields + ", url (absolute: where to read more, when that is elsewhere)"}

type newsListInput struct {
	listCommon
	Status string `json:"status,omitempty" jsonschema:"only news in this state: draft, scheduled (published with a later date) or published (on the site)"`
}

func init() {
	register(Toolset{
		Name:        "news",
		Description: "News: short announcements on the user's website, with status (draft, scheduled, published), publish date, summary, cover and a link to read more.",
		Tools: []Tool{
			listTool(newsKind, "Filter by notebook, tags, title, status or archive state.",
				func(in newsListInput, f *store.ItemFilter) error {
					if err := webStatusFilter(in.Status); err != nil {
						return err
					}
					f.Status = in.Status
					return nil
				}),
			searchTool(newsKind),
			getTool(newsKind),
			createTool(newsKind, nil),
			updateTool(newsKind),
			webSetStatusTool(newsKind),
			archiveTool(newsKind),
			notebooksTool,
			tagsTool,
		},
	})
}
