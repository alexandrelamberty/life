package mcp

import (
	"context"
	"fmt"

	"life/core/model"
	"life/core/store"
)

// The ideas toolset: ideas that grow from seed to ready, and become
// projects (idea_promote).

var ideaKind = itemKind{Type: model.TypeIdea, One: "idea", Many: "ideas",
	Fields: "status (seed, growing, ready, done or dropped; new ideas are seeds), promoted_to (the project's ID, set by idea_promote)"}

type ideasListInput struct {
	listCommon
	Status string `json:"status,omitempty" jsonschema:"only ideas in this state: seed, growing, ready, done or dropped"`
}

func ideaStatus(s string) error {
	switch model.IdeaStatus(s) {
	case model.IdeaSeed, model.IdeaGrowing, model.IdeaReady, model.IdeaDone, model.IdeaDropped:
		return nil
	}
	return &model.ValidationError{Field: "status", Msg: fmt.Sprintf("%q: want seed, growing, ready, done or dropped", s)}
}

type promoteInput struct {
	Ref string `json:"ref" jsonschema:"the idea's full ID, as the tools return it; a title also works"`
}

type promoteOutput struct {
	Idea    itemSummary `json:"idea"`
	Project itemSummary `json:"project" jsonschema:"the new project, linked to the idea"`
}

var ideaPromoteTool = NewTool(Tool{Name: "idea_promote", Title: "Turn an idea into a project", Access: Write,
	Description: "Create a project from an idea: the project gets the idea's title, tags and notebook and links to the idea; " +
		"the idea gets promoted_to and a link to the project. Refused if the idea was promoted already."},
	func(ctx context.Context, env *Env, in promoteInput) (promoteOutput, error) {
		idea, err := env.C.Items.Resolve(ctx, model.TypeIdea, in.Ref)
		if err != nil {
			return promoteOutput{}, err
		}
		project, err := env.C.Items.Promote(ctx, idea)
		if err != nil {
			return promoteOutput{}, err
		}
		nb, err := notebooks(ctx, env)
		if err != nil {
			return promoteOutput{}, err
		}
		return promoteOutput{Idea: summary(idea, nb), Project: summary(project, nb)}, nil
	})

func init() {
	register(Toolset{
		Name:        "ideas",
		Description: "Ideas: thoughts that grow (seed, growing, ready) and can be promoted to projects.",
		Tools: []Tool{
			listTool(ideaKind, "Filter by notebook, tags, title, status or archive state.",
				func(in ideasListInput, f *store.ItemFilter) error {
					if in.Status != "" {
						if err := ideaStatus(in.Status); err != nil {
							return err
						}
					}
					f.Status = in.Status
					return nil
				}),
			searchTool(ideaKind),
			getTool(ideaKind),
			createTool(ideaKind, nil),
			updateTool(ideaKind),
			ideaPromoteTool,
			archiveTool(ideaKind),
			notebooksTool,
			tagsTool,
		},
	})
}
