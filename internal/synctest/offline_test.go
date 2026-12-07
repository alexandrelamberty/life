package synctest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"life/core/model"
	"life/core/store"
)

// TestLongOffline is M6's "a week offline on the phone syncs back cleanly;
// conflicts appear and resolve" (section 17) at the engine level: the phone
// is in flight mode for seven days of use on both sides, its sync attempts
// fail without touching its outbox, and one reconnect brings every device
// to the same state. The conflicts it raises are then resolved the way the
// Conflicts screen does (mark a field conflict resolved, keep one text of a
// conflict copy and delete the other) and the result syncs everywhere.
func TestLongOffline(t *testing.T) {
	s := NewServer(t)
	phoneNet := NewFaults(1)
	phone := s.NewClient(t, "phone", phoneNet)
	desk := s.NewClient(t, "desktop", nil)

	// Before the trip: shared items, events and an attachment.
	plan := phone.NewItem(t, model.TypeNote, "Trip plan", "day 1\nday 2\nday 3\nday 4")
	shopping := phone.NewItem(t, model.TypeNote, "Shopping", "bread")
	title := phone.NewItem(t, model.TypeProject, "House", "")
	oldMemo := phone.NewItem(t, model.TypeMemo, "Old memo", "")
	keptMemo := phone.NewItem(t, model.TypeMemo, "Kept memo", "")
	cal := phone.Calendar(t, "personal")
	dentist := phone.NewEvent(t, cal, "Dentist")
	meeting := phone.NewEvent(t, cal, "Meeting")
	cancelled := phone.NewEvent(t, cal, "Dinner")
	syncAll(t, phone, desk)
	requireConverged(t, s, phone, desk)

	// Flight mode.
	phoneNet.Offline = true
	offlineSync := func(day int) {
		t.Helper()
		before, _ := phone.DB.OutboxStats(ctx)
		if _, err := phone.Engine.Sync(ctx, false); err == nil {
			t.Fatalf("day %d: sync succeeded offline", day)
		}
		after, _ := phone.DB.OutboxStats(ctx)
		if after.Pending != before.Pending {
			t.Fatalf("day %d: a failed sync changed the outbox: %d → %d rows", day, before.Pending, after.Pending)
		}
	}

	var phoneNew, deskNew []string
	for day := 1; day <= 7; day++ {
		// The phone, offline: memos every day, a journal of the trip in one
		// note, the periodic job failing several times a day.
		for i := range 3 {
			phoneNew = append(phoneNew, phone.NewItem(t, model.TypeMemo, fmt.Sprintf("Phone day %d memo %d", day, i), "on the road").ID)
		}
		phone.Edit(t, plan.ID, func(it *model.Item) { it.Tags = append(it.Tags, fmt.Sprintf("d%d", day)) })
		for range 4 {
			offlineSync(day)
		}
		// The desktop, online: enough changes for the phone to pull in
		// several pages (PageSize 50).
		for i := range 10 {
			deskNew = append(deskNew, desk.NewItem(t, model.TypeNote, fmt.Sprintf("Desk day %d note %d", day, i), "at home").ID)
		}
		desk.Sync(t)
	}

	// Changes to the same objects on both sides during the week.
	// Different fields and lines: merged.
	phone.Edit(t, plan.ID, func(it *model.Item) { it.Body = "DAY 1 on the beach\nday 2\nday 3\nday 4" })
	desk.Edit(t, plan.ID, func(it *model.Item) {
		it.Title = "Trip plan (booked)"
		it.Body = "day 1\nday 2\nday 3\nday 4 flight home"
	})
	// The same line: a conflict copy.
	phone.Edit(t, shopping.ID, func(it *model.Item) { it.Body = "bread, sunscreen" })
	desk.Edit(t, shopping.ID, func(it *model.Item) { it.Body = "bread, milk" })
	// The same field: the server's value wins, the phone's is kept in a conflict.
	phone.Edit(t, title.ID, func(it *model.Item) { it.Title = "House by the sea" })
	desk.Edit(t, title.ID, func(it *model.Item) { it.Title = "House renovation" })
	// Delete against edit, both ways: the edit wins.
	if err := desk.Items.Delete(ctx, oldMemo.ID); err != nil {
		t.Fatal(err)
	}
	phone.Edit(t, oldMemo.ID, func(it *model.Item) { it.Body = "still needed" })
	if err := phone.Items.Delete(ctx, keptMemo.ID); err != nil {
		t.Fatal(err)
	}
	desk.Edit(t, keptMemo.ID, func(it *model.Item) { it.Body = "edited at home" })
	// Events: a CalDAV phone app and the offline phone change different
	// properties of one event, and the same property of another; the
	// desktop deletes one the phone did not touch.
	s.PhoneEdit(t, dentist.ID, setProp("LOCATION", "Clinic"))
	phone.EditDav(t, dentist.ID, setProp("DESCRIPTION", "bring the card"))
	s.PhoneEdit(t, meeting.ID, setProp("SUMMARY", "Meeting (moved)"))
	phone.EditDav(t, meeting.ID, setProp("SUMMARY", "Meeting with Ann"))
	desk.DeleteDav(t, cancelled.ID)
	// New on the phone: a calendar with an event, a photo on a memo.
	trip := phone.Calendar(t, "trip")
	ferry := phone.NewEvent(t, trip, "Ferry")
	photo := phone.Attach(t, phoneNew[0], "beach.jpg", []byte("JPEG beach"))
	desk.Sync(t)
	offlineSync(8)

	// Back home: one sync sends the week and pulls the desktop's.
	phoneNet.Offline = false
	r := phone.Sync(t)
	if r.Pending != 0 || r.Rejected != 0 {
		t.Fatalf("reconnect left work: %+v", r)
	}
	if r.Uploaded != 1 {
		t.Errorf("photo uploaded %d times", r.Uploaded)
	}
	if r.Pulled < 70 {
		t.Errorf("pulled %d changes, the desktop made at least 70", r.Pulled)
	}
	if err := s.Blobs.Verify(photo.SHA256); err != nil {
		t.Errorf("server photo: %v", err)
	}
	syncAll(t, phone, desk)
	requireConverged(t, s, phone, desk)

	for _, id := range slices.Concat(phoneNew, deskNew) {
		if it, err := desk.DB.Item(ctx, id); err != nil || it.Deleted {
			t.Errorf("item %s lost: %v", id, err)
		}
	}
	got, _ := desk.DB.Item(ctx, plan.ID)
	if got.Title != "Trip plan (booked)" || got.Body != "DAY 1 on the beach\nday 2\nday 3\nday 4 flight home" || len(got.Tags) != 7 {
		t.Errorf("merged plan: %q %q %v", got.Title, got.Body, got.Tags)
	}
	if it, _ := desk.DB.Item(ctx, oldMemo.ID); it == nil || it.Deleted || it.Body != "still needed" {
		t.Errorf("phone's edit lost to the desktop's delete: %+v", it)
	}
	if it, _ := phone.DB.Item(ctx, keptMemo.ID); it == nil || it.Deleted || it.Body != "edited at home" {
		t.Errorf("desktop's edit lost to the phone's delete: %+v", it)
	}
	dent := serverDav(t, s, dentist.ID).Raw
	if !strings.Contains(dent, "LOCATION:Clinic") || !strings.Contains(dent, "DESCRIPTION:bring the card") {
		t.Errorf("dentist not merged:\n%s", dent)
	}
	if o := serverDav(t, s, cancelled.ID); !o.Deleted {
		t.Error("the desktop's delete of an untouched event was undone")
	}
	if o := serverDav(t, s, ferry.ID); o.Deleted || propOf(t, o.Raw, "SUMMARY") != "Ferry" {
		t.Errorf("ferry: %+v", o)
	}

	// The conflicts appear on the phone, which pushed the losing side.
	open, err := phone.DB.Conflicts(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	var titleConflict, meetingConflict string
	for _, c := range open {
		switch c.EntityID {
		case title.ID:
			titleConflict = c.ID
			if !strings.Contains(string(c.LosingVersion), "House by the sea") {
				t.Errorf("title conflict keeps %s", c.LosingVersion)
			}
		case meeting.ID:
			meetingConflict = c.ID
		}
	}
	if titleConflict == "" || meetingConflict == "" || len(open) != 2 {
		t.Fatalf("open conflicts %+v", open)
	}
	copies, _ := phone.DB.Items(ctx, store.ItemFilter{Tags: []string{"conflict"}})
	if len(copies) != 1 || copies[0].Body != "bread, sunscreen" {
		t.Fatalf("conflict copies %+v", copies)
	}

	// Resolve them as the Conflicts screen does: take the phone's title
	// after all, keep the server's summary, merge the shopping list by hand
	// and delete the copy.
	phone.Edit(t, title.ID, func(it *model.Item) { it.Title = "House by the sea" })
	for _, id := range []string{titleConflict, meetingConflict} {
		if err := phone.DB.ResolveConflict(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	phone.Edit(t, shopping.ID, func(it *model.Item) { it.Body = "bread, milk, sunscreen" })
	if err := phone.Items.Delete(ctx, copies[0].ID); err != nil {
		t.Fatal(err)
	}
	syncAll(t, phone, desk)
	requireConverged(t, s, phone, desk)
	if open, _ := phone.DB.Conflicts(ctx, false); len(open) != 0 {
		t.Errorf("still open: %+v", open)
	}
	for _, c := range []*Client{phone, desk} {
		if it, _ := c.DB.Item(ctx, title.ID); it.Title != "House by the sea" {
			t.Errorf("%s: title %q", c.Name, it.Title)
		}
		if it, _ := c.DB.Item(ctx, shopping.ID); it.Body != "bread, milk, sunscreen" {
			t.Errorf("%s: shopping %q", c.Name, it.Body)
		}
		if cs, _ := c.DB.Items(ctx, store.ItemFilter{Tags: []string{"conflict"}}); len(cs) != 0 {
			t.Errorf("%s: conflict copies left: %d", c.Name, len(cs))
		}
	}
	if got := propOf(t, serverDav(t, s, meeting.ID).Raw, "SUMMARY"); got != "Meeting (moved)" {
		t.Errorf("meeting summary %q: the server's value stays", got)
	}
}
