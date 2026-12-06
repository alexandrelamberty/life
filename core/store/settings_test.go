package store

import (
	"testing"

	"life/core/model"
)

func TestSettings(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	if v, err := db.Setting(ctx, "default.task"); err != nil || v != "" {
		t.Fatalf("unset: %q %v", v, err)
	}
	set := func(k, v string) {
		t.Helper()
		if err := db.Update(ctx, func(tx *Tx) error { return tx.SetSetting(k, v) }); err != nil {
			t.Fatal(err)
		}
	}
	set("default.task", "A")
	set("default.task", "B")
	if v, _ := db.Setting(ctx, "default.task"); v != "B" {
		t.Fatalf("after set: %q", v)
	}
	set("default.task", "")
	if v, _ := db.Setting(ctx, "default.task"); v != "" {
		t.Fatalf("after clear: %q", v)
	}
	// Settings are local: no outbox row.
	if ob, _ := db.Outbox(ctx); len(ob) != 0 {
		t.Fatalf("outbox %+v", ob)
	}
	srv := mustOpen(t, tempPath(t), RoleServer)
	if _, err := srv.Setting(ctx, "k"); err == nil {
		t.Fatal("server has settings")
	}
}

func TestContents(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	nb := newNotebook(t, db, "inbox")
	cal := clientCalendar(t, db, "work")
	put := func(o any) {
		t.Helper()
		err := db.Update(ctx, func(tx *Tx) error {
			switch v := o.(type) {
			case *model.Item:
				return tx.PutItem(v)
			case *model.DavObject:
				return tx.PutDavObject(v)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	put(newItem(nb.ID, model.TypeNote, "a"))
	put(newItem(nb.ID, model.TypeNote, "b"))
	put(&model.DavObject{ID: model.NewID(), CollectionID: cal.ID, Href: "e.ics", Raw: davEvent("e", "20261208T100000Z")})
	put(&model.DavObject{ID: model.NewID(), CollectionID: cal.ID, Href: "t.ics", Raw: davCal("BEGIN:VTODO", "UID:t", "END:VTODO")})
	got, err := db.Contents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got[nb.ID][""] != 2 || got[cal.ID][model.CompEvent] != 1 || got[cal.ID][model.CompTodo] != 1 {
		t.Fatalf("contents %v", got)
	}
}

// A calendar that stops taking a kind keeps the objects of that kind it
// holds editable; new ones are refused (decision 0033).
func TestHeldObjectsStayEditable(t *testing.T) {
	db := mustOpen(t, tempPath(t), RoleClient)
	cal := clientCalendar(t, db, "work") // events and tasks
	task := &model.DavObject{ID: model.NewID(), CollectionID: cal.ID, Href: "t.ics", Raw: davCal("BEGIN:VTODO", "UID:t", "SUMMARY:a", "END:VTODO")}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutDavObject(task) }); err != nil {
		t.Fatal(err)
	}
	cal.Components = []model.Component{model.CompEvent}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutCollection(cal) }); err != nil {
		t.Fatal(err)
	}
	task.Raw = davCal("BEGIN:VTODO", "UID:t", "SUMMARY:b", "END:VTODO")
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutDavObject(task) }); err != nil {
		t.Fatalf("editing a held task: %v", err)
	}
	other := &model.DavObject{ID: model.NewID(), CollectionID: cal.ID, Href: "u.ics", Raw: davCal("BEGIN:VTODO", "UID:u", "END:VTODO")}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutDavObject(other) }); err == nil {
		t.Fatal("a new task was added to a calendar that does not take tasks")
	}
	// The same href with another component is not "held".
	ev := &model.DavObject{ID: task.ID, CollectionID: cal.ID, Href: "t.ics", Raw: davEvent("t", "20261208T100000Z")}
	if err := db.Update(ctx, func(tx *Tx) error { return tx.PutDavObject(ev) }); err != nil {
		t.Fatalf("event: %v", err)
	}

	// lifed check accepts such objects too.
	srv := mustOpen(t, tempPath(t), RoleServer)
	sc := serverCalendar(t, srv, "personal")
	if _, err := putDav(t, srv, sc, "b.ics", davEvent("b", "20261209T100000Z")); err != nil {
		t.Fatal(err)
	}
	sc.Components = []model.Component{model.CompTodo}
	if err := srv.ServerUpdate(ctx, func(tx *Tx) error { return tx.PutCollection(sc) }); err != nil {
		t.Fatal(err)
	}
	if f := checkFailures(t, srv); len(f) != 0 {
		t.Fatalf("check: %v", f)
	}
}
