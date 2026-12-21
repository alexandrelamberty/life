package items

import (
	"context"
	"errors"
	"fmt"

	"life/core/model"
	"life/core/store"
)

// Work items (decision 0131): a piece of the website's portfolio, which may
// show one of your projects.

// workProject checks a work item's project when it is new or changed: it
// must be a project. The work links to it, so the project lists the work
// among its backlinks. old is the stored item, nil for a new one.
func workProject(tx *store.Tx, it, old *model.Item) error {
	w, ok := it.Meta.(*model.WorkMeta)
	if !ok || w.Project == "" {
		return nil
	}
	if old != nil {
		if ow, ok := old.Meta.(*model.WorkMeta); ok && ow.Project == w.Project {
			return nil // unchanged: a project archived or removed since stays named
		}
	}
	p, err := tx.Item(w.Project)
	if errors.Is(err, store.ErrNotFound) {
		return &model.ValidationError{Field: "project", Msg: fmt.Sprintf("no project %s", w.Project)}
	}
	if err != nil {
		return err
	}
	if p.Type != model.TypeProject {
		return &model.ValidationError{Field: "project", Msg: fmt.Sprintf("%s is a %s, not a project", w.Project, p.Type)}
	}
	it.Links = appendRef(it.Links, model.Ref{ItemID: p.ID})
	return nil
}

// MakeWork makes a draft work item from a project (decision 0131): its
// title, tags, notebook, category, first website (the work's url), sources
// and dates, with project set to it. The project is not changed: it lists
// the work among its backlinks.
func (s *Service) MakeWork(ctx context.Context, project *model.Item) (*model.Item, error) {
	pm, ok := project.Meta.(*model.ProjectMeta)
	if !ok {
		return nil, &model.ValidationError{Field: "type", Msg: fmt.Sprintf("%s is a %s, not a project", project.ID, project.Type)}
	}
	w, err := s.NewItem(model.TypeWork)
	if err != nil {
		return nil, err
	}
	w.Title = project.DisplayTitle()
	w.Tags = append([]string{}, project.Tags...)
	w.CollectionID = project.CollectionID
	wm := w.Meta.(*model.WorkMeta)
	wm.Project, wm.Category, wm.Start = project.ID, pm.Category, pm.Start
	if pm.Status == model.ProjectDone {
		wm.End = pm.Due
	}
	if len(pm.Websites) > 0 {
		wm.URL = pm.Websites[0]
	}
	wm.Sources = append([]string{}, pm.Sources...)
	if wm.End != "" && wm.Start != "" && wm.End < wm.Start {
		wm.End = ""
	}
	if err := s.Save(ctx, w, ""); err != nil {
		return nil, err
	}
	return w, nil
}
