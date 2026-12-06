package services

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"life/core/collections"
	"life/core/model"
)

func TestCollectionService(t *testing.T) {
	e := newEnv(t)
	a, rec := newApp(t, e, nil)
	s := a.Collections
	work := must[*CollectionInfo](t)(s.Create(CollectionInput{Kind: "calendar", Name: "Work", Color: "#336699",
		Holds: []string{"event", "task"}}))
	if work.Slug != "work" || work.Kind != "calendar" || len(work.Holding) != 2 || work.Holding[1].Purpose != "task" {
		t.Fatalf("created %+v", work)
	}
	if rec.count("data:changed") == 0 {
		t.Error("no data:changed")
	}
	must[*CollectionInfo](t)(s.Create(CollectionInput{Kind: "calendar", Name: "Home", Holds: []string{"event", "task", "journal"}}))
	must[*CollectionInfo](t)(s.Create(CollectionInput{Kind: "notebook", Name: "Notes"}))
	if _, err := s.Create(CollectionInput{Kind: "calendar", Name: "Empty"}); err == nil {
		t.Error("calendar holding nothing")
	}
	if _, err := s.Create(CollectionInput{Kind: "calendar", Name: "X", Holds: []string{"contact"}}); err == nil {
		t.Error("calendar holding contacts")
	}
	list := must[[]CollectionInfo](t)(s.List())
	var kinds []string
	for _, c := range list {
		kinds = append(kinds, c.Kind+":"+c.Slug)
	}
	if got := strings.Join(kinds, " "); got != "notebook:notes calendar:home calendar:work" {
		t.Errorf("order %s", got)
	}

	// Two calendars take tasks: creating one asks which (decision 0033).
	_, err := a.Tasks.Save(TaskInput{Summary: "Call bank"})
	var choose *ChooseCollectionError
	if !errors.As(err, &choose) || choose.Code != "choose_collection" || choose.Purpose != "task" || len(choose.Candidates) != 2 {
		t.Fatalf("save without a list: %v", err)
	}
	// The frontend reads it from the error's JSON (Wails' cause).
	var cause map[string]any
	if b, _ := json.Marshal(err); json.Unmarshal(b, &cause) != nil || cause["code"] != "choose_collection" {
		t.Errorf("JSON %s", b)
	}
	// Only home takes journal entries: no choice needed.
	if d, err := a.Journal.New("2026-12-08", ""); err != nil || !strings.Contains(d.Content, "calendar: home") {
		t.Errorf("journal: %v %v", d, err)
	}
	must[struct{}](t)(struct{}{}, s.SetDefault("task", work.ID))
	task := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{Summary: "Call bank"}))
	if task.List != "work" {
		t.Errorf("task in %q", task.List)
	}
	lists := must[[]Collection](t)(a.Tasks.Lists())
	if len(lists) != 2 || !lists[1].Default || lists[0].Default {
		t.Errorf("lists %+v", lists)
	}
	// The CLI on the same database sees the default.
	if d, _ := e.cli(t).Collections.Default(context.Background(), collections.Task); d.Collection == nil || d.Collection.Slug != "work" {
		t.Errorf("CLI default %+v", d)
	}
	ds := must[[]DefaultInfo](t)(s.Defaults())
	if len(ds) != 5 || ds[2].Purpose != "task" || ds[2].Source != "stored" || ds[2].Collection.Slug != "work" {
		t.Errorf("defaults %+v", ds)
	}

	// Taking tasks away from work is refused while it holds one.
	if _, err := s.Update(work.ID, CollectionInput{Name: "Work", Holds: []string{"event"}}); err == nil ||
		!strings.Contains(err.Error(), "holds 1 tasks") {
		t.Errorf("update: %v", err)
	}
	up := must[*CollectionInfo](t)(s.Update(work.ID, CollectionInput{Name: "Job", Holds: []string{"event", "task", "journal"}}))
	if up.Name != "Job" || up.Slug != "work" || up.Color != "" || len(up.Holding) != 3 {
		t.Errorf("updated %+v", up)
	}
	var ve *model.ValidationError
	if err := s.Delete(work.ID); err == nil {
		t.Error("deleted a calendar holding a task")
	}
	if err := s.SetDefault("calendar", work.ID); !errors.As(err, &ve) {
		t.Errorf("bad purpose: %v", err)
	}
}

func TestDefaultNotebookInApp(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	notes := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "notebook", Name: "Notes"}))
	nbs := must[[]Collection](t)(a.Items.Notebooks())
	if len(nbs) != 1 || nbs[0].Default { // inbox does not exist yet; it is created on first use
		t.Errorf("notebooks %+v", nbs)
	}
	must[struct{}](t)(struct{}{}, a.Collections.SetDefault("notebook", notes.ID))
	it := must[*Item](t)(a.Items.Create(NewItem{Type: "memo", Title: "x"}))
	if it.Notebook != "notes" {
		t.Errorf("item in %q", it.Notebook)
	}
	if nbs := must[[]Collection](t)(a.Items.Notebooks()); !nbs[0].Default {
		t.Errorf("notebooks %+v", nbs)
	}
}
