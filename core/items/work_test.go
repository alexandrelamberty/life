package items

import (
	"errors"
	"testing"

	"life/core/model"
)

// A work's project must be a project, and the work links to it (decision 0131).
func TestWorkProject(t *testing.T) {
	s := newService(t)
	proj, _ := s.NewItem(model.TypeProject)
	proj.Title = "Sea"
	proj.Tags = []string{"dev"}
	pm := proj.Meta.(*model.ProjectMeta)
	pm.Category, pm.Start, pm.Websites, pm.Sources = "Software", "2026-03-01", []string{"https://sea.example.org"}, []string{"https://git.example.org/sea"}
	if err := s.Save(ctx, proj, ""); err != nil {
		t.Fatal(err)
	}
	note, _ := s.NewItem(model.TypeNote)
	note.Title = "N"
	if err := s.Save(ctx, note, ""); err != nil {
		t.Fatal(err)
	}

	var ve *model.ValidationError
	for name, id := range map[string]string{"missing": "01JD8K2Q7XG4M9T3V5W8Y0ZB9Y", "a note": note.ID} {
		w, _ := s.NewItem(model.TypeWork)
		w.Meta.(*model.WorkMeta).Project = id
		if err := s.Save(ctx, w, ""); !errors.As(err, &ve) || ve.Field != "project" {
			t.Errorf("%s: %v", name, err)
		}
	}

	w, err := s.MakeWork(ctx, proj)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(ctx, w.ID)
	wm := got.Meta.(*model.WorkMeta)
	if got.Title != "Sea" || len(got.Tags) != 1 || wm.Project != proj.ID || wm.Category != "Software" || wm.Start != "2026-03-01" ||
		wm.End != "" || wm.URL != "https://sea.example.org" || len(wm.Sources) != 1 || wm.Status != model.WebDraft {
		t.Errorf("made %+v %+v", got, wm)
	}
	if len(got.Links) != 1 || got.Links[0].ItemID != proj.ID {
		t.Errorf("links %+v", got.Links)
	}
	// Saved again unchanged, it keeps one link.
	if err := s.Save(ctx, got, ""); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.Get(ctx, w.ID); len(again.Links) != 1 {
		t.Errorf("links after a second save %+v", again.Links)
	}
	if _, err := s.MakeWork(ctx, note); !errors.As(err, &ve) {
		t.Errorf("work from a note: %v", err)
	}
}
