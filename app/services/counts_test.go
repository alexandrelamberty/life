package services

import (
	"reflect"
	"testing"
	"time"
)

// The menu's counts (decision 0099): items by type and notebook, open tasks
// and today's, contacts, and the saved filters'.
func TestCounts(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	work := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "notebook", Name: "Work"}))
	home := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "notebook", Name: "Home"}))
	linux := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Linux", Notebook: work.Slug, Tags: []string{"linux"}}))
	must[*Item](t)(a.Items.Set(linux.ID, []string{"category=Software"}))
	must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Vim", Notebook: work.Slug, Tags: []string{"linux"}}))
	must[*Item](t)(a.Items.Create(NewItem{Type: "memo", Body: "Buy milk", Notebook: home.Slug}))
	old := must[*Item](t)(a.Items.Create(NewItem{Type: "idea", Title: "Old idea", Notebook: home.Slug}))
	must[*Item](t)(a.Items.Set(old.ID, []string{"archived=true"}))
	must[*Item](t)(a.Items.NewBoard("Plan", work.Slug))

	todo := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Todo", Holds: []string{"task"}}))
	must[*TaskDetail](t)(a.Tasks.Save(TaskInput{List: todo.Slug, Summary: "Late", Due: When{Date: "2020-01-02"}}))
	must[*TaskDetail](t)(a.Tasks.Save(TaskInput{List: todo.Slug, Summary: "Later", Due: When{Date: "2100-01-02"}}))
	must[*TaskDetail](t)(a.Tasks.Save(TaskInput{List: todo.Slug, Summary: "Someday"}))
	done := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{List: todo.Slug, Summary: "Done", Due: When{Date: "2020-01-01"}}))
	must[bool](t)(a.Tasks.Complete(done.ID))
	must[[]Collection](t)(a.Tasks.NewShoppingList("Groceries"))
	must[*TaskDetail](t)(a.Tasks.Save(TaskInput{List: "groceries", Summary: "Bread", Due: When{Date: "2020-01-02"}}))

	book := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "addressbook", Name: "Friends"}))
	must[*Contact](t)(a.Contacts.Save(ContactInput{Name: "Ann Lee", Book: book.Slug}))
	must[*Contact](t)(a.Contacts.Save(ContactInput{Name: "Bob Ray", Book: book.Slug}))

	// newApp's clock is fixed at 2026-12-07 09:00 in Brussels: everything
	// above was written then.
	since := time.Date(2026, 12, 7, 7, 0, 0, 0, time.UTC).Format(time.RFC3339)
	c := must[*Counts](t)(a.Items.Counts([]ItemFilter{
		{Tags: []string{"linux"}, UpdatedFrom: since},
		{Type: "note", NoCategory: true},
		{Tags: []string{"linux"}, UpdatedBefore: since},
		{Pinned: true},
	}))
	want := &Counts{
		All:       4,
		Types:     map[string]int{"note": 2, "memo": 1, "board": 1},
		Notebooks: map[string]int{work.Slug: 3, home.Slug: 1},
		Tasks:     3, // the shopping list's and the done one left out
		Today:     1, // only the late one: no date and later ones are not due
		Contacts:  2,
		// A whiteboard is a note without a category: the second filter
		// counts it (it does not leave boards out); the menu's Notes does not.
		Filters: []int{2, 2, 0, 0},
	}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("counts =\n%+v\nwant\n%+v", c, want)
	}

	if _, err := a.Items.Counts([]ItemFilter{{UpdatedFrom: "last week"}}); err == nil {
		t.Error("a period that is not a time was accepted")
	}
	if c := must[*Counts](t)(a.Items.Counts(nil)); c.Filters == nil || len(c.Filters) != 0 {
		t.Errorf("no filters: %v", c.Filters)
	}
	// The list takes the new filters too.
	if got := must[[]ItemSummary](t)(a.Items.List(ItemFilter{Type: "note", Boards: "exclude", NoCategory: true})); len(got) != 1 || got[0].Title != "Vim" {
		t.Errorf("list without a category: %+v", got)
	}
}

// Saved filters (decision 0099): kept in the device's preferences, in order,
// with IDs; SetPrefs leaves them alone.
func TestSavedFilters(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	got := must[[]SavedFilter](t)(a.Settings.SetSavedFilters([]SavedFilter{
		{Name: "  #linux · this month ", Query: "?tag=linux&period=month"},
		{Name: "Pinned", Query: "only=pinned"},
		{Name: "Boards", Type: "board"},
	}))
	if len(got) != 3 || got[0].Name != "#linux · this month" || got[0].Query != "tag=linux&period=month" || got[2].Type != "board" {
		t.Fatalf("saved: %+v", got)
	}
	for _, f := range got {
		if len(f.ID) != 26 {
			t.Errorf("%q: ID %q", f.Name, f.ID)
		}
	}
	p := must[Prefs](t)(a.Settings.Prefs())
	if !reflect.DeepEqual(p.SavedFilters, got) {
		t.Errorf("prefs: %+v", p.SavedFilters)
	}

	// A page with older preferences does not drop them.
	if err := a.Settings.SetPrefs(Prefs{Theme: "dark"}); err != nil {
		t.Fatal(err)
	}
	if p := must[Prefs](t)(a.Settings.Prefs()); p.Theme != "dark" || len(p.SavedFilters) != 3 {
		t.Errorf("after SetPrefs: %+v", p)
	}

	// Reorder and rename keep the IDs; a repeated ID gets a new one.
	again := must[[]SavedFilter](t)(a.Settings.SetSavedFilters([]SavedFilter{{ID: got[1].ID, Name: "Pins", Query: got[1].Query}, got[0], {ID: got[0].ID, Name: "Copy"}}))
	if again[0].ID != got[1].ID || again[0].Name != "Pins" || again[1].ID != got[0].ID || again[2].ID == got[0].ID {
		t.Errorf("reordered: %+v", again)
	}

	for name, bad := range map[string]SavedFilter{
		"no name":      {Name: " "},
		"unknown list": {Name: "x", Type: "song"},
		"bad query":    {Name: "x", Query: "tag=%zz"},
	} {
		if _, err := a.Settings.SetSavedFilters([]SavedFilter{bad}); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if p := must[Prefs](t)(a.Settings.Prefs()); len(p.SavedFilters) != 3 {
		t.Errorf("a refused change changed them: %+v", p.SavedFilters)
	}
	if got := must[[]SavedFilter](t)(a.Settings.SetSavedFilters(nil)); len(got) != 0 {
		t.Errorf("cleared: %+v", got)
	}
}
