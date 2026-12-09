package mcp

import (
	"context"

	"life/core/model"
	"life/core/store"
)

// The notes toolset: long-lived reference notes, grouped by notebook, tags
// and a category (decision 0041).

var noteKind = itemKind{Type: model.TypeNote, One: "note", Many: "notes",
	Fields: `source (the URL it comes from), category (levels joined by " / ", e.g. Software / Go)`}

type notesListInput struct {
	listCommon
	Category string `json:"category,omitempty" jsonschema:"only this category and the ones below it, case ignored (Software matches Software / Go)"`
}

type categoriesOutput struct {
	Categories []store.CategoryCount `json:"categories"`
}

var noteCategoriesTool = NewTool(Tool{Name: "note_categories", Title: "List note categories", Access: Read,
	Description: `List the categories of notes with how many notes each has. Levels are joined by " / " (Software / Go).`},
	func(ctx context.Context, env *Env, _ noInput) (categoriesOutput, error) {
		cs, err := env.C.DB.Categories(ctx)
		return categoriesOutput{Categories: cs}, err
	})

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
			noteCategoriesTool,
			createTool(noteKind, nil),
			updateTool(noteKind),
			archiveTool(noteKind),
			notebooksTool,
			tagsTool,
		},
	})
}
