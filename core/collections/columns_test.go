package collections

import (
	"errors"
	"slices"
	"testing"

	"life/core/model"
)

func slugs(cs []*model.Collection) []string {
	out := []string{}
	for _, c := range cs {
		out = append(out, c.Slug)
	}
	return out
}

// The task board's columns: the device's choice, in its order, skipping
// what is gone; else every collection that takes tasks, by name.
func TestTaskColumns(t *testing.T) {
	cases := []struct {
		name       string
		choose     []string // slugs; nil = nothing chosen
		deleted    string   // slug deleted after choosing
		eventsOnly string   // slug that stops taking tasks after choosing
		want       []string
		wantChosen bool
	}{
		{"nothing chosen: all by name", nil, "", "", []string{"home", "school", "work"}, false},
		{"chosen, in order", []string{"work", "home"}, "", "", []string{"work", "home"}, true},
		{"one chosen", []string{"school"}, "", "", []string{"school"}, true},
		{"deleted one skipped", []string{"work", "school"}, "school", "", []string{"work"}, true},
		{"one that stops taking tasks skipped", []string{"work", "home"}, "", "home", []string{"work"}, true},
		{"all chosen gone: all", []string{"school"}, "school", "", []string{"home", "work"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newService(t)
			bySlug := map[string]*model.Collection{}
			// Created out of name order; "trips" takes no tasks.
			for _, slug := range []string{"work", "home", "school"} {
				bySlug[slug] = create(t, s, model.KindCalendar, slug, all...)
			}
			create(t, s, model.KindCalendar, "trips", events...)
			var ids []string
			for _, slug := range tc.choose {
				ids = append(ids, bySlug[slug].ID)
			}
			if err := s.SetTaskColumns(ctx, ids); err != nil {
				t.Fatal(err)
			}
			if tc.deleted != "" {
				if err := s.Delete(ctx, bySlug[tc.deleted].ID); err != nil {
					t.Fatal(err)
				}
			}
			if tc.eventsOnly != "" {
				if _, err := s.Update(ctx, bySlug[tc.eventsOnly].ID, Changes{Components: events}); err != nil {
					t.Fatal(err)
				}
			}
			got, chosen, err := s.TaskColumns(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(slugs(got), tc.want) || chosen != tc.wantChosen {
				t.Errorf("TaskColumns = %v, %v; want %v, %v", slugs(got), chosen, tc.want, tc.wantChosen)
			}
		})
	}
}

func TestSetTaskColumnsRefuses(t *testing.T) {
	s := newService(t)
	home := create(t, s, model.KindCalendar, "home", all...)
	trips := create(t, s, model.KindCalendar, "trips", events...)
	inbox := create(t, s, model.KindNotebook, "inbox")
	cases := []struct {
		name string
		ids  []string
	}{
		{"twice", []string{home.ID, home.ID}},
		{"takes no tasks", []string{home.ID, trips.ID}},
		{"a notebook", []string{inbox.ID}},
	}
	for _, tc := range cases {
		var ve *model.ValidationError
		if err := s.SetTaskColumns(ctx, tc.ids); !errors.As(err, &ve) {
			t.Errorf("%s: err = %v, want a validation error", tc.name, err)
		}
	}
	if err := s.SetTaskColumns(ctx, []string{"no-such-id"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown ID: err = %v, want ErrNotFound", err)
	}
	// A refused choice leaves the old one; an empty list clears it.
	if err := s.SetTaskColumns(ctx, []string{home.ID}); err != nil {
		t.Fatal(err)
	}
	if _, chosen, _ := s.TaskColumns(ctx); !chosen {
		t.Error("choice not kept")
	}
	if err := s.SetTaskColumns(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, chosen, _ := s.TaskColumns(ctx); chosen {
		t.Error("choice not cleared")
	}
}

func TestShoppingLists(t *testing.T) {
	s := newService(t)
	work := create(t, s, model.KindCalendar, "work", all...)
	food := create(t, s, model.KindCalendar, "groceries", all...)
	diy := create(t, s, model.KindCalendar, "diy", all...)
	trips := create(t, s, model.KindCalendar, "trips", events...)

	if got := shopping(t, s); len(got) != 0 {
		t.Fatalf("none chosen: %v", slugs(got))
	}
	if err := s.SetShoppingLists(ctx, []string{food.ID, diy.ID}); err != nil {
		t.Fatal(err)
	}
	if got := shopping(t, s); !slices.Equal(slugs(got), []string{"groceries", "diy"}) {
		t.Errorf("shopping lists %v", slugs(got))
	}
	// The board's default leaves the shopping lists out; a choice does not.
	if got, chosen, _ := s.TaskColumns(ctx); chosen || !slices.Equal(slugs(got), []string{"work"}) {
		t.Errorf("default columns %v, %v", slugs(got), chosen)
	}
	if err := s.SetTaskColumns(ctx, []string{food.ID, work.ID}); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := s.TaskColumns(ctx); !slices.Equal(slugs(got), []string{"groceries", "work"}) {
		t.Errorf("chosen columns %v", slugs(got))
	}
	// Deleted lists are skipped; the rules are the columns'.
	if err := s.Delete(ctx, diy.ID); err != nil {
		t.Fatal(err)
	}
	if got := shopping(t, s); !slices.Equal(slugs(got), []string{"groceries"}) {
		t.Errorf("after delete %v", slugs(got))
	}
	var ve *model.ValidationError
	if err := s.SetShoppingLists(ctx, []string{trips.ID}); !errors.As(err, &ve) {
		t.Errorf("an events calendar: %v", err)
	}
	if err := s.SetShoppingLists(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got := shopping(t, s); len(got) != 0 {
		t.Errorf("not cleared: %v", slugs(got))
	}
}

func shopping(t *testing.T, s *Service) []*model.Collection {
	t.Helper()
	cs, err := s.ShoppingLists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return cs
}
