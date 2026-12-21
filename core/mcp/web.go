package mcp

import (
	"context"
	"fmt"

	"life/core/items"
	"life/core/model"
)

// Tools every website type has (decision 0127): its status filter and
// publishing.

// webFields describes the website fields for a kind's Fields text.
const webFields = "status (draft or published; new ones are drafts), published (YYYY-MM-DD: the publish date; published with a later date is scheduled), " +
	"summary (at most 1000 characters), cover (the ID of one of its attachments)"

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

type setStatusInput struct {
	Ref       string `json:"ref" jsonschema:"the full ID, as the tools return it; a title also works"`
	Status    string `json:"status" jsonschema:"published or draft"`
	Published string `json:"published,omitempty" jsonschema:"the publish date: YYYY-MM-DD or words (fri, +3d); a later day schedules it. Leave out to keep the item's date, or, when it has none and is published, to use today"`
}

// webSetStatusTool is <kind>_set_status: publish a website item, on a
// day, or make it a draft again.
func webSetStatusTool(k itemKind) Tool {
	return NewTool(Tool{Name: k.One + "_set_status", Title: "Publish or unpublish " + k.a(), Access: Write, Idempotent: true,
		Description: "Publish " + k.a() + " on the website (status published, on a day: today by default, a later day schedules it) or make it a draft again. " +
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
			it, err := env.C.Items.Resolve(ctx, k.Type, in.Ref)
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
}
