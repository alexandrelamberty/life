package mcp

import (
	"fmt"

	"life/core/model"
	"life/core/store"
)

// The projects toolset: projects with a status, dates, an area and the
// calendar their tasks go in. The tasks themselves are in the tasks toolset
// (tasks_list with project).

var projectKind = itemKind{Type: model.TypeProject, One: "project", Many: "projects",
	Fields: "status (planned, active, paused, done or cancelled; new projects are planned), start and due (YYYY-MM-DD), area, task_list (slug of the calendar its tasks go in), sources (where its source code is) and websites, each one or more http(s) URLs separated by spaces; setting one replaces its list"}

type projectsListInput struct {
	listCommon
	Status string `json:"status,omitempty" jsonschema:"only projects in this state: planned, active, paused, done or cancelled"`
}

func projectStatus(s string) error {
	switch model.ProjectStatus(s) {
	case model.ProjectPlanned, model.ProjectActive, model.ProjectPaused, model.ProjectDone, model.ProjectCancelled:
		return nil
	}
	return &model.ValidationError{Field: "status", Msg: fmt.Sprintf("%q: want planned, active, paused, done or cancelled", s)}
}

func init() {
	register(Toolset{
		Name:        "projects",
		Description: "Projects: work with a status, start and due dates, an area, a task list, source code URLs and websites; ideas become projects.",
		Tools: []Tool{
			listTool(projectKind, "Filter by notebook, tags, title, status or archive state.",
				func(in projectsListInput, f *store.ItemFilter) error {
					if in.Status != "" {
						if err := projectStatus(in.Status); err != nil {
							return err
						}
					}
					f.Status = in.Status
					return nil
				}),
			searchTool(projectKind),
			getTool(projectKind),
			createTool(projectKind, nil),
			updateTool(projectKind),
			archiveTool(projectKind),
			notebooksTool,
			tagsTool,
		},
	})
}
