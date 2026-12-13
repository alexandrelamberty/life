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

// Shopping lists (decision 0066): task lists shown on Today, left out of
// the lists of every task.
func TestShoppingLists(t *testing.T) {
	a, rec := newApp(t, newEnv(t), nil)
	work := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Work", Holds: []string{"task"}}))
	must[*TaskDetail](t)(a.Tasks.Save(TaskInput{List: work.Slug, Summary: "Report"}))
	if got := must[[]Collection](t)(a.Tasks.ShoppingLists()); len(got) != 0 {
		t.Fatalf("none yet: %v", taskLists(got))
	}

	rec.reset()
	lists := must[[]Collection](t)(a.Tasks.NewShoppingList("Groceries"))
	if !slices.Equal(taskLists(lists), []string{"groceries"}) || rec.count(EventDataChanged) == 0 {
		t.Fatalf("new: %v, events %v", taskLists(lists), rec.names())
	}
	lists = must[[]Collection](t)(a.Tasks.NewShoppingList("DIY store"))
	if len(lists) != 2 || lists[1].Name != "DIY store" {
		t.Fatalf("second: %+v", lists)
	}
	milk := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{List: "groceries", Summary: "Milk"}))
	must[*TaskDetail](t)(a.Tasks.Save(TaskInput{List: "groceries", Summary: "Bread"}))

	// Every task: the shopping lists' are left out; a list asked for by name is not.
	if got := must[[]Task](t)(a.Tasks.List(TaskFilter{})); len(got) != 1 || got[0].Summary != "Report" {
		t.Errorf("every task: %+v", got)
	}
	if got := must[[]Task](t)(a.Tasks.List(TaskFilter{Lists: []string{"groceries"}})); len(got) != 2 {
		t.Errorf("groceries: %+v", got)
	}
	// Ticked off: no longer open.
	must[bool](t)(a.Tasks.Complete(milk.ID))
	if got := must[[]Task](t)(a.Tasks.List(TaskFilter{Lists: []string{"groceries"}})); len(got) != 1 || got[0].Summary != "Bread" {
		t.Errorf("after milk: %+v", got)
	}
	// The board's default columns leave them out.
	if c := must[*TaskColumns](t)(a.Tasks.Columns()); !slices.Equal(taskLists(c.Columns), []string{"work"}) {
		t.Errorf("columns %v", taskLists(c.Columns))
	}
	// Every list a shopping list: no task is listed, rather than all of them.
	must[[]Collection](t)(a.Tasks.SetShoppingLists([]string{lists[0].ID, lists[1].ID, work.ID}))
	if got := must[[]Task](t)(a.Tasks.List(TaskFilter{})); len(got) != 0 {
		t.Errorf("all shopping: %+v", got)
	}
	if _, err := a.Tasks.NewShoppingList("  "); err == nil {
		t.Error("a shopping list without a name")
	}
	if got := must[[]Collection](t)(a.Tasks.SetShoppingLists(nil)); len(got) != 0 {
		t.Errorf("cleared: %v", taskLists(got))
	}
}
