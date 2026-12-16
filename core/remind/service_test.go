package remind

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"life/core/config"
	"life/core/model"
	"life/core/store"
)

var ctx = context.Background()

func newDB(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func putCollection(t *testing.T, db *store.DB, kind model.CollectionKind, slug string, comps ...model.Component) *model.Collection {
	t.Helper()
	now := model.Timestamp{Time: bx(2026, 12, 1, 0, 0)}
	c := &model.Collection{ID: model.NewID(), Kind: kind, Slug: slug, DisplayName: slug, Components: comps, Created: now, Updated: now}
	if err := db.Update(ctx, func(tx *store.Tx) error { return tx.PutCollection(c) }); err != nil {
		t.Fatal(err)
	}
	return c
}

func putDav(t *testing.T, db *store.DB, c *model.Collection, comp model.Component, uid string, lines []string) *model.DavObject {
	t.Helper()
	raw := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//test//EN\r\n"
	for _, l := range lines {
		if len(l) > 4 && l[:4] == "UID:" {
			l = "UID:" + uid
		}
		raw += l + "\r\n"
	}
	raw += "END:VCALENDAR\r\n"
	now := model.Timestamp{Time: bx(2026, 12, 1, 0, 0)}
	o := &model.DavObject{ID: model.NewID(), CollectionID: c.ID, Href: uid + ".ics", UID: uid, Component: comp, Raw: raw,
		Created: now, Updated: now}
	if err := db.Update(ctx, func(tx *store.Tx) error { return tx.PutDavObject(o) }); err != nil {
		t.Fatal(err)
	}
	return o
}

func putMemo(t *testing.T, db *store.DB, c *model.Collection, due string, archived bool) *model.Item {
	t.Helper()
	now := model.Timestamp{Time: bx(2026, 12, 1, 0, 0)}
	it := &model.Item{ID: model.NewID(), Type: model.TypeMemo, CollectionID: c.ID, Body: "Memo due " + due, Archived: archived,
		Meta: &model.MemoMeta{Due: model.Date(due)}, Extra: map[string]any{}, Tags: []string{}, Links: []model.Ref{},
		SchemaVer: model.SchemaVersion, Created: now, Updated: now}
	if err := db.Update(ctx, func(tx *store.Tx) error { return tx.PutItem(it) }); err != nil {
		t.Fatal(err)
	}
	return it
}

func TestService(t *testing.T) {
	db := newDB(t)
	cal := putCollection(t, db, model.KindCalendar, "personal", model.CompEvent, model.CompTodo)
	notes := putCollection(t, db, model.KindNotebook, "inbox")
	ev := putDav(t, db, cal, model.CompEvent, "e1", event("DTSTART;TZID=Europe/Brussels:20261216T100000",
		"DTEND;TZID=Europe/Brussels:20261216T110000", valarm(":-PT15M")))
	task := putDav(t, db, cal, model.CompTodo, "t1", todo("DUE;TZID=Europe/Brussels:20261216T170000"))
	putDav(t, db, cal, model.CompTodo, "t2", todo("DUE;VALUE=DATE:20261214")) // past due
	putDav(t, db, cal, model.CompTodo, "t3", todo("DUE;VALUE=DATE:20261210", "STATUS:COMPLETED"))
	m := putMemo(t, db, notes, "2026-12-16", false)
	putMemo(t, db, notes, "2026-12-15", false) // past due
	putMemo(t, db, notes, "2026-12-01", true)  // archived
	putMemo(t, db, notes, "2026-12-20", false) // later

	s := &Service{DB: db, Options: OptionsFrom(config.Default().Notify, brussels)}
	rs, err := s.Due(ctx, bx(2026, 12, 16, 0, 0), bx(2026, 12, 17, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		kind Kind
		ref  string
		at   time.Time
	}{
		{Memo, m.ID, bx(2026, 12, 16, 9, 0)},
		{Overdue, "", bx(2026, 12, 16, 9, 0)},
		{Event, ev.ID, bx(2026, 12, 16, 9, 45)},
		{Task, task.ID, bx(2026, 12, 16, 17, 0)},
	}
	if len(rs) != len(want) {
		t.Fatalf("%d reminders: %+v", len(rs), rs)
	}
	for i, w := range want {
		if rs[i].Kind != w.kind || rs[i].Ref != w.ref || !rs[i].At.Equal(w.at) {
			t.Errorf("#%d = %s %s %v, want %s %s %v", i, rs[i].Kind, rs[i].Ref, rs[i].At, w.kind, w.ref, w.at)
		}
	}
	if rs[1].Count != 2 { // t2 and the memo of the 15th
		t.Errorf("overdue count %d", rs[1].Count)
	}

	// At 10:30 the memo, the overdue count and the event's alarm are pending.
	now := bx(2026, 12, 16, 10, 30)
	p, err := s.Pending(ctx, now)
	if err != nil || len(p) != 3 {
		t.Fatalf("pending %v %+v", err, p)
	}
	if err := s.MarkSent(ctx, []string{p[0].Key, p[1].Key}, now); err != nil {
		t.Fatal(err)
	}
	if p, _ = s.Pending(ctx, now); len(p) != 1 || p[0].Kind != Event {
		t.Fatalf("after sending two: %+v", p)
	}
	// Once the event has ended its alarm no longer counts.
	if p, _ = s.Pending(ctx, bx(2026, 12, 16, 11, 0)); len(p) != 0 {
		t.Fatalf("after the event: %+v", p)
	}
	next, ok, err := s.Next(ctx, now, 24*time.Hour)
	if err != nil || !ok || !next.Equal(bx(2026, 12, 16, 17, 0)) {
		t.Errorf("next = %v %v %v", next, ok, err)
	}
	// Upcoming: after now, not sent; the task's reminder, until sent.
	up, err := s.Upcoming(ctx, now, 24*time.Hour)
	if err != nil || len(up) == 0 || up[0].Kind != Task {
		t.Fatalf("upcoming %v %+v", err, up)
	}
	if err := s.MarkSent(ctx, []string{up[0].Key}, now); err != nil {
		t.Fatal(err)
	}
	if up, _ = s.Upcoming(ctx, now, 24*time.Hour); len(up) > 0 && up[0].Kind == Task {
		t.Errorf("upcoming after sending: %+v", up)
	}
	// Sent keys are forgotten after keepSent.
	if err := s.MarkSent(ctx, nil, now.Add(keepSent+time.Hour)); err != nil {
		t.Fatal(err)
	}
	if sent, _ := db.SettingsPrefix(ctx, sentPrefix); len(sent) != 0 {
		t.Errorf("kept %v", sent)
	}

	// Turned off, nothing.
	s.Options = Options{Loc: brussels, DayTime: 9 * 60}
	if rs, _ := s.Due(ctx, bx(2026, 12, 16, 0, 0), bx(2026, 12, 17, 0, 0)); len(rs) != 0 {
		t.Errorf("all off: %+v", rs)
	}
}

func TestOptionsFrom(t *testing.T) {
	o := OptionsFrom(config.Notify{Events: true, EventBefore: "10m", DayTime: "07:15"}, brussels)
	if !o.Events || o.Tasks || o.EventBefore != 10*time.Minute || o.DayTime != 7*60+15 || o.Loc != brussels {
		t.Errorf("%+v", o)
	}
	if o := OptionsFrom(config.Notify{DayTime: "bad"}, nil); o.DayTime != 9*60 {
		t.Errorf("%+v", o)
	}
}
