package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"life/core/model"
	"life/migrations"
)

var ctx = context.Background()

func ts(min int) model.Timestamp {
	return model.Timestamp{Time: time.Date(2026, 11, 23, 10, min, 0, 0, time.UTC)}
}

func newNotebook(t *testing.T, db *DB, slug string) *model.Collection {
	t.Helper()
	c := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: slug, DisplayName: slug, Created: ts(0), Updated: ts(0)}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutCollection(c) }); err != nil {
		t.Fatal(err)
	}
	return c
}

func newItem(coll string, typ model.ItemType, title string) *model.Item {
	m, _ := model.NewMeta(typ)
	return &model.Item{ID: model.NewID(), Type: typ, Title: title, CollectionID: coll, Tags: []string{}, Links: []model.Ref{},
		Meta: m, Extra: map[string]any{}, SchemaVer: model.SchemaVersion, Created: ts(1), Updated: ts(1)}
}

func put(t *testing.T, db *DB, items ...*model.Item) {
	t.Helper()
	err := db.Update(ctx, func(tx *Tx) error {
		for _, it := range items {
			if err := tx.PutItem(it); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, db *DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPutItemWritesEverythingInOneTx(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	nb := newNotebook(t, db, "inbox")
	target := model.NewID()
	it := newItem(nb.ID, model.TypeNote, "Hello")
	it.Links = []model.Ref{{ItemID: target}}
	it.Body = "see [[" + target + "]]"
	put(t, db, it)

	got, err := db.Item(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Hello" || got.Body != it.Body || !reflect.DeepEqual(got.Links, it.Links) {
		t.Errorf("got %+v", got)
	}
	if n := count(t, db, `SELECT count(*) FROM outbox WHERE entity = 'item' AND entity_id = ? AND op = 'put'`, it.ID); n != 1 {
		t.Errorf("outbox rows = %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM links WHERE src_id = ?`, it.ID); n != 2 {
		t.Errorf("links = %d, want explicit + wikilink", n)
	}
	if n := count(t, db, `SELECT count(*) FROM search_fts WHERE ref = ?`, it.ID); n != 1 {
		t.Errorf("fts rows = %d", n)
	}

	// A failing transaction leaves nothing behind.
	it2 := newItem(nb.ID, model.TypeNote, "Rolled back")
	it2.Body = "[[" + target + "]]"
	boom := errors.New("boom")
	err = db.Update(ctx, func(tx *Tx) error {
		if err := tx.PutItem(it2); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	for _, q := range []string{
		`SELECT count(*) FROM items WHERE id = ?`, `SELECT count(*) FROM outbox WHERE entity_id = ?`,
		`SELECT count(*) FROM links WHERE src_id = ?`, `SELECT count(*) FROM search_fts WHERE ref = ?`,
	} {
		if n := count(t, db, q, it2.ID); n != 0 {
			t.Errorf("%s: %d rows after rollback", q, n)
		}
	}
}

func TestPutItemRejects(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	nb := newNotebook(t, db, "inbox")
	cal := &model.Collection{ID: model.NewID(), Kind: model.KindCalendar, Slug: "work", DisplayName: "Work",
		Components: []model.Component{model.CompEvent}, Created: ts(0), Updated: ts(0)}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutCollection(cal) }); err != nil {
		t.Fatal(err)
	}
	cases := map[string]*model.Item{
		"no title":         newItem(nb.ID, model.TypeNote, ""),
		"unknown notebook": newItem(model.NewID(), model.TypeNote, "x"),
		"calendar":         newItem(cal.ID, model.TypeNote, "x"),
	}
	for name, it := range cases {
		err := db.Update(ctx, func(tx *Tx) error { return tx.PutItem(it) })
		var ve *model.ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%s: err = %v, want ValidationError", name, err)
		}
	}
	srv := mustOpen(t, tempPath(t), RoleServer)
	if err := srv.Update(ctx, func(*Tx) error { return nil }); err == nil {
		t.Error("Update on a server database: no error")
	}
}

func TestOutboxCollapse(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	nb := newNotebook(t, db, "inbox")
	it := newItem(nb.ID, model.TypeMemo, "")
	it.Body = "one"
	put(t, db, it)
	it.Body = "two"
	put(t, db, it)
	ob, err := db.Outbox(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var items []OutboxEntry
	for _, e := range ob {
		if e.Entity == model.EntityItem {
			items = append(items, e)
		}
	}
	if len(items) != 1 || !strings.Contains(items[0].Payload, `"body":"two"`) {
		t.Fatalf("outbox = %+v", items)
	}
	// A row that was already attempted is kept; a new row is added.
	if _, err := db.Exec(`UPDATE outbox SET attempts = 1 WHERE entity_id = ?`, it.ID); err != nil {
		t.Fatal(err)
	}
	it.Body = "three"
	put(t, db, it)
	if n := count(t, db, `SELECT count(*) FROM outbox WHERE entity_id = ?`, it.ID); n != 2 {
		t.Errorf("rows = %d, want attempted + new", n)
	}
}

func TestDeleteItem(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	nb := newNotebook(t, db, "inbox")
	a := newItem(nb.ID, model.TypeNote, "A")
	b := newItem(nb.ID, model.TypeNote, "B")
	b.Links = []model.Ref{{ItemID: a.ID}}
	put(t, db, a, b)
	if bl, _ := db.Backlinks(ctx, a.ID); len(bl) != 1 || bl[0].Src != b.ID {
		t.Fatalf("backlinks = %v", bl)
	}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.DeleteItem(b.ID, ts(5)) }); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Item(ctx, b.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Item after delete: %v", err)
	}
	if n := count(t, db, `SELECT count(*) FROM items WHERE id = ? AND deleted = 1 AND updated = ?`, b.ID, ts(5)); n != 1 {
		t.Error("tombstone row missing")
	}
	if n := count(t, db, `SELECT count(*) FROM outbox WHERE entity_id = ? AND op = 'delete'`, b.ID); n != 1 {
		t.Error("delete not queued")
	}
	if n := count(t, db, `SELECT count(*) FROM outbox WHERE entity_id = ?`, b.ID); n != 1 {
		t.Error("put not collapsed into the delete")
	}
	if bl, _ := db.Backlinks(ctx, a.ID); len(bl) != 0 {
		t.Errorf("backlinks after delete = %v", bl)
	}
	if n := count(t, db, `SELECT count(*) FROM search_fts WHERE ref = ?`, b.ID); n != 0 {
		t.Error("search entry kept")
	}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.DeleteItem(b.ID, ts(6)) }); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
}

func TestLinksRebuiltOnUpdate(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	nb := newNotebook(t, db, "inbox")
	x, y := model.NewID(), model.NewID()
	it := newItem(nb.ID, model.TypeNote, "N")
	it.Body = "[[" + x + "]]"
	put(t, db, it)
	it.Body = "[[" + y + "]]"
	it.Links = []model.Ref{{Kind: model.KindCalendar, Slug: "work", UID: "u1"}}
	put(t, db, it)
	got, err := db.Outgoing(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []Link{{it.ID, "dav:calendars/work/u1", LinkExplicit}, {it.ID, y, LinkWiki}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("outgoing = %v\nwant %v", got, want)
	}
}

// TestItemsWebStatus: the status filter reads a website item's draft,
// scheduled or published, an article of schema 1 (no status, a
// read_status) as a draft, and keeps read_status for bookmarks
// (decision 0127).
func TestItemsWebStatus(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	nb := newNotebook(t, db, "inbox")
	web := func(title string, st model.WebStatus, day model.Date) *model.Item {
		it := newItem(nb.ID, model.TypeArticle, title)
		it.Meta = &model.ArticleMeta{WebFields: model.WebFields{Status: st, Published: day}}
		return it
	}
	draft := web("Draft", model.WebDraft, "2026-12-01")
	live := web("Live", model.WebPublished, "2026-12-21")
	undated := web("Undated", model.WebPublished, "")
	soon := web("Soon", model.WebPublished, "2026-12-22")
	old := web("Schema 1", model.WebDraft, "")
	mark := newItem(nb.ID, model.TypeBookmark, "Later")
	mark.Meta = &model.BookmarkMeta{URL: "https://go.dev", ReadStatus: model.ReadUnread}
	idea := newItem(nb.ID, model.TypeIdea, "Idea")
	put(t, db, draft, live, undated, soon, old, mark, idea)
	// A row pushed by an older client before it was normalised: no status.
	if _, err := db.Exec(`UPDATE items SET meta = '{"read_status":"unread"}', schema_ver = 1 WHERE id = ?`, old.ID); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		status string
		want   []string
	}{
		{"draft", []string{draft.ID, old.ID}},
		{"published", []string{live.ID, undated.ID}},
		{"scheduled", []string{soon.ID}},
		{"unread", []string{mark.ID}}, // not the schema 1 article
		{"seed", []string{idea.ID}},
	}
	for _, c := range cases {
		got, err := db.Items(ctx, ItemFilter{Status: c.status, Today: "2026-12-21", Sort: "title"})
		if err != nil {
			t.Fatalf("%s: %v", c.status, err)
		}
		var ids []string
		for _, it := range got {
			ids = append(ids, it.ID)
		}
		slices.Sort(ids)
		want := slices.Sorted(slices.Values(c.want))
		if !reflect.DeepEqual(ids, want) {
			t.Errorf("%s: got %v, want %v", c.status, ids, want)
		}
	}
	// The schema 1 row reads as a new draft.
	got, err := db.Item(ctx, old.ID)
	if err != nil {
		t.Fatal(err)
	}
	if m := got.Meta.(*model.ArticleMeta); m.Status != model.WebDraft {
		t.Errorf("schema 1 row: %+v", m)
	}
}

func TestItemsFilter(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	nb := newNotebook(t, db, "inbox")
	other := newNotebook(t, db, "work")
	mk := func(typ model.ItemType, title string, min int, tags ...string) *model.Item {
		it := newItem(nb.ID, typ, title)
		it.Tags = tags
		it.Created, it.Updated = ts(min), ts(60-min)
		return it
	}
	goNote := mk(model.TypeNote, "Go tips", 1, "dev/go")
	devNote := mk(model.TypeNote, "Zebra", 2, "dev")
	archived := mk(model.TypeNote, "Old", 3, "dev")
	archived.Archived = true
	goNote.Meta = &model.NoteMeta{Category: "Software / Go"}
	devNote.Meta = &model.NoteMeta{Category: "software"}
	archived.Meta = &model.NoteMeta{Category: "Linux"}
	goNote.Extra = map[string]any{"imported_from": "dev/go/README.md"}
	idea := mk(model.TypeIdea, "Idea", 4)
	idea.Meta = &model.IdeaMeta{Status: model.IdeaGrowing}
	art := mk(model.TypeArticle, "Read me", 5)
	art.Meta = &model.ArticleMeta{WebFields: model.WebFields{Status: model.WebDraft}, Category: "Software / Rust"}
	memo := mk(model.TypeMemo, "", 6)
	memo.Body = "Buy MILK"
	memo.CollectionID = other.ID
	idea.Pinned = true
	put(t, db, goNote, devNote, archived, idea, art, memo)

	ids := func(items []*model.Item) []string {
		var out []string
		for _, it := range items {
			out = append(out, it.ID)
		}
		return out
	}
	cases := []struct {
		name string
		f    ItemFilter
		want []*model.Item
	}{
		{"type, newest updated first", ItemFilter{Type: model.TypeNote}, []*model.Item{goNote, devNote}},
		{"hierarchical tag", ItemFilter{Tags: []string{"dev"}}, []*model.Item{goNote, devNote}},
		{"child tag", ItemFilter{Tags: []string{"dev/go"}}, []*model.Item{goNote}},
		{"tag prefix is not a parent", ItemFilter{Tags: []string{"de"}}, nil},
		{"archived only", ItemFilter{Archived: ArchivedOnly}, []*model.Item{archived}},
		{"archived included", ItemFilter{Type: model.TypeNote, Archived: ArchivedInclude, Sort: "created"}, []*model.Item{archived, devNote, goNote}},
		{"idea status", ItemFilter{Status: "growing"}, []*model.Item{idea}},
		{"article status", ItemFilter{Status: "draft"}, []*model.Item{art}},
		{"collection", ItemFilter{CollectionID: other.ID}, []*model.Item{memo}},
		{"title from memo body", ItemFilter{TitleLike: "milk"}, []*model.Item{memo}},
		{"id prefix lower case", ItemFilter{IDPrefix: strings.ToLower(uniquePrefix(goNote.ID,
			[]string{goNote.ID, devNote.ID, archived.ID, idea.ID, art.ID, memo.ID}))}, []*model.Item{goNote}},
		{"sort title, limit", ItemFilter{Sort: "title", Limit: 2}, []*model.Item{memo, goNote}},
		{"title Z to A", ItemFilter{Sort: "title-desc", Limit: 2}, []*model.Item{devNote, art}},
		{"oldest updated first", ItemFilter{Type: model.TypeNote, Sort: "updated-asc"}, []*model.Item{devNote, goNote}},
		{"oldest created first", ItemFilter{Type: model.TypeNote, Archived: ArchivedInclude, Sort: "created-asc"}, []*model.Item{goNote, devNote, archived}},
		{"pinned first", ItemFilter{PinnedFirst: true}, []*model.Item{idea, goNote, devNote, art, memo}},
		{"pinned first, then by title", ItemFilter{PinnedFirst: true, Sort: "title", Limit: 3}, []*model.Item{idea, memo, goNote}},
		{"pinned only, before the limit", ItemFilter{Pinned: true, Limit: 1}, []*model.Item{idea}},
		{"category and its levels, case ignored", ItemFilter{Type: model.TypeNote, Category: "SOFTWARE"}, []*model.Item{goNote, devNote}},
		{"a category over every type (decision 0080)", ItemFilter{Category: "software"}, []*model.Item{goNote, devNote, art}},
		{"lower level", ItemFilter{Category: "software/go"}, []*model.Item{goNote}},
		{"a prefix is not a level", ItemFilter{Category: "soft"}, nil},
		{"no category (decision 0099)", ItemFilter{NoCategory: true}, []*model.Item{idea, memo}},
		{"text in a title, case ignored (decision 0107)", ItemFilter{Text: "zebra"}, []*model.Item{devNote}},
		{"text in a body", ItemFilter{Text: "milk"}, []*model.Item{memo}},
		{"every word, title or body", ItemFilter{Text: "buy milk"}, []*model.Item{memo}},
		{"a word that is nowhere", ItemFilter{Text: "buy zebra"}, nil},
		{"a % is plain text", ItemFilter{Text: "%"}, nil},
		{"spaces only: no filter", ItemFilter{Text: "  ", Type: model.TypeNote}, []*model.Item{goNote, devNote}},
		{"no category, archived too", ItemFilter{NoCategory: true, Type: model.TypeNote, Archived: ArchivedInclude}, nil},
		// Updated runs 10:59 (goNote) down to 10:54 (memo).
		{"updated from", ItemFilter{UpdatedFrom: ts(56).Time}, []*model.Item{goNote, devNote, idea}},
		{"updated before", ItemFilter{UpdatedBefore: ts(56).Time}, []*model.Item{art, memo}},
		{"updated in a period", ItemFilter{UpdatedFrom: ts(55).Time, UpdatedBefore: ts(58).Time}, []*model.Item{idea, art}},
		{"created in a period", ItemFilter{CreatedFrom: ts(4).Time, CreatedBefore: ts(6).Time}, []*model.Item{idea, art}},
		{"period and tag", ItemFilter{Tags: []string{"dev"}, UpdatedFrom: ts(59).Time}, []*model.Item{goNote}},
	}
	for _, c := range cases {
		got, err := db.Items(ctx, c.f)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !reflect.DeepEqual(ids(got), ids(c.want)) {
			t.Errorf("%s: got %v, want %v", c.name, ids(got), ids(c.want))
		}
		// The count of a filter is its list's length, before any limit.
		if c.f.Limit > 0 {
			continue
		}
		if n, err := db.CountItems(ctx, c.f); err != nil || n != len(c.want) {
			t.Errorf("%s: count %d %v, want %d", c.name, n, err, len(c.want))
		}
	}
	proj := mk(model.TypeProject, "Garden", 7)
	proj.Meta = &model.ProjectMeta{Status: model.ProjectActive, Category: "Home"}
	put(t, db, proj)
	if got, err := db.Items(ctx, ItemFilter{Type: model.TypeProject, Category: "home"}); err != nil || len(got) != 1 || got[0].ID != proj.ID {
		t.Errorf("a project's category: %v %v", ids(got), err)
	}
	if got, err := db.Categories(ctx, model.TypeProject); err != nil || !reflect.DeepEqual(got, []CategoryCount{{"Home", 1}}) {
		t.Errorf("project categories: %v %v", got, err)
	}
	if _, err := db.Items(ctx, ItemFilter{Sort: "size"}); err == nil {
		t.Error("bad sort accepted")
	}
	tags, err := db.Tags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []TagCount{{"dev", 2}, {"dev/go", 1}}; !reflect.DeepEqual(tags, want) {
		t.Errorf("tags = %v, want %v", tags, want)
	}
	cats, err := db.Categories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []CategoryCount{{"Home", 1}, {"Linux", 1}, {"software", 1}, {"Software / Go", 1}, {"Software / Rust", 1}}; !reflect.DeepEqual(cats, want) {
		t.Errorf("categories = %v, want %v", cats, want)
	}
	for typ, want := range map[model.ItemType][]CategoryCount{
		model.TypeNote:    {{"Linux", 1}, {"software", 1}, {"Software / Go", 1}},
		model.TypeArticle: {{"Software / Rust", 1}},
		model.TypeIdea:    {},
	} {
		if got, err := db.Categories(ctx, typ); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s categories = %v %v, want %v", typ, got, err, want)
		}
	}
	byExtra, err := db.ItemsByExtra(ctx, "imported_from")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"dev/go/README.md": goNote.ID}; !reflect.DeepEqual(byExtra, want) {
		t.Errorf("by extra = %v", byExtra)
	}
}

func TestItemCounts(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	inbox := newNotebook(t, db, "inbox")
	work := newNotebook(t, db, "work")
	note := newItem(inbox.ID, model.TypeNote, "note")
	board := newItem(inbox.ID, model.TypeNote, "board")
	board.Extra = map[string]any{"board": true}
	memo := newItem(work.ID, model.TypeMemo, "memo")
	idea := newItem(work.ID, model.TypeIdea, "idea")
	archived := newItem(work.ID, model.TypeIdea, "archived")
	archived.Archived = true
	gone := newItem(inbox.ID, model.TypeNote, "gone")
	put(t, db, note, board, memo, idea, archived, gone)
	if err := db.Update(ctx, func(tx *Tx) error { return tx.DeleteItem(gone.ID, ts(9)) }); err != nil {
		t.Fatal(err)
	}
	got, err := db.ItemCounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := &ItemCounts{
		Total:        4,
		ByType:       map[model.ItemType]int{model.TypeNote: 1, model.TypeMemo: 1, model.TypeIdea: 1},
		Boards:       1,
		ByCollection: map[string]int{inbox.ID: 2, work.ID: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("counts = %+v, want %+v", got, want)
	}
	empty, err := mustOpen(t, tempPath(t), RoleClient).ItemCounts(ctx)
	if err != nil || empty.Total != 0 || empty.ByType == nil || empty.ByCollection == nil {
		t.Errorf("empty database: %+v %v", empty, err)
	}
}

func TestNotebookDeleteAndSlugReuse(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	nb := newNotebook(t, db, "work")
	it := newItem(nb.ID, model.TypeNote, "x")
	put(t, db, it)
	del := func() error { return db.Update(ctx, func(tx *Tx) error { return tx.DeleteCollection(nb.ID, ts(9)) }) }
	if err := del(); !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("delete non-empty: %v", err)
	}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.DeleteItem(it.ID, ts(8)) }); err != nil {
		t.Fatal(err)
	}
	if err := del(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CollectionBySlug(ctx, model.KindNotebook, "work"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted notebook still found: %v", err)
	}
	// A new notebook with the same slug revives the tombstone row.
	again := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "work", DisplayName: "Work 2", Created: ts(10), Updated: ts(10)}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutCollection(again) }); err != nil {
		t.Fatal(err)
	}
	if again.ID != nb.ID {
		t.Errorf("ID = %s, want the tombstone's %s", again.ID, nb.ID)
	}
	got, err := db.CollectionBySlug(ctx, model.KindNotebook, "work")
	if err != nil || got.DisplayName != "Work 2" {
		t.Errorf("got %+v, %v", got, err)
	}
	// A live slug of the same kind is taken; another kind may reuse it.
	dup := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "work", DisplayName: "x", Created: ts(0), Updated: ts(0)}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutCollection(dup) }); !errors.Is(err, ErrSlugTaken) {
		t.Errorf("duplicate slug: %v", err)
	}
	book := &model.Collection{ID: model.NewID(), Kind: model.KindAddressbook, Slug: "work", DisplayName: "x", Created: ts(0), Updated: ts(0)}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutCollection(book) }); err != nil {
		t.Errorf("same slug, other kind: %v", err)
	}
}

func TestReindex(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	nb := newNotebook(t, db, "inbox")
	it := newItem(nb.ID, model.TypeNote, "x")
	it.Body = "[[" + model.NewID() + "]]"
	put(t, db, it)
	db.Exec(`DELETE FROM search_fts`)
	db.Exec(`DELETE FROM links`)
	db.Exec(`INSERT INTO links VALUES ('gone', 'x', 'explicit')`)
	s, _ := db.CheckIndex(ctx)
	if s.MissingSearch != 1 || s.StaleLinks != 1 {
		t.Errorf("before: %+v", s)
	}
	before := count(t, db, `SELECT count(*) FROM outbox`)
	if err := db.Reindex(ctx); err != nil {
		t.Fatal(err)
	}
	s, _ = db.CheckIndex(ctx)
	if s != (IndexStats{Items: 1, SearchRows: 1, Links: 1}) {
		t.Errorf("after: %+v", s)
	}
	if count(t, db, `SELECT count(*) FROM outbox`) != before {
		t.Error("reindex wrote outbox rows")
	}
}

func TestMigration0002OnM0Database(t *testing.T) {
	path := tempPath(t)
	m0 := fstest.MapFS{}
	b, err := fs.ReadFile(migrations.Client(), "0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	m0["0001_init.sql"] = &fstest.MapFile{Data: b}
	db, err := open(ctx, path, RoleClient, m0)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = mustOpen(t, path, RoleClient)
	if v, _ := db.SchemaVersion(ctx); v != LatestVersion(RoleClient) {
		t.Errorf("version %d", v)
	}
	if n := count(t, db, `SELECT count(*) FROM sqlite_schema WHERE name IN ('links_dst', 'items_collection')`); n != 2 {
		t.Errorf("indexes = %d", n)
	}
}

// TestMigration0006DropsProjectLinks opens a database of version 5 that has
// a task's project link and an explicit link: 0006 removes only the first
// (decision 0077), in both roles.
func TestMigration0006DropsProjectLinks(t *testing.T) {
	for _, role := range []Role{RoleClient, RoleServer} {
		path := tempPath(t)
		fsys := migrations.Client()
		if role == RoleServer {
			fsys = migrations.Server()
		}
		v5 := fstest.MapFS{}
		for i := 1; i <= 5; i++ {
			names, err := fs.Glob(fsys, fmt.Sprintf("%04d_*.sql", i))
			if err != nil || len(names) != 1 {
				t.Fatalf("migration %d: %v %v", i, names, err)
			}
			b, err := fs.ReadFile(fsys, names[0])
			if err != nil {
				t.Fatal(err)
			}
			v5[names[0]] = &fstest.MapFile{Data: b}
		}
		db, err := open(ctx, path, role, v5)
		if err != nil {
			t.Fatal(err)
		}
		for _, kind := range []string{"project", LinkExplicit} {
			if _, err := db.ExecContext(ctx, `INSERT INTO links(src_id, dst_ref, kind) VALUES ('t', 'p', ?)`, kind); err != nil {
				t.Fatal(err)
			}
		}
		db.Close()
		db = mustOpen(t, path, role)
		if n := count(t, db, `SELECT count(*) FROM links WHERE kind = 'project'`); n != 0 {
			t.Errorf("%v: project links = %d", role, n)
		}
		if n := count(t, db, `SELECT count(*) FROM links WHERE kind = ?`, LinkExplicit); n != 1 {
			t.Errorf("%v: explicit links = %d", role, n)
		}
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
