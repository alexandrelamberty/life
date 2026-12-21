package mcp

import (
	"context"
	"fmt"

	"life/core/model"
	"life/core/store"
)

// The articles toolset: the user's own writing for their website
// (decision 0127), with its status, publish date, summary, cover, author,
// category and, when it first appeared elsewhere, its URL.

var articleKind = itemKind{Type: model.TypeArticle, One: "article", Many: "articles",
	Fields: webFields + ", url (absolute: where it first appeared, when that is elsewhere), author, " + categoryField}

type articlesListInput struct {
	listCommon
	categoryFilter
	Status string `json:"status,omitempty" jsonschema:"only articles in this state: draft, scheduled (published with a later date) or published (on the site)"`
}

// noDuplicateURL refuses a second article, bookmark or feed with the same
// URL, archived ones included.
func noDuplicateURL(ctx context.Context, env *Env, it *model.Item) error {
	if err := env.C.Items.NoDuplicateURL(ctx, it); err != nil {
		return fmt.Errorf("%w; change it with %s_update instead", err, it.Type)
	}
	return nil
}

func init() {
	register(Toolset{
		Name:        "articles",
		Description: "Articles: the user's own writing for their website, with status (draft, scheduled, published), publish date, summary, cover, author and category.",
		Tools: []Tool{
			listTool(articleKind, "Filter by notebook, tags, title, status, category or archive state.",
				func(in articlesListInput, f *store.ItemFilter) error {
					if err := webStatusFilter(in.Status); err != nil {
						return err
					}
					f.Status = in.Status
					f.Category = in.Category
					return nil
				}),
			searchTool(articleKind),
			getTool(articleKind),
			categoriesTool(articleKind),
			createTool(articleKind, noDuplicateURL),
			updateTool(articleKind),
			webSetStatusTool(articleKind),
			archiveTool(articleKind),
			notebooksTool,
			tagsTool,
		},
	})
}
