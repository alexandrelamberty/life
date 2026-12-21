package mcp

import (
	"context"

	"life/core/model"
	"life/core/store"
)

// The work toolset: the website's portfolio (decision 0131), each work
// possibly showing one of the user's projects.

var workKind = itemKind{Type: model.TypeWork, One: "work", Many: "work",
	Fields: webFields + ", project (a project's full ID: the work links to it), role, client, start and end (dates), " +
		"url (absolute: the work itself, when it is online), sources (list of absolute URLs: its source code), " + categoryField}

type workListInput struct {
	listCommon
	categoryFilter
	Status string `json:"status,omitempty" jsonschema:"only work in this state: draft, scheduled (published with a later date) or published (on the site)"`
}

type makeWorkInput struct {
	Ref string `json:"ref" jsonschema:"the project's full ID, as the tools return it; a title also works"`
}

var workFromProjectTool = NewTool(Tool{Name: "work_from_project", Title: "Make a work item from a project", Access: Write,
	Description: "Create a draft work item from a project: it gets the project's title, tags, notebook, category, start date, " +
		"end date (when the project is done), first website as url and sources, and project set to it. The project is not changed."},
	func(ctx context.Context, env *Env, in makeWorkInput) (itemSummary, error) {
		project, err := env.C.Items.Resolve(ctx, model.TypeProject, in.Ref)
		if err != nil {
			return itemSummary{}, err
		}
		w, err := env.C.Items.MakeWork(ctx, project)
		if err != nil {
			return itemSummary{}, err
		}
		nb, err := notebooks(ctx, env)
		if err != nil {
			return itemSummary{}, err
		}
		return summary(w, nb), nil
	})

func init() {
	register(Toolset{
		Name:        "work",
		Description: "Work: the user's portfolio on their website, with status (draft, scheduled, published), publish date, summary, cover, the project it shows, role, client, dates and links.",
		Tools: []Tool{
			listTool(workKind, "Filter by notebook, tags, title, status, category or archive state.",
				func(in workListInput, f *store.ItemFilter) error {
					if err := webStatusFilter(in.Status); err != nil {
						return err
					}
					f.Status = in.Status
					f.Category = in.Category
					return nil
				}),
			searchTool(workKind),
			getTool(workKind),
			categoriesTool(workKind),
			createTool(workKind, nil),
			updateTool(workKind),
			webSetStatusTool(workKind),
			workFromProjectTool,
			archiveTool(workKind),
			notebooksTool,
			tagsTool,
		},
	})
}
