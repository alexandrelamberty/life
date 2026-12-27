package items

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"life/core/internal/itemgen"
	"life/core/model"
	"life/core/store"
)

var ctx = context.Background()

func newService(t *testing.T) *Service {
	t.Helper()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := New(db, "inbox")
	clock := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	s.Now = func() model.Timestamp {
		clock = clock.Add(time.Second)
		return model.Timestamp{Time: clock}
	}
	return s
}

func create(t *testing.T, s *Service, typ model.ItemType, title string) *model.Item {
	t.Helper()
	it, err := s.NewItem(typ)
	if err != nil {
		t.Fatal(err)
	}
	it.Title = title
	if typ == model.TypeMemo {
		it.Body = title
		it.Title = ""
	}
	if err := s.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	return it
}

func TestSave(t *testing.T) {
	s := newService(t)
	a := create(t, s, model.TypeNote, "A")
	b := create(t, s, model.TypeNote, "B")
	if a.CollectionID == "" || a.CollectionID != b.CollectionID {
		t.Errorf("collections %q %q", a.CollectionID, b.CollectionID)
	}
	nbs, _ := s.DB.Collections(ctx, model.KindNotebook)
	if len(nbs) != 1 || nbs[0].Slug != "inbox" {
		t.Errorf("notebooks = %+v", nbs)
	}
	created := a.Created
	a.Created = model.Timestamp{Time: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)}
	a.Title = "A2"
	if err := s.Save(ctx, a, ""); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(ctx, a.ID)
	if !got.Created.Equal(created.Time) || !got.Updated.After(created.Time) || got.Title != "A2" {
		t.Errorf("created %v updated %v title %q", got.Created, got.Updated, got.Title)
	}
	err := s.Save(ctx, a, "work")
	var ve *model.ValidationError
	if !errors.As(err, &ve) || ve.Field != "collection" {
		t.Errorf("unknown notebook: %v", err)
	}
}

func TestResolve(t *testing.T) {
	s := newService(t)
	golang := create(t, s, model.TypeNote, "Go")
	gotips := create(t, s, model.TypeNote, "Go tips")
	create(t, s, model.TypeNote, "Going places")
	unique := create(t, s, model.TypeNote, "Unique words here")
	idea := create(t, s, model.TypeIdea, "Read-later app")
	memo := create(t, s, model.TypeMemo, "Buy milk")
	archived := create(t, s, model.TypeNote, "Old stuff")
	if _, err := s.SetArchived(ctx, archived, true); err != nil {
		t.Fatal(err)
	}
	gone := create(t, s, model.TypeNote, "Deleted thing")
	if err := s.Delete(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		typ  model.ItemType
		ref  string
		want *model.Item
		err  string // "notfound", "ambiguous", "invalid"
	}{
		{"full id", model.TypeNote, golang.ID, golang, ""},
		{"lower-case id", "", golang.ID[:0] + lower(golang.ID), golang, ""},
		{"id of another type", model.TypeNote, idea.ID, nil, "notfound"},
		{"exact title wins over substrings", model.TypeNote, "go", golang, ""},
		{"single substring", model.TypeNote, "tips", gotips, ""},
		{"several substrings", model.TypeNote, "goi", nil, ""},
		{"ambiguous substring", model.TypeNote, "o", nil, "ambiguous"},
		{"words", model.TypeNote, "unique words", unique, ""},
		{"memo by body", model.TypeMemo, "milk", memo, ""},
		{"archived", model.TypeNote, "old stuff", archived, ""},
		{"deleted", model.TypeNote, "deleted thing", nil, "notfound"},
		{"deleted id", model.TypeNote, gone.ID, nil, "notfound"},
		{"no match", "", "zzz", nil, "notfound"},
		{"empty", "", " ", nil, "invalid"},
	}
	for _, c := range cases {
		if c.name == "several substrings" {
			c.want = s.mustFind(t, "Going places")
		}
		got, err := s.Resolve(ctx, c.typ, c.ref)
		var amb *AmbiguousError
		var ve *model.ValidationError
		switch c.err {
		case "":
			if err != nil || got.ID != c.want.ID {
				t.Errorf("%s: got %v, %v; want %s", c.name, got, err, c.want.ID)
			}
		case "notfound":
			if !errors.Is(err, ErrNotFound) {
				t.Errorf("%s: err = %v, want not found", c.name, err)
			}
		case "ambiguous":
			if !errors.As(err, &amb) || len(amb.Matches) < 2 {
				t.Errorf("%s: err = %v, want ambiguous", c.name, err)
			}
		case "invalid":
			if !errors.As(err, &ve) {
				t.Errorf("%s: err = %v, want validation error", c.name, err)
			}
		}
	}

	// ID prefixes: unique, ambiguous, and too short to be a prefix.
	var all []string
	for _, it := range []*model.Item{golang, gotips, unique, idea, memo, archived, gone, s.mustFind(t, "Going places")} {
		all = append(all, it.ID)
	}
	if got, err := s.Resolve(ctx, "", lower(uniquePrefix(unique.ID, all))); err != nil || got.ID != unique.ID {
		t.Errorf("unique prefix: %v %v", got, err)
	}
	// All IDs share their time prefix (same millisecond range).
	if _, err := s.Resolve(ctx, "", golang.ID[:4]); !errors.As(err, new(*AmbiguousError)) {
		t.Errorf("shared prefix: %v", err)
	}
}

func (s *Service) mustFind(t *testing.T, title string) *model.Item {
	t.Helper()
	items, err := s.DB.Items(ctx, store.ItemFilter{TitleLike: title})
	if err != nil || len(items) != 1 {
		t.Fatalf("find %q: %v %v", title, items, err)
	}
	return items[0]
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func TestApply(t *testing.T) {
	id1, id2 := model.NewID(), model.NewID()
	base := func() *model.Item {
		return &model.Item{Type: model.TypeProject, Title: "P", Tags: []string{"a", "b"}, Links: []model.Ref{{ItemID: id1}},
			Meta: &model.ProjectMeta{Status: model.ProjectPlanned}, Extra: map[string]any{"keep": "x"}}
	}
	cases := []struct {
		exprs []string
		check func(*model.Item, SetResult) bool
		err   bool
	}{
		{[]string{"title=New title"}, func(it *model.Item, _ SetResult) bool { return it.Title == "New title" }, false},
		{[]string{"title=a=b"}, func(it *model.Item, _ SetResult) bool { return it.Title == "a=b" }, false},
		{[]string{"status=active", "due=2026-12-01"}, func(it *model.Item, _ SetResult) bool {
			m := it.Meta.(*model.ProjectMeta)
			return m.Status == "active" && m.Due == "2026-12-01"
		}, false},
		{[]string{"due="}, func(it *model.Item, _ SetResult) bool { return it.Meta.(*model.ProjectMeta).Due == "" }, false},
		{[]string{"tags+=Go, b"}, func(it *model.Item, _ SetResult) bool { return reflect.DeepEqual(it.Tags, []string{"a", "b", "go"}) }, false},
		{[]string{"tags-=a"}, func(it *model.Item, _ SetResult) bool { return reflect.DeepEqual(it.Tags, []string{"b"}) }, false},
		{[]string{"tags=x,y"}, func(it *model.Item, _ SetResult) bool { return reflect.DeepEqual(it.Tags, []string{"x", "y"}) }, false},
		{[]string{"tags="}, func(it *model.Item, _ SetResult) bool { return len(it.Tags) == 0 }, false},
		{[]string{"links+=" + id2}, func(it *model.Item, _ SetResult) bool { return len(it.Links) == 2 && it.Links[1].ItemID == id2 }, false},
		{[]string{"links-=" + id1}, func(it *model.Item, _ SetResult) bool { return len(it.Links) == 0 }, false},
		{[]string{"pinned=yes", "archived=true"}, func(it *model.Item, _ SetResult) bool { return it.Pinned && it.Archived }, false},
		{[]string{"collection=work"}, func(_ *model.Item, r SetResult) bool { return r.Collection == "work" }, false},
		{[]string{"count=3", "flag=true", "list=[a, b]", "word=hello"}, func(it *model.Item, _ SetResult) bool {
			return it.Extra["count"] == json.Number("3") && it.Extra["flag"] == true &&
				reflect.DeepEqual(it.Extra["list"], []any{"a", "b"}) && it.Extra["word"] == "hello"
		}, false},
		{[]string{"keep="}, func(it *model.Item, _ SetResult) bool { _, ok := it.Extra["keep"]; return !ok }, false},
		{[]string{"sources=https://a.org https://b.org", "sources+=https://c.org, https://a.org", "sources-=https://b.org"},
			func(it *model.Item, _ SetResult) bool {
				return reflect.DeepEqual(it.Meta.(*model.ProjectMeta).Sources, []string{"https://a.org", "https://c.org"})
			}, false},
		{[]string{"websites+=https://w.org", "websites="}, func(it *model.Item, _ SetResult) bool {
			return it.Meta.(*model.ProjectMeta).Websites == nil
		}, false},
		{[]string{"type=note"}, nil, true},
		{[]string{"id=x"}, nil, true},
		{[]string{"rev=3"}, nil, true},
		{[]string{"title"}, nil, true},
		{[]string{"=x"}, nil, true},
		{[]string{"status+=x"}, nil, true},
		{[]string{"pinned=maybe"}, nil, true},
		{[]string{"links=nope"}, nil, true},
		{[]string{"collection="}, nil, true},
	}
	for _, c := range cases {
		it := base()
		res, err := Apply(it, c.exprs)
		if c.err {
			var ve *model.ValidationError
			if !errors.As(err, &ve) {
				t.Errorf("%v: err = %v, want validation error", c.exprs, err)
			}
			continue
		}
		if err != nil || !c.check(it, res) {
			t.Errorf("%v: err = %v, item %+v meta %+v extra %v", c.exprs, err, it, it.Meta, it.Extra)
		}
	}
}

// TestApplyArticle: an article's website fields are set like any field;
// its fields of schema 1 are refused, not kept as extra keys a document
// would drop (decision 0127).
func TestApplyArticle(t *testing.T) {
	art := func() *model.Item {
		m, _ := model.NewMeta(model.TypeArticle)
		return &model.Item{Type: model.TypeArticle, Title: "A", Meta: m, Extra: map[string]any{}}
	}
	it := art()
	if _, err := Apply(it, []string{"status=published", "published=2026-12-21", "summary=Short"}); err != nil {
		t.Fatal(err)
	}
	if m := it.Meta.(*model.ArticleMeta); m.Status != model.WebPublished || m.Published != "2026-12-21" || m.Summary != "Short" {
		t.Errorf("meta %+v", m)
	}
	for _, e := range []string{"read_status=unread", "rating=4", "site=Example"} {
		it := art()
		var ve *model.ValidationError
		if _, err := Apply(it, []string{e}); !errors.As(err, &ve) || len(it.Extra) != 0 {
			t.Errorf("%s: err %v, extra %v", e, err, it.Extra)
		}
	}
	// Clearing one is fine: there is nothing to clear.
	if _, err := Apply(art(), []string{"rating="}); err != nil {
		t.Errorf("rating=: %v", err)
	}
}

func TestConvert(t *testing.T) {
	idea := &model.Item{Type: model.TypeIdea, Title: "I", Meta: &model.IdeaMeta{Status: model.IdeaGrowing}, Extra: map[string]any{"due": "2026-12-01"}}
	if err := Convert(idea, model.TypeProject); err != nil {
		t.Fatal(err)
	}
	pm := idea.Meta.(*model.ProjectMeta)
	if pm.Status != model.ProjectPlanned || pm.Due != "2026-12-01" || idea.Extra["idea_status"] != "growing" {
		t.Errorf("idea → project: meta %+v extra %v", pm, idea.Extra)
	}
	pm.Status = model.ProjectActive
	if err := Convert(idea, model.TypeIdea); err != nil {
		t.Fatal(err)
	}
	if im := idea.Meta.(*model.IdeaMeta); im.Status != model.IdeaGrowing || idea.Extra["project_status"] != "active" || idea.Extra["due"] != "2026-12-01" {
		t.Errorf("back to idea: meta %+v extra %v", im, idea.Extra)
	}

	// A bookmark's read_status is no article field, and was one in schema 1,
	// which a document drops: it is kept as bookmark_read_status, so it
	// survives an edit and comes back (decision 0127).
	for _, rs := range []model.ReadStatus{model.ReadUnread, ""} {
		bm := &model.Item{Type: model.TypeBookmark, Title: "B", Meta: &model.BookmarkMeta{URL: "https://go.dev", ReadStatus: rs}, Extra: map[string]any{}}
		if err := Convert(bm, model.TypeArticle); err != nil {
			t.Fatal(err)
		}
		am := bm.Meta.(*model.ArticleMeta)
		if am.Status != model.WebDraft || am.URL != "https://go.dev" || bm.Extra["read_status"] != nil {
			t.Errorf("bookmark %q → article: meta %+v extra %v", rs, am, bm.Extra)
		}
		if want := string(rs); rs != "" && bm.Extra["bookmark_read_status"] != want {
			t.Errorf("bookmark %q → article: extra %v", rs, bm.Extra)
		}
		if err := Convert(bm, model.TypeBookmark); err != nil {
			t.Fatal(err)
		}
		if m := bm.Meta.(*model.BookmarkMeta); m.ReadStatus != rs || len(bm.Extra) != 0 {
			t.Errorf("bookmark %q back: meta %+v extra %v", rs, m, bm.Extra)
		}
	}
	// A published article's status is no project status: it waits in extra.
	art := &model.Item{Type: model.TypeArticle, Title: "A", Meta: &model.ArticleMeta{WebFields: model.WebFields{Status: model.WebPublished, Published: "2026-12-07"}}, Extra: map[string]any{}}
	if err := Convert(art, model.TypeProject); err != nil {
		t.Fatal(err)
	}
	if art.Extra["article_status"] != "published" || art.Extra["published"] != "2026-12-07" {
		t.Errorf("article → project: extra %v", art.Extra)
	}
	if err := Convert(art, model.TypeArticle); err != nil {
		t.Fatal(err)
	}
	if am := art.Meta.(*model.ArticleMeta); am.Status != model.WebPublished || am.Published != "2026-12-07" || len(art.Extra) != 0 {
		t.Errorf("article back: meta %+v extra %v", am, art.Extra)
	}

	memo := &model.Item{Type: model.TypeMemo, Body: "Call Bob\nabout it", Meta: &model.MemoMeta{}, Extra: map[string]any{}}
	if err := Convert(memo, model.TypeNote); err != nil || memo.Title != "Call Bob" {
		t.Errorf("memo → note: title %q, %v", memo.Title, err)
	}
	if err := Convert(memo, "recipe"); err == nil {
		t.Error("unknown type accepted")
	}
}

// Converting to any type and back gives the original fields, and every
// intermediate item is valid.
func TestConvertRoundTripProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		it := itemgen.Item(itemgen.ID().Draw(t, "coll")).Draw(t, "item")
		if it.Type == model.TypeMemo && strings.TrimSpace(it.Title) == "" {
			it.Title = "t" // a titled memo round-trips exactly
		}
		before, _ := json.Marshal(it)
		via := rapid.SampledFrom(model.ItemTypes).Draw(t, "via")
		from := it.Type
		if err := Convert(it, via); err != nil {
			t.Fatal(err)
		}
		if err := it.Validate(); err != nil {
			t.Fatalf("invalid after convert to %s: %v", via, err)
		}
		if err := Convert(it, from); err != nil {
			t.Fatal(err)
		}
		after, _ := json.Marshal(it)
		if string(before) != string(after) {
			t.Fatalf("round trip via %s:\nbefore %s\nafter  %s", via, before, after)
		}
	})
}

func TestPromote(t *testing.T) {
	s := newService(t)
	idea := create(t, s, model.TypeIdea, "Read-later app")
	idea.Tags = []string{"selfhost"}
	if err := s.Save(ctx, idea, ""); err != nil {
		t.Fatal(err)
	}
	p, err := s.Promote(ctx, idea)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(ctx, idea.ID)
	if got.Meta.(*model.IdeaMeta).PromotedTo != p.ID || len(got.Links) != 1 || got.Links[0].ItemID != p.ID {
		t.Errorf("idea after promote: %+v %+v", got, got.Meta)
	}
	proj, _ := s.Get(ctx, p.ID)
	if proj.Type != model.TypeProject || proj.Title != "Read-later app" || proj.Links[0].ItemID != idea.ID ||
		!reflect.DeepEqual(proj.Tags, []string{"selfhost"}) || proj.CollectionID != idea.CollectionID {
		t.Errorf("project: %+v", proj)
	}
	if _, err := s.Promote(ctx, got); err == nil {
		t.Error("second promote accepted")
	}
	note := create(t, s, model.TypeNote, "N")
	if _, err := s.Promote(ctx, note); err == nil {
		t.Error("promoting a note accepted")
	}
}

// uniquePrefix returns the shortest prefix (4+ characters) of id that no
// other ID starts with. IDs made in the same millisecond share most of their
// characters, so a fixed length is not enough.
func uniquePrefix(id string, all []string) string {
	for n := 4; n < len(id); n++ {
		shared := false
		for _, o := range all {
			if o != id && strings.HasPrefix(o, id[:n]) {
				shared = true
			}
		}
		if !shared {
			return id[:n]
		}
	}
	return id
}
