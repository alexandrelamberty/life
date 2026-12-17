package store

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"life/core/ical"
	"life/core/model"
)

func davCal(lines ...string) string {
	all := append([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//t//EN"}, lines...)
	return strings.Join(append(all, "END:VCALENDAR", ""), "\r\n")
}

func davEvent(uid, start string, extra ...string) string {
	return davCal(append(append([]string{"BEGIN:VEVENT", "UID:" + uid, "DTSTAMP:20240101T000000Z", "DTSTART:" + start}, extra...), "END:VEVENT")...)
}

func serverCalendar(t *testing.T, db *DB, slug string, comps ...model.Component) *model.Collection {
	t.Helper()
	if len(comps) == 0 {
		comps = []model.Component{model.CompEvent, model.CompTodo}
	}
	c := &model.Collection{ID: model.NewID(), Kind: model.KindCalendar, Slug: slug, DisplayName: slug,
		Components: comps, Created: ts(0), Updated: ts(0)}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.PutCollection(c) }); err != nil {
		t.Fatal(err)
	}
	return c
}

func putDav(t *testing.T, db *DB, c *model.Collection, href, raw string) (*model.DavObject, error) {
	t.Helper()
	o := &model.DavObject{CollectionID: c.ID, Href: href, Raw: raw}
	err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.PutDavObject(o) })
	return o, err
}

func TestPutDavObjectKeepsRawAndLogsChange(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	c := serverCalendar(t, db, "work") // rev 1
	// Folded line, X- property, CRLF, trailing spaces: all kept byte for byte.
	raw := davEvent("e1", "20240101T100000Z", "SUMMARY:Long", " folded summary", "X-APPLE-THING;X=1:keep me  ")
	o, err := putDav(t, db, c, "e1.ics", raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := db.DavObject(ctx, c.ID, "e1.ics")
	if err != nil {
		t.Fatal(err)
	}
	if got.Raw != raw {
		t.Errorf("raw changed:\n%q\n%q", got.Raw, raw)
	}
	if got.ETag != ical.ETag([]byte(raw)) || got.Rev != 2 || got.UID != "e1" || got.Component != model.CompEvent {
		t.Errorf("stored %+v", got)
	}
	if got.Summary == nil || *got.Summary != "Longfolded summary" || got.DTStart == nil {
		t.Errorf("index not extracted: %+v", got)
	}
	var entity, op string
	var device any
	if err := db.QueryRowContext(ctx, `SELECT entity, op, device_id FROM changes WHERE rev = 2`).Scan(&entity, &op, &device); err != nil {
		t.Fatal(err)
	}
	if entity != "dav" || op != "put" || device != nil {
		t.Errorf("change row %s %s %v", entity, op, device)
	}
	// An update keeps ID and Created.
	raw2 := davEvent("e1", "20240102T100000Z")
	o2, err := putDav(t, db, c, "e1.ics", raw2)
	if err != nil {
		t.Fatal(err)
	}
	if o2.ID != o.ID || !o2.Created.Equal(o.Created.Time) || o2.Rev != 3 {
		t.Errorf("update: %+v vs %+v", o2, o)
	}
	if rev, _ := db.CollectionSyncRev(ctx, c.ID); rev != 3 {
		t.Errorf("sync rev %d", rev)
	}
}

func TestPutDavObjectWriteRules(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	c := serverCalendar(t, db, "work", model.CompEvent)
	book := &model.Collection{ID: model.NewID(), Kind: model.KindAddressbook, Slug: "people", DisplayName: "People", Created: ts(0), Updated: ts(0)}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.PutCollection(book) }); err != nil {
		t.Fatal(err)
	}
	if _, err := putDav(t, db, c, "a.ics", davEvent("a", "20240101T100000Z")); err != nil {
		t.Fatal(err)
	}
	var conflict *UIDConflictError
	if _, err := putDav(t, db, c, "b.ics", davEvent("a", "20240101T100000Z")); !errors.As(err, &conflict) || conflict.Href != "a.ics" {
		t.Errorf("UID reuse: %v", err)
	}
	todo := davCal("BEGIN:VTODO", "UID:t", "END:VTODO")
	if _, err := putDav(t, db, c, "t.ics", todo); !errors.Is(err, ErrComponentNotAllowed) {
		t.Errorf("VTODO in an events calendar: %v", err)
	}
	if _, err := putDav(t, db, book, "t.ics", todo); !errors.Is(err, ErrComponentNotAllowed) {
		t.Errorf("VTODO in an address book: %v", err)
	}
	if _, err := putDav(t, db, c, "x.ics", "garbage"); !ical.IsCode(err, ical.CodeInvalid) {
		t.Errorf("invalid data: %v", err)
	}
	if _, err := putDav(t, db, c, "../x.ics", davEvent("x", "20240101T100000Z")); err == nil {
		t.Error("bad href accepted")
	}
	vcard := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Ann\r\nEND:VCARD\r\n"
	o, err := putDav(t, db, book, "ann.vcf", vcard)
	if err != nil || o.UID != "ann" {
		t.Errorf("vCard 3.0 without UID: %v %+v", err, o)
	}
	var n int
	db.QueryRowContext(ctx, `SELECT count(*) FROM changes WHERE entity = 'dav'`).Scan(&n)
	if n != 2 {
		t.Errorf("%d dav changes, want 2 (refused writes log nothing)", n)
	}
}

func TestCountDav(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	c := serverCalendar(t, db, "work", model.CompEvent)
	book := &model.Collection{ID: model.NewID(), Kind: model.KindAddressbook, Slug: "people", DisplayName: "People", Created: ts(0), Updated: ts(0)}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.PutCollection(book) }); err != nil {
		t.Fatal(err)
	}
	var last *model.DavObject
	for _, name := range []string{"Ann", "Bob", "Cy"} {
		o, err := putDav(t, db, book, name+".vcf", "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:"+name+"\r\nEND:VCARD\r\n")
		if err != nil {
			t.Fatal(err)
		}
		last = o
	}
	if _, err := putDav(t, db, c, "a.ics", davEvent("a", "20240101T100000Z")); err != nil {
		t.Fatal(err)
	}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.DeleteDav(last.ID) }); err != nil {
		t.Fatal(err)
	}
	for comp, want := range map[model.Component]int{model.CompCard: 2, model.CompEvent: 1, model.CompTodo: 0} {
		if n, err := db.CountDav(ctx, comp); err != nil || n != want {
			t.Errorf("%s: %d %v, want %d", comp, n, err, want)
		}
	}
}

func TestDavTombstoneRevivalAndUIDRelease(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	c := serverCalendar(t, db, "work")
	a, err := putDav(t, db, c, "a.ics", davEvent("u", "20240101T100000Z", "DESCRIPTION:see [["+model.NewID()+"]]"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.DeleteDavObject(c.ID, "a.ics") }); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DavObject(ctx, c.ID, "a.ics"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted object still served: %v", err)
	}
	// The UID is free again, at another href.
	b, err := putDav(t, db, c, "b.ics", davEvent("u", "20240101T100000Z"))
	if err != nil {
		t.Fatalf("reuse of a deleted UID: %v", err)
	}
	// The old href comes back as the same row.
	a2, err := putDav(t, db, c, "a.ics", davEvent("v", "20240101T100000Z"))
	if err != nil || a2.ID != a.ID || b.ID == a.ID {
		t.Errorf("revival: %v %s %s %s", err, a2.ID, a.ID, b.ID)
	}
	objs, rev, err := db.DavChanges(ctx, c.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 2 || rev != 5 || objs[0].Href != "b.ics" || objs[1].Href != "a.ics" {
		t.Errorf("changes since 1: rev %d %d objs", rev, len(objs))
	}
	if _, _, err := db.DavChanges(ctx, c.ID, 99); !errors.Is(err, ErrGone) {
		t.Errorf("token from the future: %v", err)
	}
}

func TestDavIndexAndLinks(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	cal := serverCalendar(t, db, "j", model.CompJournal, model.CompTodo)
	target, project := model.NewID(), model.NewID()
	j, err := putDav(t, db, cal, "j.ics", davCal("BEGIN:VJOURNAL", "UID:j", "DTSTART;VALUE=DATE:20240101",
		"SUMMARY:Day", "DESCRIPTION:Met Ann\\, see [["+target+"]]", "END:VJOURNAL"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := putDav(t, db, cal, "t.ics", davCal("BEGIN:VTODO", "UID:t", "CATEGORIES:project:"+project+",x", "END:VTODO")); err != nil {
		t.Fatal(err)
	}
	// Backlinks lists item sources only (the CLI's view, until M4); the
	// rows are in the links table.
	link := func(dst string) (src, kind string) {
		db.QueryRowContext(ctx, `SELECT src_id, kind FROM links WHERE dst_ref = ?`, dst).Scan(&src, &kind)
		return
	}
	if src, kind := link(target); src != j.ID || kind != LinkWiki {
		t.Errorf("journal wikilink: %s %s", src, kind)
	}
	if src, kind := link(project); src != "" {
		t.Errorf("a project:<id> category is no link since decision 0077: %s %s", src, kind)
	}
	var kind string
	if err := db.QueryRowContext(ctx, `SELECT kind FROM search_fts WHERE search_fts MATCH 'ann'`).Scan(&kind); err != nil || kind != "journal" {
		t.Errorf("search: %q %v", kind, err)
	}
	if s, _ := db.CheckIndex(ctx); s.StaleLinks != 0 {
		t.Errorf("DAV links counted as stale: %+v", s)
	}
}

func TestDavInRangeCoarseFilter(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	c := serverCalendar(t, db, "work")
	for href, raw := range map[string]string{
		"jan.ics":   davEvent("jan", "20240115T100000Z"),
		"mar.ics":   davEvent("mar", "20240315T100000Z"),
		"daily.ics": davEvent("daily", "20230101T100000Z", "RRULE:FREQ=DAILY"),
		"ended.ics": davEvent("ended", "20230101T100000Z", "RRULE:FREQ=DAILY;COUNT=3"),
		"todo.ics":  davCal("BEGIN:VTODO", "UID:t", "END:VTODO"),
	} {
		if _, err := putDav(t, db, c, href, raw); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2024, 4, 1, 0, 0, 0, 0, time.UTC)
	objs, err := db.DavInRange(ctx, c.ID, model.CompEvent, start, end)
	if err != nil {
		t.Fatal(err)
	}
	var hrefs []string
	for _, o := range objs {
		hrefs = append(hrefs, o.Href)
	}
	if strings.Join(hrefs, " ") != "daily.ics mar.ics" {
		t.Errorf("in range: %v", hrefs)
	}
	todos, _ := db.DavInRange(ctx, c.ID, model.CompTodo, start, end)
	if len(todos) != 1 {
		t.Errorf("undated task must pass the coarse filter: %d", len(todos))
	}
}

func TestDeleteCalendarTombstonesObjectsAndPurge(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	c := serverCalendar(t, db, "old")                                                       // 1
	if _, err := putDav(t, db, c, "a.ics", davEvent("a", "20240101T100000Z")); err != nil { // 2
		t.Fatal(err)
	}
	if err := db.ServerUpdate(ctx, func(tx *Tx) error { return tx.DeleteCollection(c.ID, ts(5)) }); err != nil { // 3, 4
		t.Fatal(err)
	}
	var deleted bool
	db.QueryRowContext(ctx, `SELECT deleted FROM dav_objects WHERE href = 'a.ics'`).Scan(&deleted)
	if !deleted {
		t.Error("object of a deleted calendar is live")
	}
	before, _ := db.CollectionSyncRev(ctx, c.ID)
	s, err := db.Purge(ctx, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if s.DavObjects != 1 || s.Collections != 1 || s.Horizon != 4 {
		t.Errorf("purge %+v", s)
	}
	if after, _ := db.CollectionSyncRev(ctx, c.ID); after != before || after != 4 {
		t.Errorf("sync rev moved by purge: %d -> %d", before, after)
	}
	if _, _, err := db.DavChanges(ctx, c.ID, 2); !errors.Is(err, ErrGone) {
		t.Errorf("token below horizon: %v", err)
	}
}

// Pull and snapshot carry collections and items only until M4 (decision
// 0022): DAV writes must not break them.
// Pull and snapshot carry DAV objects, after their collections (decision
// 0025).
func TestPullAndSnapshotCarryDavObjects(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	c := serverCalendar(t, db, "work")
	o, err := putDav(t, db, c, "a.ics", davEvent("a", "20240101T100000Z"))
	if err != nil {
		t.Fatal(err)
	}
	objs, _, err := db.Changes(ctx, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 2 || objs[0].Entity != model.EntityCollection || objs[1].Entity != model.EntityDav ||
		objs[1].Value.(*model.DavObject).Raw != o.Raw {
		t.Errorf("pull: %+v", objs)
	}
	var got []model.Entity
	cur, err := db.Snapshot(ctx, func(o Object) error {
		got = append(got, o.Entity)
		return nil
	})
	if err != nil || cur != 2 || len(got) != 2 || got[1] != model.EntityDav {
		t.Errorf("snapshot: cursor %d, %v, %v", cur, got, err)
	}
}

func clientCalendar(t *testing.T, db *DB, slug string) *model.Collection {
	t.Helper()
	c := &model.Collection{ID: model.NewID(), Kind: model.KindCalendar, Slug: slug, DisplayName: slug,
		Components: []model.Component{model.CompEvent, model.CompTodo}, Created: ts(0), Updated: ts(0)}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutCollection(c) }); err != nil {
		t.Fatal(err)
	}
	return c
}

// A client's DAV writes keep their base rev and go to the outbox in the same
// transaction (decision 0025).
func TestClientDavWritesUseTheOutbox(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	c := clientCalendar(t, db, "work")
	o := &model.DavObject{ID: model.NewID(), CollectionID: c.ID, Href: "a.ics", Raw: davEvent("a", "20240101T100000Z", "SUMMARY:Dentist")}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutDavObject(o) }); err != nil {
		t.Fatal(err)
	}
	if o.Rev != 0 || o.ETag == "" || o.Summary == nil || *o.Summary != "Dentist" {
		t.Fatalf("stored %+v", o)
	}
	ob, err := db.Outbox(ctx)
	if err != nil {
		t.Fatal(err)
	}
	last := ob[len(ob)-1]
	if last.Entity != model.EntityDav || last.EntityID != o.ID || last.Op != model.OpPut || last.BaseRev != 0 {
		t.Fatalf("outbox %+v", last)
	}
	var payload model.DavObject
	if err := json.Unmarshal([]byte(last.Payload), &payload); err != nil || payload.Raw != o.Raw || payload.Href != "a.ics" {
		t.Fatalf("payload %s: %v", last.Payload, err)
	}
	var hits int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM search_fts WHERE search_fts MATCH 'dentist' AND kind = 'event'`).Scan(&hits); err != nil || hits != 1 {
		t.Fatalf("search index: %d %v", hits, err)
	}

	// A calendar with objects is not deleted from a client.
	err = db.Update(ctx, func(tx *Tx) error { return tx.DeleteCollection(c.ID, ts(1)) })
	if !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("delete non-empty calendar: %v", err)
	}

	if err := db.Update(ctx, func(tx *Tx) error { return tx.DeleteDav(o.ID) }); err != nil {
		t.Fatal(err)
	}
	ob, _ = db.Outbox(ctx)
	if last := ob[len(ob)-1]; last.EntityID != o.ID || last.Op != model.OpDelete || len(ob) != 2 {
		t.Fatalf("outbox after delete %+v (rows for one object collapse)", ob)
	}
	if _, err := db.DavByID(ctx, o.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted object still live: %v", err)
	}
}

func TestPutDavObjectByID(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	c := serverCalendar(t, db, "work")
	a, err := putDav(t, db, c, "a.ics", davEvent("a", "20240101T100000Z"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := putDav(t, db, c, "b.ics", davEvent("b", "20240101T100000Z")); err != nil {
		t.Fatal(err)
	}
	put := func(o *model.DavObject) error {
		return db.ServerUpdate(ctx, func(tx *Tx) error { return tx.PutDavObject(o) })
	}
	// Same ID at a new href: the object moves.
	moved := &model.DavObject{ID: a.ID, CollectionID: c.ID, Href: "a2.ics", Raw: a.Raw}
	if err := put(moved); err != nil {
		t.Fatal(err)
	}
	if moved.Created != a.Created {
		t.Error("Created changed")
	}
	if _, err := db.DavObject(ctx, c.ID, "a.ics"); !errors.Is(err, ErrNotFound) {
		t.Errorf("old href still answers: %v", err)
	}
	// Another live object's href is refused.
	err = put(&model.DavObject{ID: model.NewID(), CollectionID: c.ID, Href: "b.ics", Raw: davEvent("c", "20240101T100000Z")})
	if !errors.Is(err, ErrUIDConflict) {
		t.Fatalf("href taken: %v", err)
	}
	// An unknown collection is a validation error.
	err = put(&model.DavObject{ID: model.NewID(), CollectionID: model.NewID(), Href: "x.ics", Raw: davEvent("x", "20240101T100000Z")})
	var ve *model.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("unknown collection: %v", err)
	}
}

func TestApplyDavMovesLocalHoldersAside(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	c := clientCalendar(t, db, "work")
	local := &model.DavObject{ID: model.NewID(), CollectionID: c.ID, Href: "a.ics", Raw: davEvent("a", "20240101T100000Z")}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutDavObject(local) }); err != nil {
		t.Fatal(err)
	}
	remote := &model.DavObject{ID: model.NewID(), CollectionID: c.ID, Href: "a.ics", UID: "a", Component: model.CompEvent,
		Raw: davEvent("a", "20240102T100000Z"), ETag: `"x"`, Created: ts(0), Updated: ts(0), Rev: 7}
	err := db.Update(ctx, func(tx *Tx) error {
		if err := tx.ApplyDav(remote); err != nil {
			return err
		}
		rev, _, err := tx.Base(model.EntityDav, remote.ID)
		if err != nil || rev != 7 {
			t.Errorf("base rev %d: %v", rev, err)
		}
		return tx.ApplyDelete(model.EntityDav, remote.ID, 8)
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := db.DavAny(ctx, local.ID)
	if err != nil || got.Href != "a.ics~"+local.ID {
		t.Fatalf("local holder: %+v %v", got, err)
	}
	if r, _ := db.DavAny(ctx, remote.ID); !r.Deleted || r.Rev != 8 {
		t.Fatalf("remote after delete: %+v", r)
	}
}

func TestSavepointUndoesOnlyItsWrites(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleServer)
	c := serverCalendar(t, db, "work")
	err := db.ServerUpdate(ctx, func(tx *Tx) error {
		if err := tx.Savepoint(func() error {
			return tx.PutDavObject(&model.DavObject{CollectionID: c.ID, Href: "a.ics", Raw: davEvent("a", "20240101T100000Z")})
		}); err != nil {
			return err
		}
		err := tx.Savepoint(func() error {
			if err := tx.PutDavObject(&model.DavObject{CollectionID: c.ID, Href: "b.ics", Raw: davEvent("b", "20240101T100000Z")}); err != nil {
				return err
			}
			return errors.New("refuse b")
		})
		if err == nil || err.Error() != "refuse b" {
			t.Errorf("savepoint error %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	objs, _ := db.DavObjects(ctx, c.ID)
	var n int
	db.QueryRowContext(ctx, `SELECT count(*) FROM changes WHERE entity = 'dav'`).Scan(&n)
	if len(objs) != 1 || objs[0].Href != "a.ics" || n != 1 {
		t.Errorf("%d objects, %d changes", len(objs), n)
	}
}
