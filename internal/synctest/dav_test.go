package synctest

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"life/core/ical"
	"life/core/model"
	"life/core/store"
	"life/server/api"
)

func davEvent(uid string) string { return EventRaw(uid, uid) }

func setProp(key, value string) func(n *ical.Node) {
	return func(n *ical.Node) { n.Set(key, "", value) }
}

func propOf(t *testing.T, raw, key string) string {
	t.Helper()
	d, err := ical.ParseLines(raw)
	if err != nil {
		t.Fatal(err)
	}
	n := d.Root
	if cs := n.Children("VEVENT"); len(cs) > 0 {
		n = cs[0]
	}
	if p := n.Prop(key); p != nil {
		return p.Value
	}
	return ""
}

func serverDav(t *testing.T, s *Server, id string) *model.DavObject {
	t.Helper()
	o, err := s.DB.DavAny(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// Third-party DAV clients write while two life clients sync: calendars,
// address books and their objects reach the clients (decision 0025), and
// the notebooks are untouched.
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
		if err := tx.PutDavObject(&model.DavObject{CollectionID: book.ID, Href: "ann.vcf",
			Raw: "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Ann\r\nEMAIL:ann@example.org\r\nEND:VCARD\r\n"}); err != nil {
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
	for _, c := range []*Client{a, b} {
		objs, _ := c.DB.DavObjects(ctx, cal.ID)
		if len(objs) != 2 {
			t.Errorf("%s: %d events, want 2", c.Name, len(objs))
		}
	}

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
	}
}

// Events created on a client reach the others; edits to different
// properties on two offline devices merge.
func TestDavEditsMerge(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	ev := a.NewEvent(t, a.Calendar(t, "personal"), "Dentist")
	syncAll(t, a, b)
	requireConverged(t, s, a, b)

	a.EditDav(t, ev.ID, setProp("SUMMARY", "Dentist (moved)"))
	b.EditDav(t, ev.ID, setProp("LOCATION", "Town square"))
	b.Sync(t)
	r := a.Sync(t)
	if r.Merged != 1 || r.Conflicts != 0 {
		t.Errorf("report %+v", r)
	}
	syncAll(t, a, b)
	requireConverged(t, s, a, b)
	raw := serverDav(t, s, ev.ID).Raw
	if propOf(t, raw, "SUMMARY") != "Dentist (moved)" || propOf(t, raw, "LOCATION") != "Town square" {
		t.Errorf("merged:\n%s", raw)
	}
}

// The same property changed on two devices: the server's version wins and
// the local raw is recorded as a conflict.
func TestDavSamePropertyConflict(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	ev := a.NewEvent(t, a.Calendar(t, "personal"), "Dentist")
	syncAll(t, a, b)
	a.EditDav(t, ev.ID, setProp("SUMMARY", "from a"))
	b.EditDav(t, ev.ID, setProp("SUMMARY", "from b"))
	b.Sync(t)
	r := a.Sync(t)
	if r.Conflicts != 1 {
		t.Fatalf("report %+v", r)
	}
	syncAll(t, a, b)
	requireConverged(t, s, a, b)
	if got := propOf(t, serverDav(t, s, ev.ID).Raw, "SUMMARY"); got != "from b" {
		t.Errorf("SUMMARY %q, want the first pushed", got)
	}
	cs, _ := a.DB.Conflicts(ctx, false)
	if len(cs) != 1 || cs[0].Entity != model.EntityDav {
		t.Fatalf("conflicts %+v", cs)
	}
	var lv struct {
		Properties []string        `json:"properties"`
		Local      model.DavObject `json:"local"`
	}
	if err := json.Unmarshal(cs[0].LosingVersion, &lv); err != nil || !strings.Contains(lv.Local.Raw, "SUMMARY:from a") ||
		len(lv.Properties) != 1 || lv.Properties[0] != "VEVENT SUMMARY" {
		t.Errorf("losing version %s: %v", cs[0].LosingVersion, err)
	}
}

// A phone changes an event over /dav/ while a client edits it offline.
func TestDavPhoneEditDuringOfflineEdit(t *testing.T) {
	s := NewServer(t)
	a := s.NewClient(t, "a", nil)
	ev := a.NewEvent(t, a.Calendar(t, "personal"), "Dentist")
	a.Sync(t)
	s.PhoneEdit(t, ev.ID, func(n *ical.Node) {
		n.Set("LOCATION", "", "Clinic")
		n.AddChild(func() *ical.Node {
			al := ical.NewNode("VALARM")
			al.Set("ACTION", "", "DISPLAY")
			al.Set("TRIGGER", "", "-PT15M")
			return al
		}())
	})
	a.EditDav(t, ev.ID, setProp("DESCRIPTION", "bring the card"))
	a.Sync(t)
	requireConverged(t, s, a)
	raw := serverDav(t, s, ev.ID).Raw
	for _, want := range []string{"LOCATION:Clinic", "TRIGGER:-PT15M", "DESCRIPTION:bring the card"} {
		if !strings.Contains(raw, want) {
			t.Errorf("server lacks %q:\n%s", want, raw)
		}
	}
}

func TestDavLocalEditBeatsRemoteDelete(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	ev := a.NewEvent(t, a.Calendar(t, "personal"), "Dentist")
	syncAll(t, a, b)
	b.DeleteDav(t, ev.ID)
	b.Sync(t)
	a.EditDav(t, ev.ID, setProp("SUMMARY", "kept"))
	r := a.Sync(t)
	if len(r.Notices) == 0 {
		t.Error("no notice")
	}
	syncAll(t, a, b)
	requireConverged(t, s, a, b)
	if o := serverDav(t, s, ev.ID); o.Deleted || propOf(t, o.Raw, "SUMMARY") != "kept" {
		t.Errorf("server %+v", o)
	}
}

func TestDavRemoteEditBeatsLocalDelete(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	ev := a.NewEvent(t, a.Calendar(t, "personal"), "Dentist")
	syncAll(t, a, b)
	b.EditDav(t, ev.ID, setProp("SUMMARY", "edited"))
	b.Sync(t)
	a.DeleteDav(t, ev.ID)
	a.Sync(t)
	syncAll(t, a, b)
	requireConverged(t, s, a, b)
	if o := serverDav(t, s, ev.ID); o.Deleted {
		t.Error("edited event deleted")
	}
}

// A calendar deleted on one device while another adds an event to it: the
// edit wins, the calendar stays (as for notebooks).
func TestCalendarDeleteVersusNewEvent(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	cal := a.Calendar(t, "trips")
	syncAll(t, a, b)
	if err := a.DB.Update(ctx, func(tx *store.Tx) error { return tx.DeleteCollection(cal.ID, model.Now()) }); err != nil {
		t.Fatal(err)
	}
	b.NewEvent(t, b.Calendar(t, "trips"), "Flight")
	b.Sync(t)
	a.Sync(t)
	syncAll(t, a, b)
	requireConverged(t, s, a, b)
	if c, err := s.DB.CollectionBySlug(ctx, model.KindCalendar, "trips"); err != nil || c.Deleted {
		t.Errorf("calendar: %+v %v", c, err)
	}
}

// Two devices create a calendar with the same slug offline: they end up
// with one, holding both devices' events.
func TestSameCalendarCreatedTwice(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	a.NewEvent(t, a.Calendar(t, "personal"), "from a")
	b.NewEvent(t, b.Calendar(t, "personal"), "from b")
	syncAll(t, a, b)
	syncAll(t, a, b)
	requireConverged(t, s, a, b)
	c, _ := s.DB.CollectionBySlug(ctx, model.KindCalendar, "personal")
	if objs, _ := s.DB.DavObjects(ctx, c.ID); len(objs) != 2 {
		t.Errorf("server has %d events, want 2", len(objs))
	}
}

// A client that synced before M4 resyncs once and receives the objects
// written before (decision 0025).
func TestPreM4ClientResyncsOnce(t *testing.T) {
	s := NewServer(t)
	a := s.NewClient(t, "a", nil)
	a.NewItem(t, model.TypeNote, "Plan", "")
	a.Sync(t)
	if err := s.DB.ServerUpdate(ctx, func(tx *store.Tx) error {
		now := model.Now()
		cal := &model.Collection{ID: model.NewID(), Kind: model.KindCalendar, Slug: "work", DisplayName: "Work",
			Components: []model.Component{model.CompEvent}, Created: now, Updated: now}
		if err := tx.PutCollection(cal); err != nil {
			return err
		}
		return tx.PutDavObject(&model.DavObject{CollectionID: cal.ID, Href: "e1.ics", Raw: davEvent("e1")})
	}); err != nil {
		t.Fatal(err)
	}
	// Before M4 the client skipped DAV objects and never set the flag.
	a.DB.Exec(`DELETE FROM sync_state WHERE key = ?`, store.StateDavSynced)
	a.DB.Exec(`DELETE FROM dav_objects`)
	if r := a.Sync(t); r.Resync != "dav" {
		t.Fatalf("report %+v", r)
	}
	if r := a.Sync(t); r.Resync != "" {
		t.Fatalf("second sync resynced again: %+v", r)
	}
	requireConverged(t, s, a)
}

// After a restore, DAV objects written since the backup come back from the
// client (decision 0016).
func TestEpochChangeRestoresNewerDav(t *testing.T) {
	s := NewServer(t)
	a := s.NewClient(t, "a", nil)
	cal := a.Calendar(t, "personal")
	old := a.NewEvent(t, cal, "In backup")
	a.Sync(t)
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := s.DB.BackupTo(ctx, backup); err != nil { // lifed backup
		t.Fatal(err)
	}
	newer := a.NewEvent(t, cal, "After backup")
	a.EditDav(t, old.ID, setProp("SUMMARY", "edited after backup"))
	a.Sync(t)

	restored, err := store.Open(ctx, backup, store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if _, err := restored.NewEpoch(ctx); err != nil { // lifed restore
		t.Fatal(err)
	}
	s2 := &Server{DB: restored, API: api.New(restored, api.Options{Version: "test"})}
	a2 := s2.adopt(t, a)
	if r := a2.Sync(t); r.Resync != "epoch" {
		t.Fatalf("report %+v", r)
	}
	requireConverged(t, s2, a2)
	if _, err := restored.DavByID(ctx, newer.ID); err != nil {
		t.Errorf("newer event not restored: %v", err)
	}
	if o, _ := restored.DavByID(ctx, old.ID); propOf(t, o.Raw, "SUMMARY") != "edited after backup" {
		t.Errorf("newer edit not restored:\n%s", o.Raw)
	}
}
