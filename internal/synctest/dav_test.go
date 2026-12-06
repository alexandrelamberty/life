package synctest

import (
	"strings"
	"testing"

	"life/core/model"
	"life/core/store"
)

func davEvent(uid string) string {
	return strings.Join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "BEGIN:VEVENT", "UID:" + uid,
		"DTSTART:20240101T100000Z", "END:VEVENT", "END:VCALENDAR", ""}, "\r\n")
}

// Third-party DAV clients write while two life clients sync items (M3):
// calendars and address books reach the clients as collections, DAV objects
// do not (they come with M4, decision 0022), nothing is pushed back, and the
// notebooks are untouched.
func TestDavWritesBesideItemSync(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	a.NewItem(t, model.TypeNote, "Plan", "x")
	a.Sync(t)

	now := model.Now()
	cal := &model.Collection{ID: model.NewID(), Kind: model.KindCalendar, Slug: "work", DisplayName: "Work",
		Color: "#FF8800FF", Components: []model.Component{model.CompEvent}, Created: now, Updated: now}
	book := &model.Collection{ID: model.NewID(), Kind: model.KindAddressbook, Slug: "people", DisplayName: "People",
		Props: map[string]string{"{http://apple.com/ns/ical/}calendar-order": "1"}, Created: now, Updated: now}
	dav := func(fn func(tx *store.Tx) error) {
		t.Helper()
		if err := s.DB.ServerUpdate(ctx, fn); err != nil {
			t.Fatal(err)
		}
	}
	dav(func(tx *store.Tx) error {
		if err := tx.PutCollection(cal); err != nil {
			return err
		}
		if err := tx.PutCollection(book); err != nil {
			return err
		}
		return tx.PutDavObject(&model.DavObject{CollectionID: cal.ID, Href: "e1.ics", Raw: davEvent("e1")})
	})
	b.NewItem(t, model.TypeMemo, "", "from b")
	syncAll(t, a, b)
	requireConverged(t, s, a, b)

	// A calendar named "inbox" does not collide with the notebook: slugs
	// are unique per kind.
	dav(func(tx *store.Tx) error {
		c := *cal
		c.DisplayName = "Office"
		if err := tx.PutCollection(&c); err != nil {
			return err
		}
		inbox := &model.Collection{ID: model.NewID(), Kind: model.KindCalendar, Slug: "inbox", DisplayName: "Inbox",
			Components: []model.Component{model.CompTodo}, Created: now, Updated: now}
		if err := tx.PutCollection(inbox); err != nil {
			return err
		}
		return tx.PutDavObject(&model.DavObject{CollectionID: cal.ID, Href: "e2.ics", Raw: davEvent("e2")})
	})
	a.NewItem(t, model.TypeMemo, "", "from a, offline")
	syncAll(t, a, b)
	requireConverged(t, s, a, b)

	// The calendar is deleted with its objects.
	dav(func(tx *store.Tx) error { return tx.DeleteCollection(cal.ID, model.Now()) })
	syncAll(t, a, b)
	requireConverged(t, s, a, b)

	for _, c := range []*Client{a, b} {
		nbs, _ := c.DB.Collections(ctx, model.KindNotebook)
		if len(nbs) != 1 || nbs[0].Slug != "inbox" {
			t.Errorf("%s: notebooks %+v", c.Name, nbs)
		}
		cals, _ := c.DB.Collections(ctx, model.KindCalendar)
		if len(cals) != 1 || cals[0].Slug != "inbox" {
			t.Errorf("%s: calendars %+v", c.Name, cals)
		}
		var n int
		c.DB.QueryRowContext(ctx, `SELECT count(*) FROM dav_objects`).Scan(&n)
		if n != 0 {
			t.Errorf("%s: %d DAV objects on a client before M4", c.Name, n)
		}
	}
	// Nothing came back from the clients: every collection change is the DAV side's.
	var pushed int
	s.DB.QueryRowContext(ctx, `SELECT count(*) FROM changes WHERE entity = 'collection' AND device_id IS NOT NULL
		AND entity_id IN (?, ?)`, cal.ID, book.ID).Scan(&pushed)
	if pushed != 0 {
		t.Errorf("clients pushed %d changes to DAV collections", pushed)
	}
}
