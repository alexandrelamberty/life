package search

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"life/core/dav"
	"life/core/davdoc"
	"life/core/items"
	"life/core/model"
	"life/core/store"
)

var ctx = context.Background()

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		want Query
	}{
		{"go sqlite", Query{Terms: []Term{{Text: "go"}, {Text: "sqlite"}}}},
		{`"read later" proj*`, Query{Terms: []Term{{Text: "read later", Phrase: true}, {Text: "proj", Prefix: true}}}},
		{"type:idea tag:Go status:active is:archived", Query{Types: []model.ItemType{model.TypeIdea}, Tags: []string{"go"}, Status: "active", Archived: store.ArchivedOnly}},
		{"before:2026-01-01 after:2025-06-01 in:work is:pinned x", Query{Before: "2026-01-01", After: "2025-06-01", Collection: "work", Pinned: true, Terms: []Term{{Text: "x"}}}},
		{"http://x title:y", Query{Terms: []Term{{Text: "http://x"}, {Text: "title:y"}}}},
		{`unclosed "quote here`, Query{Terms: []Term{{Text: "unclosed"}, {Text: "quote here", Phrase: true}}}},
		{"*", Query{}},
	}
	for _, c := range cases {
		got, err := Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("Parse(%q) =\n %+v\nwant\n %+v", c.in, got, c.want)
		}
	}
	for _, bad := range []string{"type:recipe", "is:secret", "before:yesterday"} {
		var ve *model.ValidationError
		if _, err := Parse(bad); !errors.As(err, &ve) {
			t.Errorf("Parse(%q) err = %v, want validation error", bad, err)
		}
	}
	q, _ := Parse(`AND NEAR(x) title:y*`)
	q.Terms = append(q.Terms, Term{Text: `a"b`})
	if got, want := q.ftsExpr(), `"AND" "NEAR(x)" "title:y"* "a""b"`; got != want {
		t.Errorf("ftsExpr = %s, want %s", got, want)
	}
}

func setup(t *testing.T) (*items.Service, map[string]*model.Item) {
	t.Helper()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := items.New(db, "inbox")
	byName := map[string]*model.Item{}
	add := func(name string, typ model.ItemType, title, body string, tags []string, mod func(*model.Item)) {
		it, _ := s.NewItem(typ)
		it.Title, it.Body, it.Tags = title, body, tags
		if mod != nil {
			mod(it)
		}
		if err := s.Save(ctx, it, ""); err != nil {
			t.Fatal(err)
		}
		byName[name] = it
	}
	add("ete", model.TypeNote, "Été à Paris", "Souvenirs de vacances", nil, nil)
	add("titleHit", model.TypeNote, "Projector setup", "cables", []string{"home"}, nil)
	add("bodyHit", model.TypeNote, "Misc", "the projector broke again, projector projector", []string{"dev/go"}, nil)
	add("idea", model.TypeIdea, "Read later", "save articles to read later", []string{"selfhost"}, func(it *model.Item) {
		it.Meta = &model.IdeaMeta{Status: model.IdeaGrowing}
	})
	add("old", model.TypeNote, "Old projector", "archived", nil, func(it *model.Item) { it.Archived = true })
	add("memo", model.TypeMemo, "", "Buy milk and eggs", nil, func(it *model.Item) { it.Pinned = true })
	return s, byName
}

func refs(rs []Result) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.Ref)
	}
	return out
}

func TestRun(t *testing.T) {
	s, it := setup(t)
	cases := []struct {
		q    string
		want []string
	}{
		{"ete", []string{"ete"}},                       // diacritics removed both ways
		{"souvenir*", []string{"ete"}},                 // prefix
		{"projector", []string{"titleHit", "bodyHit"}}, // title match ranks first, archived hidden
		{"projector is:archived", []string{"old"}},
		{`"read later"`, []string{"idea"}},
		{`"later read"`, []string{}},
		{"tag:dev projector", []string{"bodyHit"}},
		{"type:idea", []string{"idea"}},
		{"status:growing", []string{"idea"}},
		{"is:pinned", []string{"memo"}},
		{"milk", []string{"memo"}},
		{"in:inbox type:memo", []string{"memo"}},
		{"before:2000-01-01", []string{}},
		{"after:2000-01-01 type:idea", []string{"idea"}},
		{`NEAR "x`, []string{}}, // FTS syntax is never interpreted
	}
	for _, c := range cases {
		q, err := Parse(c.q)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Run(ctx, s.DB, q)
		if err != nil {
			t.Errorf("%q: %v", c.q, err)
			continue
		}
		want := []string{}
		for _, n := range c.want {
			want = append(want, it[n].ID)
		}
		if !reflect.DeepEqual(refs(got), want) {
			t.Errorf("%q: got %v, want %v (%v)", c.q, refs(got), want, c.want)
		}
	}
	q, _ := Parse("in:nowhere")
	if _, err := Run(ctx, s.DB, q); err == nil {
		t.Error("unknown notebook accepted")
	}
	res, _ := Run(ctx, s.DB, Query{Terms: []Term{{Text: "milk"}}})
	if len(res) != 1 || res[0].Title != "Buy milk and eggs" || res[0].Snippet == "" || res[0].Kind != "memo" {
		t.Errorf("result = %+v", res)
	}
}

func TestRecencyBoost(t *testing.T) {
	s, _ := setup(t)
	clock := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	s.Now = func() model.Timestamp { return model.Timestamp{Time: clock} }
	old, _ := s.NewItem(model.TypeNote)
	old.Title, old.Body = "Kestrel", "same words"
	if err := s.Save(ctx, old, ""); err != nil {
		t.Fatal(err)
	}
	s.Now = nil
	recent, _ := s.NewItem(model.TypeNote)
	recent.Title, recent.Body = "Kestrel", "same words"
	if err := s.Save(ctx, recent, ""); err != nil {
		t.Fatal(err)
	}
	got, err := Run(ctx, s.DB, Query{Terms: []Term{{Text: "kestrel"}}})
	if err != nil || len(got) != 2 || got[0].Ref != recent.ID {
		t.Errorf("got %v, %v; want recent first", refs(got), err)
	}
}

func TestRunDav(t *testing.T) {
	s, it := setup(t)
	ds := &dav.Service{DB: s.DB, Zone: "Europe/Brussels"}
	str := func(v string) *string { return &v }
	day := &davdoc.When{Year: 2026, Month: 12, Day: 8}
	mk := func(kind davdoc.Kind, f davdoc.Fields) string {
		o, err := ds.Create(ctx, kind, "", f)
		if err != nil {
			t.Fatal(err)
		}
		return o.ID
	}
	event := mk(davdoc.Event, davdoc.Fields{Summary: str("Projector repair"), Start: day, AllDay: true,
		Categories: []string{"Home"}})
	task := mk(davdoc.Task, davdoc.Fields{Summary: str("Buy a projector"), Body: "screen too"})
	journal := mk(davdoc.Journal, davdoc.Fields{Summary: str("Monday"), Date: day, Body: "the projector works"})
	contact := mk(davdoc.Contact, davdoc.Fields{Summary: str("Ann Lee"), Emails: []string{"ann@example.org"}})

	cases := []struct {
		q    string
		want []string
	}{
		{"projector", []string{it["titleHit"].ID, event, task, it["bodyHit"].ID, journal}},
		{"projector type:event", []string{event}},
		{"projector type:task type:note", []string{it["titleHit"].ID, task, it["bodyHit"].ID}},
		{"tag:home", []string{event, it["titleHit"].ID}},
		{"ann@example.org", []string{contact}},
		{"type:contact", []string{contact}},
		{"projector is:archived", []string{it["old"].ID}}, // item-only filters leave DAV out
	}
	for _, c := range cases {
		q, err := Parse(c.q)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Run(ctx, s.DB, q)
		if err != nil {
			t.Errorf("%q: %v", c.q, err)
			continue
		}
		g, w := refs(got), c.want
		sort.Strings(g)
		w = append([]string{}, w...)
		sort.Strings(w)
		if !reflect.DeepEqual(g, w) {
			t.Errorf("%q: got %v, want %v", c.q, refs(got), c.want)
		}
	}
	res, _ := Run(ctx, s.DB, Query{Terms: []Term{{Text: "repair"}}})
	if len(res) != 1 || res[0].Kind != "event" || res[0].Title != "Projector repair" || len(res[0].Tags) != 1 {
		t.Errorf("result = %+v", res)
	}
	if q, _ := Parse("type:event status:active"); func() error { _, err := Run(ctx, s.DB, q); return err }() == nil {
		t.Error("status: with type:event accepted")
	}
	if _, err := Parse("type:meeting"); err == nil {
		t.Error("unknown type accepted")
	}
}
