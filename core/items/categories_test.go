package items

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"life/core/model"
	"life/core/store"
)

// flat writes a tree as "path count/total" lines, empty ones marked.
func flat(ns []*CategoryNode) []string {
	var out []string
	var walk func(ns []*CategoryNode, depth int)
	walk = func(ns []*CategoryNode, depth int) {
		for _, n := range ns {
			line := strings.Repeat(" ", depth) + n.Name + " " + string(rune('0'+n.Count)) + "/" + string(rune('0'+n.Total))
			if n.Empty {
				line += " empty"
			}
			out = append(out, line)
			walk(n.Children, depth+1)
		}
	}
	walk(ns, 0)
	return out
}

func TestCategoryTree(t *testing.T) {
	cc := func(c string, n int) store.CategoryCount { return store.CategoryCount{Category: c, Count: n} }
	for _, c := range []struct {
		name   string
		counts []store.CategoryCount
		empty  []string
		want   []string
	}{
		{"none", nil, nil, nil},
		{"levels", []store.CategoryCount{cc("Home / Garden", 2), cc("Home", 1), cc("Work", 3)}, nil,
			[]string{"Home 1/3", " Garden 2/2", "Work 3/3"}},
		{"implied level", []store.CategoryCount{cc("a / b / c", 1)}, nil,
			[]string{"a 0/1", " b 0/1", "  c 1/1"}},
		{"case merged, first spelling", []store.CategoryCount{cc("Home", 1), cc("home / x", 1), cc("HOME / X", 2)}, nil,
			[]string{"Home 1/4", " x 3/3"}},
		{"sorted", []store.CategoryCount{cc("b", 1), cc("A", 1), cc("a / z", 1), cc("a / Y", 1)}, nil,
			[]string{"A 1/3", " Y 1/1", " z 1/1", "b 1/1"}},
		{"empty categories", []store.CategoryCount{cc("Home", 1)}, []string{"Drafts", "home / Attic", "Home"},
			[]string{"Drafts 0/0 empty", "Home 1/1", " Attic 0/0 empty"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := flat(CategoryTree(c.counts, c.empty))
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("tree\n got %q\nwant %q", got, c.want)
			}
		})
	}
	if tr := CategoryTree(nil, nil); tr == nil {
		t.Error("an empty tree is nil, want []")
	}
	tr := CategoryTree([]store.CategoryCount{cc("Home / Garden", 1)}, nil)
	if tr[0].Children[0].Path != "Home / Garden" {
		t.Errorf("path %q", tr[0].Children[0].Path)
	}
}

func categorize(t *testing.T, s *Service, typ model.ItemType, title, cat string) *model.Item {
	t.Helper()
	it := create(t, s, typ, title)
	model.SetCategory(it.Meta, cat)
	if err := s.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	return it
}

func categoryOf(t *testing.T, s *Service, id string) string {
	t.Helper()
	it, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return model.CategoryOf(it.Meta)
}

func TestMoveAndRemoveCategory(t *testing.T) {
	type item struct{ title, cat string }
	notes := []item{{"Rake", "Home / Garden"}, {"Bills", "Home"}, {"Saw", "Home / Garden / Tools"}, {"Desk", "Work"}}
	for _, c := range []struct {
		name    string
		empty   []string
		run     func(s *Service) (int, error)
		n       int
		want    map[string]string // title → category
		wantEmp []string
		err     string
	}{
		{name: "rename", run: func(s *Service) (int, error) { return s.MoveCategory(ctx, model.TypeNote, "home", "House") },
			n: 3, want: map[string]string{"Rake": "House / Garden", "Bills": "House", "Saw": "House / Garden / Tools", "Desk": "Work"}},
		{name: "move under another", run: func(s *Service) (int, error) {
			return s.MoveCategory(ctx, model.TypeNote, "Home / Garden", "Work / Garden")
		}, n: 2, want: map[string]string{"Rake": "Work / Garden", "Bills": "Home", "Saw": "Work / Garden / Tools", "Desk": "Work"}},
		{name: "merge into existing", run: func(s *Service) (int, error) { return s.MoveCategory(ctx, model.TypeNote, "work", "Home") },
			n: 1, want: map[string]string{"Desk": "Home", "Bills": "Home"}},
		{name: "case only", run: func(s *Service) (int, error) { return s.MoveCategory(ctx, model.TypeNote, "Work", "work") },
			n: 1, want: map[string]string{"Desk": "work"}},
		{name: "into itself", run: func(s *Service) (int, error) { return s.MoveCategory(ctx, model.TypeNote, "Home", "Home / x") },
			err: "inside"},
		{name: "unknown", run: func(s *Service) (int, error) { return s.MoveCategory(ctx, model.TypeNote, "Nowhere", "x") },
			err: "not found"},
		{name: "empty target", run: func(s *Service) (int, error) { return s.MoveCategory(ctx, model.TypeNote, "Home", " / ") },
			err: "empty category"},
		{name: "no categories on ideas", run: func(s *Service) (int, error) { return s.MoveCategory(ctx, model.TypeIdea, "a", "b") },
			err: "have no categories"},
		{name: "remove to the parent", run: func(s *Service) (int, error) {
			return s.RemoveCategory(ctx, model.TypeNote, "Home / Garden", "Home")
		}, n: 2, want: map[string]string{"Rake": "Home", "Saw": "Home / Tools", "Bills": "Home"}},
		{name: "remove to none", run: func(s *Service) (int, error) { return s.RemoveCategory(ctx, model.TypeNote, "home", "") },
			n: 3, want: map[string]string{"Rake": "Garden", "Bills": "", "Saw": "Garden / Tools", "Desk": "Work"}},
		{name: "remove to another", run: func(s *Service) (int, error) { return s.RemoveCategory(ctx, model.TypeNote, "Work", "Home") },
			n: 1, want: map[string]string{"Desk": "Home"}},
		{name: "remove into itself", run: func(s *Service) (int, error) {
			return s.RemoveCategory(ctx, model.TypeNote, "Home", "Home / Garden")
		}, err: "inside"},
		{name: "empty categories follow a move", empty: []string{"Home / Attic", "Drafts"},
			run: func(s *Service) (int, error) { return s.MoveCategory(ctx, model.TypeNote, "Home", "House") },
			n:   3, wantEmp: []string{"Drafts", "House / Attic"}},
		{name: "move an empty category", empty: []string{"Drafts"},
			run: func(s *Service) (int, error) { return s.MoveCategory(ctx, model.TypeNote, "drafts", "Work / Drafts") },
			n:   0, wantEmp: []string{"Work / Drafts"}},
		{name: "remove an empty category", empty: []string{"Drafts", "Drafts / Old"},
			run: func(s *Service) (int, error) { return s.RemoveCategory(ctx, model.TypeNote, "Drafts", "") },
			n:   0, wantEmp: []string{"Old"}},
		{name: "remove drops its own empty entry", empty: []string{"Home / Garden"},
			run: func(s *Service) (int, error) { return s.RemoveCategory(ctx, model.TypeNote, "Home / Garden", "Home") },
			n:   2, wantEmp: nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newService(t)
			ids := map[string]string{}
			for _, it := range notes {
				ids[it.title] = categorize(t, s, model.TypeNote, it.title, it.cat).ID
			}
			project := categorize(t, s, model.TypeProject, "Shed", "Home")
			for _, e := range c.empty {
				if _, err := s.AddCategory(ctx, model.TypeNote, e); err != nil {
					t.Fatal(err)
				}
			}
			n, err := c.run(s)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("err %v, want %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if n != c.n {
				t.Errorf("%d items changed, want %d", n, c.n)
			}
			queued := map[string]string{} // the outbox payload of each item: what syncs
			out, _ := s.DB.Outbox(ctx)
			for _, e := range out {
				var it struct {
					Meta struct{ Category string }
				}
				if json.Unmarshal([]byte(e.Payload), &it) == nil {
					queued[e.EntityID] = it.Meta.Category
				}
			}
			for title, want := range c.want {
				if got := categoryOf(t, s, ids[title]); got != want {
					t.Errorf("%s: %q, want %q", title, got, want)
				}
				if queued[ids[title]] != want {
					t.Errorf("%s: outbox has %q, want %q", title, queued[ids[title]], want)
				}
			}
			if got := categoryOf(t, s, project.ID); got != "Home" {
				t.Errorf("project moved too: %q", got)
			}
			if c.empty != nil || c.wantEmp != nil {
				got, _ := s.EmptyCategories(ctx, model.TypeNote)
				if !reflect.DeepEqual(got, c.wantEmp) {
					t.Errorf("empty categories %q, want %q", got, c.wantEmp)
				}
			}
		})
	}
}

func TestAddCategory(t *testing.T) {
	s := newService(t)
	categorize(t, s, model.TypeArticle, "Post", "Reading / Later")
	for _, c := range []struct {
		cat   string
		added bool
		err   string
	}{
		{"Drafts", true, ""}, {"drafts", false, ""}, {"reading / later", false, ""},
		{"Reading", true, ""}, // only a lower level has items: kept so it shows when they move out
		{"a/ b", true, ""}, {" / ", false, "empty"},
	} {
		added, err := s.AddCategory(ctx, model.TypeArticle, c.cat)
		if added != c.added || (err == nil) != (c.err == "") || (err != nil && !strings.Contains(err.Error(), c.err)) {
			t.Errorf("AddCategory(%q) = %v, %v", c.cat, added, err)
		}
	}
	got, _ := s.EmptyCategories(ctx, model.TypeArticle)
	if want := []string{"a / b", "Drafts", "Reading"}; !reflect.DeepEqual(got, want) {
		t.Errorf("empty %q, want %q", got, want)
	}
	if e, _ := s.EmptyCategories(ctx, model.TypeNote); e != nil {
		t.Errorf("notes share the articles' empty categories: %q", e)
	}
	tree, err := s.Categories(ctx, model.TypeArticle)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a 0/0 empty", " b 0/0 empty", "Drafts 0/0 empty", "Reading 0/1", " Later 1/1"}; !reflect.DeepEqual(flat(tree), want) {
		t.Errorf("tree %q", flat(tree))
	}
	if _, err := s.RemoveCategory(ctx, model.TypeArticle, "nothing", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("remove unknown: %v", err)
	}
	if _, err := s.Categories(ctx, model.TypeMemo); err == nil {
		t.Error("memo categories")
	}
}
