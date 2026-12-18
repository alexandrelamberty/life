package bookmarks

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"life/core/items"
	"life/core/model"
	"life/core/store"
)

func TestLibraryViews(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	mk := func(id, url, category, status string, created time.Time, archived bool) *model.Item {
		return &model.Item{ID: id, Type: model.TypeBookmark, Title: id, Tags: []string{}, Archived: archived,
			Created: model.Timestamp{Time: created},
			Meta:    &model.BookmarkMeta{URL: url, Category: category, ReadStatus: model.ReadStatus(status)}}
	}
	its := []*model.Item{
		mk("sorted", "https://a.org/", "Toolbar / AI", "", now.Add(-30*24*time.Hour), false),
		mk("none", "https://b.org/", "", "", now.Add(-2*24*time.Hour), false),
		mk("other", "https://c.org/", "Other", "unread", now.Add(-8*24*time.Hour), false),
		mk("dup1", "https://d.org/", "Toolbar", "", now.Add(-40*24*time.Hour), false),
		mk("dup2", "http://www.d.org", "Toolbar", "", now.Add(-time.Hour), false),
		mk("gone", "https://e.org/", "Toolbar", "", now.Add(-50*24*time.Hour), false),
		mk("flaky", "https://f.org/", "Toolbar", "", now.Add(-50*24*time.Hour), false),
		mk("archived", "https://a.org", "", "unread", now, true), // not a duplicate: archived
	}
	states := map[string]*store.BookmarkState{
		"web://e.org": {URLKey: "web://e.org", Status: "gone", Code: 404},
		"web://f.org": {URLKey: "web://f.org", Status: "error", Fails: 1},
	}
	l := NewLibrary(its, states)
	ids := func(rs []*Row) []string {
		var out []string
		for _, r := range rs {
			out = append(out, r.ID)
		}
		sort.Strings(out)
		return out
	}
	cases := map[string][]string{
		ViewAll:        {"dup1", "dup2", "flaky", "gone", "none", "other", "sorted"},
		ViewUnsorted:   {"none", "other"},
		ViewLater:      {"other"},
		ViewWeek:       {"dup2", "none"},
		ViewDuplicates: {"dup1", "dup2"},
		ViewBroken:     {"gone"},
		ViewArchived:   {"archived"},
		"bogus":        nil,
	}
	for v, want := range cases {
		if got := ids(l.View(v, now)); !reflect.DeepEqual(got, want) {
			t.Errorf("view %s: %q, want %q", v, got, want)
		}
	}
	counts := l.Counts(now)
	if counts[ViewAll] != 7 || counts[ViewDuplicates] != 2 || counts[ViewBroken] != 1 || counts[ViewArchived] != 1 {
		t.Errorf("counts %v", counts)
	}
	if r := l.Row("none"); r == nil || r.State == nil || r.State.URLKey != "web://b.org" || r.State.Status != "" {
		t.Errorf("row without state: %+v", r)
	}
	if len(l.Saved()) != 7 {
		t.Errorf("saved %d", len(l.Saved()))
	}
	if err := CheckView("later"); err != nil {
		t.Error(err)
	}
	var verr *model.ValidationError
	if err := CheckView("nope"); !errors.As(err, &verr) {
		t.Errorf("CheckView(nope) = %v", err)
	}
}

func TestMergeInto(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := items.New(db, "inbox")
	save := func(url, body string, tags ...string) *model.Item {
		it, err := svc.NewItem(model.TypeBookmark)
		if err != nil {
			t.Fatal(err)
		}
		it.Title, it.Body, it.Tags = url, body, tags
		it.Meta.(*model.BookmarkMeta).URL = url
		if err := svc.Save(ctx, it, ""); err != nil {
			t.Fatal(err)
		}
		return it
	}
	a := save("https://a.org/", "first", "x")
	b := save("http://www.a.org", "second", "y")
	c := save("https://c.org/", "")

	if _, err := MergeInto(ctx, svc, a.ID, []string{c.ID}); err == nil {
		t.Error("merging another address: want an error")
	}
	if _, err := MergeInto(ctx, svc, a.ID, []string{a.ID}); err == nil {
		t.Error("merging nothing: want an error")
	}
	got, err := MergeInto(ctx, svc, a.ID, []string{a.ID, b.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got.Body != "first"+MergeSeparator+"second" || !reflect.DeepEqual(got.Tags, []string{"x", "y"}) {
		t.Errorf("merged %q %q", got.Body, got.Tags)
	}
	if _, err := db.Item(ctx, b.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the copy is still there: %v", err)
	}
	saved, _ := db.Item(ctx, a.ID)
	if saved.Body != got.Body {
		t.Errorf("saved body %q", saved.Body)
	}
	// The copy's outbox row is now its delete (unsent rows collapse).
	ob, _ := db.Outbox(ctx)
	deleted := false
	for _, e := range ob {
		if e.EntityID == b.ID && e.Op == model.OpDelete {
			deleted = true
		}
	}
	if !deleted {
		t.Errorf("no delete in the outbox for %s: %+v", b.ID, ob)
	}
}

func TestRootOf(t *testing.T) {
	for in, want := range map[string]string{
		"Toolbar / AI": RootToolbar, "toolbar": RootToolbar, "Menu": RootMenu, " other / x": RootOther,
		"Mobile / Read": RootMobile, "Recipes": "", "": "", "Toolbars / x": "",
	} {
		if got := RootOf(in); got != want {
			t.Errorf("RootOf(%q) = %q, want %q", in, got, want)
		}
	}
}

// Hidden roots leave the library before duplicates are found: a copy in a
// hidden root does not mark the one shown as a duplicate.
func TestLoadLibraryHides(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := items.New(db, "inbox")
	save := func(url, category string) string {
		it, err := svc.NewItem(model.TypeBookmark)
		if err != nil {
			t.Fatal(err)
		}
		it.Title = url
		m := it.Meta.(*model.BookmarkMeta)
		m.URL, m.Category = url, category
		if err := svc.Save(ctx, it, ""); err != nil {
			t.Fatal(err)
		}
		return it.ID
	}
	desk := save("https://a.org/", "Toolbar / AI")
	save("https://a.org", "Mobile")
	save("https://b.org/", "Mobile / Read")
	all, err := LoadLibrary(ctx, db)
	if err != nil || len(all.Rows) != 3 || !all.Row(desk).Duplicate {
		t.Fatalf("all: %d rows, %v", len(all.Rows), err)
	}
	l, err := LoadLibrary(ctx, db, RootMobile)
	if err != nil || len(l.Rows) != 1 || l.Row(desk) == nil || l.Row(desk).Duplicate {
		t.Fatalf("without Mobile: %d rows, %v", len(l.Rows), err)
	}
}
