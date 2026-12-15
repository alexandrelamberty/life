package mcp

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"life/core/items"
	"life/core/model"
	"life/core/store"
)

// The articles toolset: articles saved or written, with their URL, author,
// site, category, publication date, reading state and rating.

var articleKind = itemKind{Type: model.TypeArticle, One: "article", Many: "articles",
	Fields: "url (absolute), author, site, " + categoryField + ", published (YYYY-MM-DD), read_status (unread, reading or read; new articles are unread), rating (1 to 5; empty = unrated)"}

type articlesListInput struct {
	listCommon
	categoryFilter
	ReadStatus string `json:"read_status,omitempty" jsonschema:"only articles in this state: unread, reading or read"`
}

func readStatus(s string) error {
	switch model.ReadStatus(s) {
	case model.ReadUnread, model.ReadReading, model.ReadRead:
		return nil
	}
	return &model.ValidationError{Field: "read_status", Msg: fmt.Sprintf("%q: want unread, reading or read", s)}
}

// sameURL compares URLs as the user would: spaces and a trailing slash do
// not count.
func sameURL(a, b string) bool {
	norm := func(s string) string { return strings.TrimSuffix(strings.TrimSpace(s), "/") }
	return a != "" && b != "" && norm(a) == norm(b)
}

// DuplicateURLError says an article with the URL is already saved.
type DuplicateURLError struct {
	URL   string
	Found *model.Item
}

func (e *DuplicateURLError) Error() string {
	return fmt.Sprintf("an article with the URL %s is already saved: %s %q; change it with article_update instead",
		e.URL, e.Found.ID, e.Found.DisplayTitle())
}

// noDuplicateURL refuses a second article with the same URL, archived ones
// included.
func noDuplicateURL(ctx context.Context, env *Env, it *model.Item) error {
	url := it.Meta.(*model.ArticleMeta).URL
	if url == "" {
		return nil
	}
	all, err := env.C.DB.Items(ctx, store.ItemFilter{Type: model.TypeArticle, Archived: store.ArchivedInclude})
	if err != nil {
		return err
	}
	for _, other := range all {
		if other.ID != it.ID && sameURL(other.Meta.(*model.ArticleMeta).URL, url) {
			return &DuplicateURLError{URL: url, Found: other}
		}
	}
	return nil
}

type setStatusInput struct {
	Ref        string `json:"ref" jsonschema:"the full ID, as the tools return it; a title also works"`
	ReadStatus string `json:"read_status" jsonschema:"unread, reading or read"`
	Rating     *int   `json:"rating,omitempty" jsonschema:"1 to 5; 0 takes the rating away; leave out to keep it"`
}

var articleSetStatusTool = NewTool(Tool{Name: "article_set_status", Title: "Mark an article read", Access: Write, Idempotent: true,
	Description: "Set an article's reading state (unread, reading, read) and, optionally, its rating. Needs no updated value: it changes only these fields."},
	func(ctx context.Context, env *Env, in setStatusInput) (itemSummary, error) {
		if err := readStatus(in.ReadStatus); err != nil {
			return itemSummary{}, err
		}
		exprs := []string{"read_status=" + in.ReadStatus}
		if in.Rating != nil {
			if *in.Rating < 0 || *in.Rating > 5 {
				return itemSummary{}, &model.ValidationError{Field: "rating", Msg: fmt.Sprintf("%d: want 1 to 5, or 0 for none", *in.Rating)}
			}
			exprs = append(exprs, "rating="+strconv.Itoa(*in.Rating))
		}
		it, err := env.C.Items.Resolve(ctx, model.TypeArticle, in.Ref)
		if err != nil {
			return itemSummary{}, err
		}
		if _, err := items.Apply(it, exprs); err != nil {
			return itemSummary{}, err
		}
		if err := env.C.Items.Save(ctx, it, ""); err != nil {
			return itemSummary{}, err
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
		Description: "Articles: saved or written articles with URL, author, site, category, date, reading state and rating.",
		Tools: []Tool{
			listTool(articleKind, "Filter by notebook, tags, title, reading state, category or archive state.",
				func(in articlesListInput, f *store.ItemFilter) error {
					if in.ReadStatus != "" {
						if err := readStatus(in.ReadStatus); err != nil {
							return err
						}
					}
					f.Status = in.ReadStatus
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
