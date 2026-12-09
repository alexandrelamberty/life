package services

import (
	"slices"
	"testing"
)

func taskLists(cs []Collection) []string {
	out := []string{}
	for _, c := range cs {
		out = append(out, c.Slug)
	}
	return out
}

// Moving a task to another list: from the task form (Save with List) and by
// drag and drop on the board (Move); each writes an outbox row.
func TestTaskMove(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	work := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Work", Holds: []string{"task"}}))
	home := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Home", Holds: []string{"task"}}))
	trips := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Trips", Holds: []string{"event"}}))
	task := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{List: work.Slug, Summary: "Report"}))

	before := outboxSeq(t, a)
	d := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{ID: task.ID, List: home.Slug, Summary: "Report"}))
	if d.List != home.Slug {
		t.Errorf("form: list %q, want %q", d.List, home.Slug)
	}
	if outboxSeq(t, a) <= before {
		t.Error("form move: no outbox row")
	}

	before = outboxSeq(t, a)
	d = must[*TaskDetail](t)(a.Tasks.Move(task.ID, work.Slug))
	if d.List != work.Slug || d.Summary != "Report" {
		t.Errorf("move: %+v", d)
	}
	if outboxSeq(t, a) <= before {
		t.Error("move: no outbox row")
	}
	// To where it is: nothing written.
	before = outboxSeq(t, a)
	must[*TaskDetail](t)(a.Tasks.Move(task.ID, work.Slug))
	if outboxSeq(t, a) != before {
		t.Error("move to its own list wrote a row")
	}
	if _, err := a.Tasks.Move(task.ID, trips.Slug); err == nil {
		t.Error("moved to a calendar that takes no tasks")
	}
	if _, err := a.Tasks.Move(task.ID, "nowhere"); err == nil {
		t.Error("moved to a missing list")
	}
}

// The board's columns: every task list by name until the device chooses.
func TestTaskColumns(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	work := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Work", Holds: []string{"task"}}))
	home := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Home", Holds: []string{"task"}}))
	c := must[*TaskColumns](t)(a.Tasks.Columns())
	if c.Chosen || !slices.Equal(taskLists(c.Columns), []string{"home", "work"}) {
		t.Errorf("default %+v", c)
	}
	c = must[*TaskColumns](t)(a.Tasks.SetColumns([]string{work.ID, home.ID}))
	if !c.Chosen || !slices.Equal(taskLists(c.Columns), []string{"work", "home"}) {
		t.Errorf("chosen %+v", c)
	}
	if _, err := a.Tasks.SetColumns([]string{work.ID, work.ID}); err == nil {
		t.Error("a list chosen twice")
	}
	c = must[*TaskColumns](t)(a.Tasks.SetColumns(nil))
	if c.Chosen || len(c.Columns) != 2 {
		t.Errorf("cleared %+v", c)
	}
}
