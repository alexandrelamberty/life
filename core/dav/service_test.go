package dav

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"life/core/collections"
	"life/core/davdoc"
	"life/core/model"
	"life/core/store"
)

var ctx = context.Background()

var brussels, _ = time.LoadLocation("Europe/Brussels")

func newService(t *testing.T) *Service {
	t.Helper()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	clock := time.Date(2026, 12, 7, 9, 0, 0, 0, brussels) // a Monday
	return &Service{DB: db, Zone: "Europe/Brussels", Loc: brussels, Now: func() time.Time {
		clock = clock.Add(time.Second)
		return clock
	}}
}

func str(s string) *string { return &s }

func at(y, mo, d, h, mi int) *davdoc.When {
	return &davdoc.When{Year: y, Month: mo, Day: d, Hour: h, Minute: mi, HasTime: true, Zone: "Europe/Brussels"}
}

func day(y, mo, d int) *davdoc.When { return &davdoc.When{Year: y, Month: mo, Day: d} }

func mustCreate(t *testing.T, s *Service, kind davdoc.Kind, slug string, f davdoc.Fields) *model.DavObject {
	t.Helper()
	o, err := s.Create(ctx, kind, slug, f)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func calendar(t *testing.T, s *Service, slug string, comps ...model.Component) *model.Collection {
	t.Helper()
	now := model.Timestamp{Time: s.now()}
	c := &model.Collection{ID: model.NewID(), Kind: model.KindCalendar, Slug: slug, DisplayName: slug,
		Components: comps, Created: now, Updated: now}
	if err := s.DB.Update(ctx, func(tx *store.Tx) error { return tx.PutCollection(c) }); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCollectionChoice(t *testing.T) {
	s := newService(t)
	// None: "personal" is created, and then reused for every calendar kind.
	ev := mustCreate(t, s, davdoc.Event, "", davdoc.Fields{Summary: str("A"), Start: at(2026, 12, 8, 10, 0)})
	task := mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("T")})
	if ev.CollectionID != task.CollectionID {
		t.Fatalf("event in %s, task in %s", ev.CollectionID, task.CollectionID)
	}
	c, _ := s.DB.Collection(ctx, ev.CollectionID)
	if c.Slug != "personal" {
		t.Errorf("slug %q", c.Slug)
	}
	card := mustCreate(t, s, davdoc.Contact, "", davdoc.Fields{Summary: str("Ann")})
	if c, _ := s.DB.Collection(ctx, card.CollectionID); c.Slug != "contacts" || c.Kind != model.KindAddressbook {
		t.Errorf("contact collection %+v", c)
	}

	// Two calendars take events: a choice is needed.
	calendar(t, s, "work", model.CompEvent)
	_, err := s.Collection(ctx, davdoc.Event, "")
	var choose *collections.ChooseError
	if !errors.As(err, &choose) || len(choose.Candidates) != 2 || choose.Purpose != collections.Event {
		t.Errorf("two calendars: %v", err)
	}
	var ve *model.ValidationError
	// Tasks still have a single list.
	if c, err := s.Collection(ctx, davdoc.Task, ""); err != nil || c.Slug != "personal" {
		t.Errorf("task list %v %v", c, err)
	}
	// A default picks one; a slug overrides it.
	s.Collections = &collections.Service{DB: s.DB, Config: map[collections.Purpose]string{collections.Event: "work"}}
	if c, err := s.Collection(ctx, davdoc.Event, ""); err != nil || c.Slug != "work" {
		t.Errorf("default %v %v", c, err)
	}
	if c, err := s.Collection(ctx, davdoc.Event, "personal"); err != nil || c.Slug != "personal" {
		t.Errorf("slug %v %v", c, err)
	}
	// A calendar that does not take the kind, and an unknown one.
	if _, err := s.Collection(ctx, davdoc.Task, "work"); !errors.As(err, &ve) {
		t.Errorf("work takes tasks? %v", err)
	}
	if _, err := s.Collection(ctx, davdoc.Event, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
}

func TestResolve(t *testing.T) {
	s := newService(t)
	a := mustCreate(t, s, davdoc.Event, "", davdoc.Fields{Summary: str("Dentist"), Start: at(2026, 12, 8, 10, 0)})
	b := mustCreate(t, s, davdoc.Event, "", davdoc.Fields{Summary: str("Dentist follow-up"), Start: at(2026, 12, 9, 10, 0)})
	mustCreate(t, s, davdoc.Event, "", davdoc.Fields{Summary: str("Team lunch"), Start: at(2026, 12, 9, 12, 0)})
	task := mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("Lunch booking")})

	for _, tc := range []struct {
		ref  string
		want string
	}{
		{a.ID, a.ID},
		{strings.ToLower(a.ID), a.ID},
		{b.UID, b.ID},
		{"dentist", a.ID}, // exact summary beats the longer match
		{"follow", b.ID},  // the only partial match
		{"team", ""},      // filled in below
	} {
		o, err := s.Resolve(ctx, davdoc.Event, tc.ref)
		if err != nil {
			t.Errorf("%q: %v", tc.ref, err)
			continue
		}
		if tc.want != "" && o.ID != tc.want {
			t.Errorf("%q: got %s want %s", tc.ref, o.ID, tc.want)
		}
	}
	// The ID of a task is not an event.
	if _, err := s.Resolve(ctx, davdoc.Event, task.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("task as event: %v", err)
	}
	// "lunch" matches only one event: the task is another kind.
	if o, err := s.Resolve(ctx, davdoc.Event, "lunch"); err != nil || o.Summary == nil || *o.Summary != "Team lunch" {
		t.Errorf("lunch: %v %v", o, err)
	}
	var amb *AmbiguousError
	if _, err := s.Resolve(ctx, davdoc.Event, "ti"); !errors.Is(err, ErrNotFound) && !errors.As(err, &amb) {
		t.Errorf("ti: %v", err)
	}
	// Two partial matches, no exact one.
	mustCreate(t, s, davdoc.Event, "", davdoc.Fields{Summary: str("Dentist again"), Start: at(2026, 12, 10, 10, 0)})
	if _, err := s.Resolve(ctx, davdoc.Event, "dentist "); err != nil {
		t.Errorf("exact match with space: %v", err)
	}
	if _, err := s.Resolve(ctx, davdoc.Event, "denti"); !errors.As(err, &amb) || len(amb.Matches) != 3 {
		t.Errorf("denti: %v", err)
	}
	if _, err := s.Resolve(ctx, davdoc.Event, "nothing like it"); !errors.Is(err, ErrNotFound) {
		t.Errorf("none: %v", err)
	}
	// A prefix of the ID.
	if o, err := s.Resolve(ctx, davdoc.Event, a.ID[:20]); err != nil || o.ID != a.ID {
		t.Errorf("prefix: %v %v", o, err)
	}
}

func TestUpdateAndMove(t *testing.T) {
	s := newService(t)
	o := mustCreate(t, s, davdoc.Event, "", davdoc.Fields{Summary: str("Talk"), Start: at(2026, 12, 8, 10, 0),
		End: at(2026, 12, 8, 11, 0)})
	old, err := Parse(o.Raw)
	if err != nil {
		t.Fatal(err)
	}
	before := o.Raw
	if err := s.Update(ctx, o, old, old); err != nil || o.Raw != before {
		t.Fatalf("no-op update changed it: %v", err)
	}
	nf := old
	nf.Location = str("Room 2")
	if err := s.Update(ctx, o, old, nf); err != nil {
		t.Fatal(err)
	}
	got, _ := s.DB.DavByID(ctx, o.ID)
	if !strings.Contains(got.Raw, "LOCATION:Room 2") || !strings.Contains(got.Raw, "SUMMARY:Talk") {
		t.Errorf("raw:\n%s", got.Raw)
	}
	work := calendar(t, s, "work", model.CompEvent)
	if err := s.SaveRaw(ctx, got, got.Raw, "work"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.DB.DavByID(ctx, o.ID); got.CollectionID != work.ID {
		t.Errorf("not moved: %s", got.CollectionID)
	}
	if err := s.Delete(ctx, o.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Resolve(ctx, davdoc.Event, o.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted: %v", err)
	}
}

func TestDone(t *testing.T) {
	s := newService(t)
	plain := mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("Plain")})
	// Recurring tasks come from other clients (Tasks.org): add the rule by hand.
	rec := mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("Weekly"), Due: day(2026, 12, 8)})
	if err := s.SaveRaw(ctx, rec, strings.Replace(rec.Raw, "DUE;", "DTSTART;VALUE=DATE:20261201\r\nRRULE:FREQ=WEEKLY\r\nDUE;", 1), ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rec.Raw, "RRULE:") {
		t.Fatalf("no rule added:\n%s", rec.Raw)
	}
	if r, err := s.Done(ctx, plain); err != nil || r {
		t.Errorf("plain: %v %v", r, err)
	}
	if r, err := s.Done(ctx, rec); err != nil || !r {
		t.Errorf("recurring: %v %v", r, err)
	}
	for _, id := range []string{plain.ID, rec.ID} {
		o, _ := s.DB.DavByID(ctx, id)
		if !strings.Contains(o.Raw, "STATUS:COMPLETED") || !strings.Contains(o.Raw, "COMPLETED:") ||
			!strings.Contains(o.Raw, "PERCENT-COMPLETE:100") {
			t.Errorf("%s:\n%s", id, o.Raw)
		}
	}
	open, _ := s.Tasks(ctx, TaskFilter{})
	if len(open) != 0 {
		t.Errorf("open: %+v", open)
	}
}

func TestAgenda(t *testing.T) {
	s := newService(t)
	mustCreate(t, s, davdoc.Event, "", davdoc.Fields{Summary: str("Standup"), Start: at(2026, 12, 1, 9, 30),
		End: at(2026, 12, 1, 9, 45), RRule: str("FREQ=DAILY;BYDAY=MO,TU,WE,TH,FR")})
	mustCreate(t, s, davdoc.Event, "", davdoc.Fields{Summary: str("Holiday"), Start: day(2026, 12, 8),
		End: day(2026, 12, 9), AllDay: true})
	mustCreate(t, s, davdoc.Event, "", davdoc.Fields{Summary: str("Old"), Start: at(2026, 11, 2, 9, 0)})
	work := calendar(t, s, "work", model.CompEvent)
	mustCreate(t, s, davdoc.Event, "work", davdoc.Fields{Summary: str("Review"), Start: at(2026, 12, 8, 14, 0),
		End: at(2026, 12, 8, 15, 0)})
	_ = work

	from := time.Date(2026, 12, 7, 0, 0, 0, 0, brussels)
	to := from.AddDate(0, 0, 7)
	occ, err := s.Agenda(ctx, from, to, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, o := range occ {
		names = append(names, o.Start.In(brussels).Format("Mon 15:04 ")+o.Summary)
	}
	want := []string{
		"Mon 09:30 Standup",
		"Tue 00:00 Holiday", "Tue 09:30 Standup", "Tue 14:00 Review",
		"Wed 09:30 Standup", "Thu 09:30 Standup", "Fri 09:30 Standup",
	}
	if strings.Join(names, "|") != strings.Join(want, "|") {
		t.Errorf("agenda:\n got %q\nwant %q", names, want)
	}
	for _, o := range occ {
		if o.Summary == "Holiday" && (!o.AllDay || o.End.Sub(o.Start) != 48*time.Hour) {
			t.Errorf("holiday %v–%v", o.Start, o.End)
		}
		if o.Summary == "Standup" && !o.Recurring {
			t.Errorf("standup not recurring")
		}
	}
	only, _ := s.Agenda(ctx, from, to, []string{"work"})
	if len(only) != 1 || only[0].Calendar != "work" {
		t.Errorf("work only: %+v", only)
	}
}

func TestTasks(t *testing.T) {
	s := newService(t) // now: Monday 2026-12-07 09:00 Brussels
	project := model.NewID()
	mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("Overdue day"), Due: day(2026, 12, 6)})
	mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("Due 8am"), Due: at(2026, 12, 7, 8, 0)})
	mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("Due today"), Due: day(2026, 12, 7)})
	mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("Due tonight"), Due: at(2026, 12, 7, 20, 0)})
	mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("Tomorrow"), Due: day(2026, 12, 8)})
	mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("Someday")})
	mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("Project"), Categories: []string{"project:" + project}})
	done := mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("Finished"), Due: day(2026, 12, 1)})
	if _, err := s.Done(ctx, done); err != nil {
		t.Fatal(err)
	}

	names := func(f TaskFilter) string {
		ts, err := s.Tasks(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, x := range ts {
			out = append(out, x.Summary)
		}
		return strings.Join(out, ", ")
	}
	for _, tc := range []struct {
		f    TaskFilter
		want string
	}{
		{TaskFilter{}, "Overdue day, Due 8am, Due tonight, Due today, Tomorrow, Project, Someday"},
		{TaskFilter{Show: "today"}, "Overdue day, Due 8am, Due tonight, Due today"},
		{TaskFilter{Show: "overdue"}, "Overdue day, Due 8am"},
		{TaskFilter{Show: "all"}, "Finished, Overdue day, Due 8am, Due tonight, Due today, Tomorrow, Project, Someday"},
		{TaskFilter{Category: "project:" + project}, "Project"}, // an ordinary category (decision 0077)
		{TaskFilter{Lists: []string{"other"}}, ""},
	} {
		if got := names(tc.f); got != tc.want {
			t.Errorf("%+v:\n got %s\nwant %s", tc.f, got, tc.want)
		}
	}
}

// A subtask names its parent's UID (decision 0100); Shown is the filter
// Tasks applies.
func TestTaskParentAndShown(t *testing.T) {
	s := newService(t) // now: Monday 2026-12-07 09:00 Brussels
	p := mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("Backups"), Body: "Restic to the NAS", Categories: []string{"homelab"}})
	mustCreate(t, s, davdoc.Task, "", davdoc.Fields{Summary: str("Pick the tool"), Parent: &p.UID})
	ts, err := s.Tasks(ctx, TaskFilter{Show: "all"})
	if err != nil || len(ts) != 2 {
		t.Fatalf("%d tasks, %v", len(ts), err)
	}
	for _, x := range ts {
		switch x.Summary {
		case "Backups":
			if x.UID != p.UID || x.Parent != "" || !x.Notes || len(x.Categories) != 1 {
				t.Errorf("parent: %+v", x)
			}
		case "Pick the tool":
			if x.Parent != p.UID || x.Notes {
				t.Errorf("subtask: %+v", x)
			}
		}
	}
	late := time.Date(2026, 12, 6, 0, 0, 0, 0, brussels)
	for _, tc := range []struct {
		t    Task
		show string
		want bool
	}{
		{Task{Status: "NEEDS-ACTION"}, "", true},
		{Task{Status: "COMPLETED"}, "open", false},
		{Task{Status: "COMPLETED"}, "all", true},
		{Task{Status: "NEEDS-ACTION", Due: &late, DueDate: true}, "overdue", true},
		{Task{Status: "NEEDS-ACTION"}, "today", false},
	} {
		if got := s.Shown(tc.t, tc.show); got != tc.want {
			t.Errorf("%+v %q: %v", tc.t, tc.show, got)
		}
	}
}

func TestJournalAndContacts(t *testing.T) {
	s := newService(t)
	mustCreate(t, s, davdoc.Journal, "", davdoc.Fields{Summary: str("Mon"), Date: day(2026, 12, 7), Body: "Hello"})
	mustCreate(t, s, davdoc.Journal, "", davdoc.Fields{Summary: str("Sun"), Date: day(2026, 12, 6)})
	if o, err := s.JournalOn(ctx, time.Date(2026, 12, 7, 0, 0, 0, 0, brussels)); err != nil || *o.Summary != "Mon" {
		t.Errorf("on: %v %v", o, err)
	}
	if _, err := s.JournalOn(ctx, time.Date(2026, 12, 5, 0, 0, 0, 0, brussels)); !errors.Is(err, ErrNotFound) {
		t.Errorf("none: %v", err)
	}
	if js, _ := s.Journals(ctx, 1); len(js) != 1 || *js[0].Summary != "Mon" {
		t.Errorf("newest: %+v", js)
	}

	mustCreate(t, s, davdoc.Contact, "", davdoc.Fields{Summary: str("Ann Lee"), Emails: []string{"ann@example.org"},
		Phones: []string{"+32 470 12 34 56"}})
	mustCreate(t, s, davdoc.Contact, "", davdoc.Fields{Summary: str("Bob")})
	mustCreate(t, s, davdoc.Contact, "", davdoc.Fields{Summary: str("Raphaël Dubois"), Org: str("Dubois Jardins")})
	for q, n := range map[string]int{"": 3, "ann": 1, "EXAMPLE": 1, "0470 12 34 56": 1, "+32470": 1, "0471": 0, "zzz": 0,
		"raphael": 1, "jardins": 1, "JARDÍNS": 1} {
		got, err := s.FindContacts(ctx, q)
		if err != nil || len(got) != n {
			t.Errorf("%q: %d %v", q, len(got), err)
		}
	}
}

func TestDocument(t *testing.T) {
	s := newService(t)
	o := mustCreate(t, s, davdoc.Event, "", davdoc.Fields{Summary: str("Talk"), Start: at(2026, 12, 8, 10, 0),
		End: at(2026, 12, 8, 11, 0)})
	b, _, err := s.Document(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"id: " + o.ID, "kind: event", "calendar: personal", "start: 2026-12-08 10:00 Europe/Brussels"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %q in\n%s", want, b)
		}
	}
}

// TestMove: objects move to a collection of their kind in one transaction,
// raw text unchanged, each with an outbox row (decision 0078).
func TestMove(t *testing.T) {
	type setup struct {
		s                *Service
		ev1, ev2, task   *model.DavObject
		card, dup        *model.DavObject
		work, todo, home *model.Collection
	}
	prep := func(t *testing.T) setup {
		s := newService(t)
		var x setup
		x.s = s
		calendar(t, s, "personal", model.CompEvent, model.CompTodo)
		x.work = calendar(t, s, "work", model.CompEvent, model.CompTodo)
		x.todo = calendar(t, s, "todo", model.CompTodo)
		x.ev1 = mustCreate(t, s, davdoc.Event, "personal", davdoc.Fields{Summary: str("Dentist"), Start: at(2026, 12, 8, 10, 0)})
		x.ev2 = mustCreate(t, s, davdoc.Event, "work", davdoc.Fields{Summary: str("Standup"), Start: at(2026, 12, 8, 9, 0)})
		x.task = mustCreate(t, s, davdoc.Task, "personal", davdoc.Fields{Summary: str("Call bank")})
		x.card = mustCreate(t, s, davdoc.Contact, "", davdoc.Fields{Summary: str("Ann")})
		now := model.Timestamp{Time: s.now()}
		x.home = &model.Collection{ID: model.NewID(), Kind: model.KindAddressbook, Slug: "home", DisplayName: "home", Created: now, Updated: now}
		if err := s.DB.Update(ctx, func(tx *store.Tx) error { return tx.PutCollection(x.home) }); err != nil {
			t.Fatal(err)
		}
		// An event in work with the UID of ev1: ev1 cannot join it there.
		raw := strings.Replace(x.ev1.Raw, "SUMMARY:Dentist", "SUMMARY:Copy", 1)
		x.dup = &model.DavObject{ID: model.NewID(), CollectionID: x.work.ID, Href: "copy.ics", Raw: raw}
		if err := s.SaveRaw(ctx, x.dup, raw, ""); err != nil {
			t.Fatal(err)
		}
		return x
	}
	tests := []struct {
		name  string
		objs  func(x setup) []*model.DavObject
		slug  string
		moved int    // objects moved
		err   string // part of the error; "" = none
	}{
		{"one event", func(x setup) []*model.DavObject { return []*model.DavObject{x.ev2} }, "personal", 1, ""},
		{"already there", func(x setup) []*model.DavObject { return []*model.DavObject{x.ev2} }, "work", 0, ""},
		{"no collection named", func(x setup) []*model.DavObject { return []*model.DavObject{x.ev2} }, " ", 0, "no collection"},
		{"several, one already there", func(x setup) []*model.DavObject { return []*model.DavObject{x.ev1, x.ev2} }, "personal", 1, ""},
		{"a task to a task list", func(x setup) []*model.DavObject { return []*model.DavObject{x.task} }, "todo", 1, ""},
		{"an event to a task list", func(x setup) []*model.DavObject { return []*model.DavObject{x.ev2} }, "todo", 0, "does not take"},
		{"a contact", func(x setup) []*model.DavObject { return []*model.DavObject{x.card} }, "home", 1, ""},
		{"a contact to a calendar", func(x setup) []*model.DavObject { return []*model.DavObject{x.card} }, "work", 0, "no addressbook"},
		{"mixed kinds", func(x setup) []*model.DavObject { return []*model.DavObject{x.ev2, x.task} }, "personal", 0, "different kinds"},
		{"unknown collection", func(x setup) []*model.DavObject { return []*model.DavObject{x.ev2} }, "nope", 0, "no calendar"},
		{"the same object twice", func(x setup) []*model.DavObject { return []*model.DavObject{x.ev2, x.ev2} }, "personal", 1, ""},
		{"UID taken: nothing moves", func(x setup) []*model.DavObject { return []*model.DavObject{x.ev2, x.ev1} }, "work", 0, "UID"},
		{"nothing to move", func(x setup) []*model.DavObject { return nil }, "work", 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x := prep(t)
			objs := tt.objs(x)
			before := map[string]*model.DavObject{}
			for _, o := range objs {
				c := *o
				before[o.ID] = &c
			}
			moved, err := x.s.Move(ctx, objs, tt.slug)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("err %v, want %q", err, tt.err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if len(moved) != tt.moved {
				t.Errorf("moved %d, want %d", len(moved), tt.moved)
			}
			for id, b := range before {
				got, err := x.s.DB.DavByID(ctx, id)
				if err != nil {
					t.Fatal(err)
				}
				if got.Raw != b.Raw {
					t.Errorf("%s: raw changed", id)
				}
				wasMoved := false
				for _, m := range moved {
					wasMoved = wasMoved || m.ID == id
				}
				c, _ := x.s.DB.Collection(ctx, got.CollectionID)
				switch {
				case wasMoved && c.Slug != tt.slug:
					t.Errorf("%s in %s, want %s", id, c.Slug, tt.slug)
				case !wasMoved && got.CollectionID != b.CollectionID:
					t.Errorf("%s moved to %s", id, c.Slug)
				}
				var rows []store.OutboxEntry
				x.s.DB.Update(ctx, func(tx *store.Tx) error {
					rows, err = tx.OutboxFor(model.EntityDav, id)
					return err
				})
				if wasMoved && len(rows) == 0 {
					t.Errorf("%s: no outbox row", id)
				}
			}
		})
	}
}

func TestUpdateMany(t *testing.T) {
	type setup struct {
		s         *Service
		a, b, bad *model.DavObject
	}
	prep := func(t *testing.T) setup {
		s := newService(t)
		calendar(t, s, "personal", model.CompEvent, model.CompTodo)
		x := setup{s: s}
		x.a = mustCreate(t, s, davdoc.Task, "personal", davdoc.Fields{Summary: str("Call bank"), Due: day(2026, 11, 8)})
		x.b = mustCreate(t, s, davdoc.Task, "personal", davdoc.Fields{Summary: str("Fix gutter")})
		// An object whose text does not parse: applying to it fails.
		c := *x.b
		c.Raw = "not iCalendar"
		x.bad = &c
		return x
	}
	due := func(when *davdoc.When) func(f davdoc.Fields) davdoc.Fields {
		return func(f davdoc.Fields) davdoc.Fields { f.Due = when; return f }
	}
	keep := func(f davdoc.Fields) davdoc.Fields { return f }
	type step struct {
		obj func(x setup) *model.DavObject
		set func(davdoc.Fields) davdoc.Fields
	}
	a := func(x setup) *model.DavObject { return x.a }
	b := func(x setup) *model.DavObject { return x.b }
	bad := func(x setup) *model.DavObject { return x.bad }
	tests := []struct {
		name    string
		steps   []step
		changed int
		err     bool
	}{
		{"two tasks", []step{{a, due(day(2026, 12, 16))}, {b, due(day(2026, 12, 16))}}, 2, false},
		{"one unchanged", []step{{a, keep}, {b, due(day(2026, 12, 16))}}, 1, false},
		{"nothing", nil, 0, false},
		{"one fails: none changes", []step{{a, due(day(2026, 12, 16))}, {bad, due(day(2026, 12, 16))}}, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x := prep(t)
			before := map[string]string{x.a.ID: x.a.Raw, x.b.ID: x.b.Raw}
			var chs []Change
			for _, st := range tt.steps {
				o := st.obj(x)
				old, _ := Parse(o.Raw)
				chs = append(chs, Change{Obj: o, Old: old, New: st.set(old)})
			}
			n, err := x.s.UpdateMany(ctx, chs)
			if (err != nil) != tt.err {
				t.Fatalf("err %v, want error %v", err, tt.err)
			}
			if n != tt.changed {
				t.Errorf("changed %d, want %d", n, tt.changed)
			}
			changed := 0
			for id, raw := range before {
				got, err := x.s.DB.DavByID(ctx, id)
				if err != nil {
					t.Fatal(err)
				}
				if got.Raw == raw {
					continue
				}
				changed++
				if !strings.Contains(got.Raw, "DUE;VALUE=DATE:20261216") {
					t.Errorf("%s: no new due in\n%s", id, got.Raw)
				}
				var rows []store.OutboxEntry
				x.s.DB.Update(ctx, func(tx *store.Tx) error {
					rows, err = tx.OutboxFor(model.EntityDav, id)
					return err
				})
				if len(rows) == 0 {
					t.Errorf("%s: no outbox row", id)
				}
			}
			if changed != tt.changed {
				t.Errorf("%d objects changed in the database, want %d", changed, tt.changed)
			}
		})
	}
}
