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
	if n := must[int](t)(a.Tasks.Move([]string{task.ID}, work.Slug)); n != 1 {
		t.Errorf("moved %d", n)
	}
	if d := must[*TaskDetail](t)(a.Tasks.Get(task.ID)); d.List != work.Slug || d.Summary != "Report" {
		t.Errorf("move: %+v", d)
	}
	if outboxSeq(t, a) <= before {
		t.Error("move: no outbox row")
	}
	// To where it is: nothing written.
	before = outboxSeq(t, a)
	if n := must[int](t)(a.Tasks.Move([]string{task.ID}, work.Slug)); n != 0 {
		t.Errorf("moved %d to its own list", n)
	}
	if outboxSeq(t, a) != before {
		t.Error("move to its own list wrote a row")
	}
	if _, err := a.Tasks.Move([]string{task.ID}, trips.Slug); err == nil {
		t.Error("moved to a calendar that takes no tasks")
	}
	if _, err := a.Tasks.Move([]string{task.ID}, "nowhere"); err == nil {
		t.Error("moved to a missing list")
	}
	// Several at once (decision 0079); one bad ID moves none.
	other := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{List: work.Slug, Summary: "Slides"}))
	if _, err := a.Tasks.Move([]string{task.ID, "01JD8K2Q7XG4M9T3V5W8Y0ZB1C"}, home.Slug); err == nil {
		t.Error("moved with an unknown ID")
	}
	if d := must[*TaskDetail](t)(a.Tasks.Get(task.ID)); d.List != work.Slug {
		t.Errorf("moved despite an unknown ID: %+v", d)
	}
	if n := must[int](t)(a.Tasks.Move([]string{task.ID, other.ID}, home.Slug)); n != 2 {
		t.Errorf("moved %d of 2", n)
	}
}

// Moving events and contacts to another calendar or address book
// (decision 0079).
func TestMoveEventsAndContacts(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	work := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Work", Holds: []string{"event"}}))
	todo := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Todo", Holds: []string{"task"}}))
	friends := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "addressbook", Name: "Friends"}))
	ev := must[*Event](t)(a.Calendar.SaveEvent(EventInput{Calendar: work.Slug, Summary: "Standup", Start: When{Date: "2026-12-08", Time: "09:30"}}))
	home := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Home", Holds: []string{"event"}}))
	if n := must[int](t)(a.Calendar.Move([]string{ev.ID}, home.Slug)); n != 1 {
		t.Errorf("events moved %d", n)
	}
	if e := must[*Event](t)(a.Calendar.GetEvent(ev.ID)); e.Calendar != home.Slug {
		t.Errorf("event in %q", e.Calendar)
	}
	if _, err := a.Calendar.Move([]string{ev.ID}, todo.Slug); err == nil {
		t.Error("an event moved to a task list")
	}
	if _, err := a.Contacts.Move([]string{ev.ID}, friends.Slug); err == nil {
		t.Error("an event moved as a contact")
	}
	family := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "addressbook", Name: "Family"}))
	ann := must[*Contact](t)(a.Contacts.Save(ContactInput{Name: "Ann Lee", Book: friends.Slug}))
	if n := must[int](t)(a.Contacts.Move([]string{ann.ID}, family.Slug)); n != 1 {
		t.Errorf("contacts moved %d", n)
	}
	if c := must[*Contact](t)(a.Contacts.Get(ann.ID)); c.Book != family.Slug {
		t.Errorf("contact in %q", c.Book)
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

// Today's move to today and snooze (decision 0106): the due date moves, its
// time stays, all or none.
func TestTaskReschedule(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Work", Holds: []string{"task"}}))
	late := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{Summary: "Report", Due: When{Date: "2026-11-08", Time: "09:30"}}))
	none := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{Summary: "Slides"}))

	before := outboxSeq(t, a)
	if n := must[int](t)(a.Tasks.Reschedule([]string{late.ID, none.ID}, "2026-12-07")); n != 2 {
		t.Errorf("rescheduled %d, want 2", n)
	}
	if outboxSeq(t, a) <= before {
		t.Error("no outbox row")
	}
	if d := must[*TaskDetail](t)(a.Tasks.Get(late.ID)); d.Due.Date != "2026-12-07" || d.Due.Time != "09:30" || d.Summary != "Report" {
		t.Errorf("late task: %+v", d.Due)
	}
	if d := must[*TaskDetail](t)(a.Tasks.Get(none.ID)); d.Due.Date != "2026-12-07" || d.Due.Time != "" {
		t.Errorf("task without a due date: %+v", d.Due)
	}
	// Today's tasks now hold both; none is overdue before 09:30.
	got := must[[]Task](t)(a.Tasks.List(TaskFilter{Show: "today"}))
	if len(got) != 2 || got[0].Overdue || got[1].Overdue {
		t.Errorf("today: %d tasks", len(got))
	}
	// A time already past (the clock says 09:00): due today, without it.
	early := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{Summary: "Call", Due: When{Date: "2026-12-01", Time: "08:00"}}))
	must[int](t)(a.Tasks.Reschedule([]string{early.ID}, "2026-12-07"))
	if d := must[*TaskDetail](t)(a.Tasks.Get(early.ID)); d.Due.Date != "2026-12-07" || d.Due.Time != "" || d.Overdue {
		t.Errorf("past time: %+v, overdue %v", d.Due, d.Overdue)
	}
	// Again to the same day: nothing written.
	before = outboxSeq(t, a)
	if n := must[int](t)(a.Tasks.Reschedule([]string{late.ID}, "2026-12-07")); n != 0 {
		t.Errorf("rescheduled %d to its own day", n)
	}
	if outboxSeq(t, a) != before {
		t.Error("an unchanged task wrote a row")
	}
	// A bad ID or a bad date: nothing changes.
	if _, err := a.Tasks.Reschedule([]string{late.ID, "01JD8K2Q7XG4M9T3V5W8Y0ZB1C"}, "2026-12-08"); err == nil {
		t.Error("an unknown ID was accepted")
	}
	if _, err := a.Tasks.Reschedule([]string{late.ID}, "tomorrow"); err == nil {
		t.Error("a bad date was accepted")
	}
	if d := must[*TaskDetail](t)(a.Tasks.Get(late.ID)); d.Due.Date != "2026-12-07" {
		t.Errorf("after the errors: %+v", d.Due)
	}
}

// Subtasks are tasks with RELATED-TO the parent's UID (decision 0100).
func TestTaskSubtasks(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Home", Holds: []string{"task"}}))
	parent := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{Summary: "Backups", Tags: []string{"#homelab", "backup", "homelab"}}))
	if got := parent.Category; len(got) != 2 || got[0] != "homelab" || got[1] != "backup" {
		t.Errorf("tags: %v", got)
	}
	a1 := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{Summary: "Pick the tool", Parent: parent.ID}))
	must[*TaskDetail](t)(a.Tasks.Save(TaskInput{Summary: "NAS target", Parent: parent.ID}))
	if a1.List != parent.List || a1.Parent == nil || a1.Parent.ID != parent.ID {
		t.Fatalf("subtask: list %q, parent %+v", a1.List, a1.Parent)
	}
	must[bool](t)(a.Tasks.Complete(a1.ID))

	d := must[*TaskDetail](t)(a.Tasks.Get(parent.ID))
	if len(d.Subtasks) != 2 || d.Task.Subtasks == nil || *d.Task.Subtasks != (Progress{Done: 1, Total: 2}) {
		t.Errorf("detail: %d subtasks, progress %+v", len(d.Subtasks), d.Task.Subtasks)
	}
	if d.Created == "" || d.Updated == "" {
		t.Error("no dates")
	}

	// The board: the parent alone, with its progress; other lists keep them.
	top := must[[]Task](t)(a.Tasks.List(TaskFilter{Show: "open", TopLevel: true}))
	if len(top) != 1 || top[0].ID != parent.ID || top[0].Subtasks == nil || top[0].Subtasks.Total != 2 || top[0].Tags[0] != "homelab" {
		t.Errorf("top level: %+v", top)
	}
	if all := must[[]Task](t)(a.Tasks.List(TaskFilter{Show: "open"})); len(all) != 2 {
		t.Errorf("open tasks: %d, want the parent and the open subtask", len(all))
	}
	// Done ones still count, and show in "all".
	if all := must[[]Task](t)(a.Tasks.List(TaskFilter{Show: "all", TopLevel: true})); len(all) != 1 {
		t.Errorf("all, top level: %d", len(all))
	}
	// Tags: nil keeps them, empty clears them.
	kept := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{ID: parent.ID, Summary: "Backups!"}))
	if len(kept.Category) != 2 {
		t.Errorf("tags not kept: %v", kept.Category)
	}
	cleared := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{ID: parent.ID, Summary: "Backups!", Tags: []string{}}))
	if len(cleared.Category) != 0 {
		t.Errorf("tags not cleared: %v", cleared.Category)
	}
	// A deleted parent leaves its subtasks as tasks of their own.
	if err := a.Tasks.Delete(parent.ID); err != nil {
		t.Fatal(err)
	}
	if top := must[[]Task](t)(a.Tasks.List(TaskFilter{Show: "all", TopLevel: true})); len(top) != 2 {
		t.Errorf("after deleting the parent: %d", len(top))
	}
}
