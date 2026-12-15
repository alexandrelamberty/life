package mcp

import (
	"context"

	"life/core/model"
	"life/core/store"
)

// The notes toolset: long-lived reference notes, grouped by notebook, tags
// and a category (decision 0041).

var noteKind = itemKind{Type: model.TypeNote, One: "note", Many: "notes",
	Fields: `source (the URL it comes from), ` + categoryField}

type notesListInput struct {
	listCommon
	categoryFilter
}

type categoriesOutput struct {
	Categories []store.CategoryCount `json:"categories"`
}

// categoriesTool lists the categories of one item type with their counts
// (note_categories, project_categories, article_categories; decision 0080).
func categoriesTool(k itemKind) Tool {
	return NewTool(Tool{Name: k.One + "_categories", Title: "List " + k.One + " categories", Access: Read,
		Description: `List the categories of ` + k.Many + ` with how many ` + k.Many + ` each has. Levels are joined by " / " (Software / Go).`},
		func(ctx context.Context, env *Env, _ noInput) (categoriesOutput, error) {
			cs, err := env.C.DB.Categories(ctx, k.Type)
			return categoriesOutput{Categories: cs}, err
		})
}

// categoryField documents the category field of the kinds that have one.
const categoryField = `category (levels joined by " / ", e.g. Software / Go)`

// categoryFilter is the category filter of a list tool's input.
type categoryFilter struct {
	Category string `json:"category,omitempty" jsonschema:"only this category and the ones below it, case ignored (Software matches Software / Go)"`
}

func init() {
	register(Toolset{
		Name:        "notes",
		Description: "Notes: long-lived reference material in Markdown, with a source URL and a category.",
		Tools: []Tool{
			listTool(noteKind, "Filter by notebook, tags, title, category or archive state.",
				func(in notesListInput, f *store.ItemFilter) error {
					f.Category = in.Category
					return nil
				}),
			searchTool(noteKind),
			getTool(noteKind),
			categoriesTool(noteKind),
			createTool(noteKind, nil),
			updateTool(noteKind),
			archiveTool(noteKind),
			notebooksTool,
			tagsTool,
		},
	})
}
