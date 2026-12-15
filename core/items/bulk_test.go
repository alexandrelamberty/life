package items

import (
	"errors"
	"testing"

	"life/core/model"
	"life/core/store"
)

func TestSetMany(t *testing.T) {
	s := newService(t)
	a := categorize(t, s, model.TypeNote, "A", "Home")
	b := categorize(t, s, model.TypeNote, "B", "Work")
	b.Pinned = true
	if err := s.Save(ctx, b, ""); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		exprs []string
		n     int
		check func(a, b *model.Item) bool
		err   bool
	}{
		{"category", []string{"category=Home / Garden"}, 2, func(a, b *model.Item) bool {
			return model.CategoryOf(a.Meta) == "Home / Garden" && model.CategoryOf(b.Meta) == "Home / Garden"
		}, false},
		{"pin: one was pinned", []string{"pinned=true"}, 1, func(a, b *model.Item) bool { return a.Pinned && b.Pinned }, false},
		{"unchanged", []string{"pinned=true"}, 0, nil, false},
		{"tags", []string{"tags+=x"}, 2, func(a, b *model.Item) bool { return len(a.Tags) == 1 && a.Tags[0] == "x" }, false},
		{"notebook: inbox is theirs", []string{"collection=inbox"}, 0, nil, false},
		{"archive", []string{"archived=true"}, 2, func(a, b *model.Item) bool { return a.Archived && b.Archived }, false},
		{"bad expression changes nothing", []string{"pinned=maybe"}, 0, nil, true},
		{"unknown notebook changes nothing", []string{"collection=nowhere"}, 0, nil, true},
	} {
		n, err := s.SetMany(ctx, []string{a.ID, b.ID}, c.exprs)
		if (err != nil) != c.err || n != c.n {
			t.Errorf("%s: %d, %v", c.name, n, err)
			continue
		}
		ga, _ := s.DB.ItemAny(ctx, a.ID)
		gb, _ := s.DB.ItemAny(ctx, b.ID)
		if c.check != nil && !c.check(ga, gb) {
			t.Errorf("%s: %+v %+v", c.name, ga, gb)
		}
	}
	if _, err := s.SetMany(ctx, []string{a.ID, "01NOPE"}, []string{"pinned=false"}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown ID: %v", err)
	}
	if ga, _ := s.Get(ctx, a.ID); !ga.Pinned {
		t.Error("a failed SetMany changed an item")
	}
	if err := s.DeleteMany(ctx, []string{a.ID, b.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, a.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a not deleted: %v", err)
	}
}
