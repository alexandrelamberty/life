package mcp

import (
	"context"
	"fmt"

	"life/core/items"
	"life/core/model"
	"life/core/store"
)

// The articles toolset: the user's own writing for their website
// (decision 0127), with its status, publish date, summary, cover, author,
// category and, when it first appeared elsewhere, its URL.

var articleKind = itemKind{Type: model.TypeArticle, One: "article", Many: "articles",
	Fields: "status (draft or published; new articles are drafts), published (YYYY-MM-DD: the publish date; a published article with a later date is scheduled), " +
		"summary (at most 1000 characters), cover (the ID of one of its attachments), url (absolute: where it first appeared, when that is elsewhere), author, " + categoryField}

type articlesListInput struct {
	listCommon
	categoryFilter
	Status string `json:"status,omitempty" jsonschema:"only articles in this state: draft, scheduled (published with a later date) or published (on the site)"`
}

// webStatusFilter checks a website status filter.
func webStatusFilter(s string) error {
	switch s {
	case "", string(model.WebDraft), "scheduled", string(model.WebPublished):
		return nil
	}
	return &model.ValidationError{Field: "status", Msg: fmt.Sprintf("%q: want draft, scheduled or published", s)}
}

// today is the user's current day.
func (e *Env) today() model.Date { return model.DateOf(e.now().In(e.C.Dav.Location())) }

// noDuplicateURL refuses a second article, bookmark or feed with the same
// URL, archived ones included.
func noDuplicateURL(ctx context.Context, env *Env, it *model.Item) error {
	if err := env.C.Items.NoDuplicateURL(ctx, it); err != nil {
		return fmt.Errorf("%w; change it with %s_update instead", err, it.Type)
	}
	return nil
}

type setStatusInput struct {
	Ref       string `json:"ref" jsonschema:"the full ID, as the tools return it; a title also works"`
	Status    string `json:"status" jsonschema:"published or draft"`
	Published string `json:"published,omitempty" jsonschema:"the publish date: YYYY-MM-DD or words (fri, +3d); a later day schedules it. Leave out to keep the article's date, or, when it has none and is published, to use today"`
}

var articleSetStatusTool = NewTool(Tool{Name: "article_set_status", Title: "Publish or unpublish an article", Access: Write, Idempotent: true,
	Description: "Publish an article on the website (status published, on a day: today by default, a later day schedules it) or make it a draft again. " +
		"The site shows it from the next build. Needs no updated value: it changes only these fields."},
	func(ctx context.Context, env *Env, in setStatusInput) (itemSummary, error) {
		var on model.Date
		if in.Published != "" {
			d, err := day(env, "published", in.Published)
			if err != nil {
				return itemSummary{}, err
			}
			on = model.DateOf(d)
		}
		it, err := env.C.Items.Resolve(ctx, model.TypeArticle, in.Ref)
		if err != nil {
			return itemSummary{}, err
		}
		changed, err := items.SetWebStatus(it, model.WebStatus(in.Status), on, env.today())
		if err != nil {
			return itemSummary{}, err
		}
		if changed {
			if err := env.C.Items.Save(ctx, it, ""); err != nil {
				return itemSummary{}, err
			}
		}
		nb, err := notebooks(ctx, env)
		if err != nil {
			return itemSummary{}, err
		}
		return summary(it, nb), nil
	})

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
			articleSetStatusTool,
			archiveTool(articleKind),
			notebooksTool,
			tagsTool,
		},
	})
}
