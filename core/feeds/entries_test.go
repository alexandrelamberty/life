package feeds

import (
	"context"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"life/core/items"
	"life/core/model"
	"life/core/store"
)

// entriesDB is a client database with feeds a (category "News / World") and
// b (no category), and three entries: two of a, one of b, as a sync brings them.
func entriesDB(t *testing.T) (*store.DB, *model.Item, *model.Item, []*model.Entry) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	svc := items.New(db, "inbox")
	feed := func(title, url, category string) *model.Item {
		it, err := svc.NewItem(model.TypeFeed)
		if err != nil {
			t.Fatal(err)
		}
		m := it.Meta.(*model.FeedMeta)
		it.Title, m.URL, m.Category = title, url, category
		if err := Save(ctx, svc, it, ""); err != nil {
			t.Fatal(err)
		}
		return it
	}
	a := feed("Alpha", "https://a.example/feed", "News / World")
	b := feed("beta", "https://b.example/feed", "")
	day := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	var es []*model.Entry
	for i, f := range []*model.Item{a, a, b} {
		at := model.Timestamp{Time: day.AddDate(0, 0, i)}
		e := &model.Entry{ID: model.NewID(), FeedID: f.ID, Key: f.ID[20:] + string(rune('a'+i)), Title: "E", Published: at, Updated: at,
			Created: at, Rev: int64(10 + i), Summary: "<p>Hello <b>there</b>, reader.</p>"}
		if err := db.Update(ctx, func(tx *store.Tx) error { return tx.ApplyEntry(e) }); err != nil {
			t.Fatal(err)
		}
		es = append(es, e)
	}
	return db, a, b, es
}

func TestSubscriptionsAndMarks(t *testing.T) {
	ctx := context.Background()
	db, a, b, es := entriesDB(t)
	subs, err := Subscriptions(ctx, db, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 2 || subs[0].ID != b.ID || subs[1].ID != a.ID {
		t.Fatalf("subscriptions by category then title: %+v", subs)
	}
	if subs[1].Total != 2 || subs[1].Unread != 2 || subs[1].Category != "News / World" || subs[1].URL != "https://a.example/feed" {
		t.Errorf("a: %+v", subs[1])
	}
	for _, c := range []struct {
		cat  string
		want []string
	}{{"news", []string{a.ID}}, {"News / World", []string{a.ID}}, {"New", nil}, {"Sport", nil}} {
		if got := InCategory(subs, c.cat); !reflect.DeepEqual(got, c.want) {
			t.Errorf("InCategory(%q) = %v, want %v", c.cat, got, c.want)
		}
	}

	yes, no := true, false
	n, err := MarkEntries(ctx, db, []string{es[0].ID, es[1].ID, model.NewID()}, Mark{Read: &yes})
	if err != nil || n != 2 {
		t.Fatalf("mark read: %d, %v", n, err)
	}
	if n, _ := MarkEntries(ctx, db, []string{es[0].ID}, Mark{Read: &yes}); n != 0 {
		t.Errorf("marking read twice changed %d", n)
	}
	if n, _ := MarkEntries(ctx, db, []string{es[0].ID}, Mark{Starred: &yes}); n != 1 {
		t.Errorf("star: %d", n)
	}
	e0, _ := db.Entry(ctx, es[0].ID)
	if !e0.Read || !e0.Starred {
		t.Errorf("a flag left nil is kept: %+v", e0.State())
	}
	if n, _ := MarkEntries(ctx, db, []string{es[0].ID}, Mark{Read: &no}); n != 1 {
		t.Errorf("unread: %d", n)
	}
	if e0, _ = db.Entry(ctx, es[0].ID); e0.Read || !e0.Starred {
		t.Errorf("after unread: %+v", e0.State())
	}

	// Mark all read: within a feed, then everything older than a date.
	if n, err := MarkAllRead(ctx, db, store.EntryFilter{FeedIDs: []string{b.ID}}); err != nil || n != 1 {
		t.Errorf("all read in b: %d, %v", n, err)
	}
	if n, _ := MarkAllRead(ctx, db, store.EntryFilter{Before: es[0].Published.Time}); n != 0 {
		t.Errorf("nothing is older than the first: %d", n)
	}
	if n, _ := MarkAllRead(ctx, db, store.EntryFilter{}); n != 1 {
		t.Errorf("all read: %d (only e0 was unread)", n)
	}
	if subs, _ = Subscriptions(ctx, db, false); subs[0].Unread+subs[1].Unread != 0 {
		t.Errorf("unread left: %+v", subs)
	}
}

func TestEntryPages(t *testing.T) {
	ctx := context.Background()
	db, _, _, es := entriesDB(t)
	// Two entries at the same date page by id.
	same := *es[1]
	same.ID, same.Key, same.Published = model.NewID(), "same", es[2].Published
	if err := db.Update(ctx, func(tx *store.Tx) error { return tx.ApplyEntry(&same) }); err != nil {
		t.Fatal(err)
	}
	var seen []string
	f := store.EntryFilter{Limit: 1}
	for range 5 {
		page, err := db.Entries(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		seen = append(seen, page[0].ID)
		f.Before, f.BeforeID = page[0].Published.Time, page[0].ID
	}
	if len(seen) != 4 {
		t.Errorf("paged through %d entries, want 4: %v", len(seen), seen)
	}
	got, err := db.EntryByRef(ctx, es[0].ID)
	if err != nil || got.ID != es[0].ID {
		t.Errorf("by its ID: %v, %v", got, err)
	}
	if got, err := db.EntryByRef(ctx, strings.ToLower(es[2].ID[16:])); err != nil || got.ID != es[2].ID {
		t.Errorf("by its end: %v, %v", got, err)
	}
	if _, err := db.EntryByRef(ctx, "abc"); err != store.ErrNotFound {
		t.Errorf("too short a prefix: %v", err)
	}
	if _, err := db.EntryByRef(ctx, es[0].ID[:4]); err != store.ErrAmbiguous {
		t.Errorf("a prefix of several: %v", err)
	}
}

func TestExcerpt(t *testing.T) {
	e := &model.Entry{Summary: "<p>Hello <b>there</b>,\n reader.</p>"}
	if got := Excerpt(e, 100); got != "Hello there, reader." {
		t.Errorf("excerpt %q", got)
	}
	if got := Excerpt(e, 8); got != "Hello t…" {
		t.Errorf("short excerpt %q", got)
	}
	if got := Excerpt(&model.Entry{Content: "Plain text"}, 50); got != "Plain text" {
		t.Errorf("content when no summary: %q", got)
	}
}

func TestHidden(t *testing.T) {
	cases := []struct {
		title string
		rules []string
		want  bool
	}{
		{"Debian Weekly Bits #12", []string{"weekly bits"}, true},
		{"Debian Weekly Bits #12", []string{"  WEEKLY BITS  "}, true},
		{"A real post", []string{"weekly bits"}, false},
		{"Anything", []string{"", "   "}, false},
		{"Anything", nil, false},
		{"[Sponsored] Buy", []string{"nope", "[sponsored]"}, true},
		{"Café crème", []string{"CAFÉ"}, true},
	}
	for _, c := range cases {
		if got := Hidden(c.title, c.rules); got != c.want {
			t.Errorf("Hidden(%q, %q) = %v, want %v", c.title, c.rules, got, c.want)
		}
	}
}

func TestScope(t *testing.T) {
	subs := []Subscription{{ID: "a"}, {ID: "m", Muted: true}, {ID: "x", Archived: true}}
	allMuted := []Subscription{{ID: "m", Muted: true}}
	cases := []struct {
		name    string
		subs    []Subscription
		ids     []string
		starred bool
		want    []string
	}{
		{"all but muted", subs, nil, false, []string{"a", "x"}},
		{"picked kept, muted too", subs, []string{"m"}, false, []string{"m"}},
		{"starred: every feed", subs, nil, true, nil},
		{"all muted: nothing", allMuted, nil, false, []string{"-"}},
		{"no feeds: nothing", nil, nil, false, []string{"-"}},
	}
	for _, c := range cases {
		if got := Scope(c.subs, c.ids, c.starred); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRate(t *testing.T) {
	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	at := func(d int) Entry { return Entry{Published: day.AddDate(0, 0, -d)} }
	cases := []struct {
		name    string
		entries []Entry
		per     float64
		last    time.Time
	}{
		{"none", nil, 0, time.Time{}},
		{"one", []Entry{at(3)}, 0, day.AddDate(0, 0, -3)},
		{"undated left out", []Entry{{}, at(0)}, 0, day},
		{"weekly over a month", []Entry{at(0), at(7), at(14), at(21), at(28)}, 4.0 / 28 * 30, day},
		{"same day counts as one day", []Entry{at(0), at(0), at(0)}, 60, day},
	}
	for _, c := range cases {
		per, last := Rate(c.entries)
		if math.Abs(per-c.per) > 1e-9 || !last.Equal(c.last) {
			t.Errorf("%s: %v %v, want %v %v", c.name, per, last, c.per, c.last)
		}
	}
}
