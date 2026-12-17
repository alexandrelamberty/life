package services

import (
	"slices"
	"strings"
	"testing"

	"life/core/client"
	"life/core/davdoc"
	"life/core/editflow"
)

// changedLines returns the lines of after that are not in before.
func changedLines(before, after string) []string {
	var out []string
	for _, l := range strings.Split(after, "\r\n") {
		if !strings.Contains(before, l) {
			out = append(out, l)
		}
	}
	return out
}

func TestEvents(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	s := a.Calendar
	before := outboxSeq(t, a)
	ev := must[*Event](t)(s.SaveEvent(EventInput{Summary: "Dentist", Location: "Main St 1",
		Start: When{Date: "2026-12-08", Time: "10:00"}, End: When{Date: "2026-12-08", Time: "10:30"}}))
	if ev.Calendar != "personal" || ev.Start.Zone != "Europe/Brussels" || ev.Start.Time != "10:00" {
		t.Errorf("created %+v", ev)
	}
	if outboxSeq(t, a) <= before {
		t.Error("no outbox row")
	}
	weekly := must[*Event](t)(s.SaveEvent(EventInput{Summary: "Swim", Start: When{Date: "2026-12-07"},
		End: When{Date: "2026-12-07"}, AllDay: true, RRule: "FREQ=WEEKLY;COUNT=3"}))
	if !weekly.AllDay || weekly.RRule != "FREQ=WEEKLY;COUNT=3" {
		t.Errorf("all-day %+v", weekly)
	}

	occ := must[[]Occurrence](t)(s.Agenda("2026-12-07", "2026-12-28", nil))
	var swims, dentist int
	for _, o := range occ {
		switch o.Summary {
		case "Swim":
			swims++
			if !o.AllDay || !o.Recurring || !strings.HasSuffix(o.Start, "T00:00:00+01:00") {
				t.Errorf("swim %+v", o)
			}
		case "Dentist":
			dentist++
			if o.Start != "2026-12-08T10:00:00+01:00" || o.End != "2026-12-08T10:30:00+01:00" {
				t.Errorf("dentist %+v", o)
			}
		}
	}
	if swims != 3 || dentist != 1 {
		t.Errorf("agenda %+v", occ)
	}
	if occ := must[[]Occurrence](t)(s.Agenda("2026-12-09", "2026-12-14", nil)); len(occ) != 0 {
		t.Errorf("empty range %+v", occ)
	}
	if _, err := s.Agenda("monday", "2026-12-14", nil); err == nil {
		t.Error("bad date accepted")
	}

	// Changing the summary writes only SUMMARY (and the stamps).
	o, _ := a.c.DB.DavByID(ctx, ev.ID)
	in := EventInput{ID: ev.ID, Summary: "Dentist (Dr. Ada)", Location: ev.Location, Start: ev.Start, End: ev.End, Body: ev.Body}
	must[*Event](t)(s.SaveEvent(in))
	o2, _ := a.c.DB.DavByID(ctx, ev.ID)
	changed := strings.Join(changedLines(o.Raw, o2.Raw), "\n")
	if !strings.Contains(changed, "SUMMARY:Dentist (Dr. Ada)") || strings.Contains(changed, "DTSTART") ||
		strings.Contains(changed, "LOCATION") {
		t.Errorf("changed lines:\n%s", changed)
	}
	// Saving the form unchanged writes nothing.
	in.Summary = "Dentist (Dr. Ada)"
	seq := outboxSeq(t, a)
	must[*Event](t)(s.SaveEvent(in))
	if outboxSeq(t, a) != seq {
		t.Error("unchanged save wrote an outbox row")
	}

	if _, err := s.SaveEvent(EventInput{Summary: "x", Start: When{Date: "2026-13-01"}}); err == nil {
		t.Error("bad date accepted")
	}
	d := must[*editflow.Draft](t)(s.EditEvent(ev.ID))
	if d.Kind != davdoc.Event || !strings.Contains(d.Content, "summary: Dentist (Dr. Ada)") {
		t.Errorf("draft %+v", d)
	}
	a.Items.Discard(d.ID)
	if err := s.DeleteEvent(ev.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetEvent(ev.ID); err == nil {
		t.Error("deleted event still there")
	}
	if _, err := a.Tasks.Get(weekly.ID); err == nil {
		t.Error("an event served as a task")
	}
}

func TestTasks(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil) // clock: 2026-12-07 09:00 Brussels
	s := a.Tasks
	late := must[*TaskDetail](t)(s.Save(TaskInput{Summary: "Prune roses", Due: When{Date: "2026-12-06"}, Priority: 1}))
	if !late.Overdue || late.Priority != 1 {
		t.Errorf("late %+v", late)
	}
	soon := must[*TaskDetail](t)(s.Save(TaskInput{Summary: "Buy seeds", Due: When{Date: "2026-12-07", Time: "17:00"}}))
	if soon.Overdue || soon.Due.Time != "17:00" {
		t.Errorf("soon %+v", soon)
	}
	must[*TaskDetail](t)(s.Save(TaskInput{Summary: "Someday"}))

	open := must[[]Task](t)(s.List(TaskFilter{}))
	if len(open) != 3 || open[0].Summary != "Prune roses" || open[2].Summary != "Someday" {
		t.Errorf("open %+v", open)
	}
	if got := must[[]Task](t)(s.List(TaskFilter{Show: "today"})); len(got) != 2 {
		t.Errorf("today %+v", got)
	}
	if rec, err := s.Complete(late.ID); err != nil || rec {
		t.Fatalf("complete %v %v", rec, err)
	}
	if got := must[[]Task](t)(s.List(TaskFilter{})); len(got) != 2 {
		t.Errorf("after complete %+v", got)
	}
	if d := must[*TaskDetail](t)(s.Get(late.ID)); !d.Done || d.Completed == "" {
		t.Errorf("completed %+v", d)
	}
	if err := s.Reopen(late.ID); err != nil {
		t.Fatal(err)
	}
	if d := must[*TaskDetail](t)(s.Get(late.ID)); d.Done || d.Status != "NEEDS-ACTION" {
		t.Errorf("reopened %+v", d)
	}
	if lists := must[[]Collection](t)(s.Lists()); len(lists) != 1 || lists[0].Slug != "personal" {
		t.Errorf("lists %+v", lists)
	}
	if err := s.Delete(soon.ID); err != nil {
		t.Fatal(err)
	}
}

func TestJournal(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	s := a.Journal
	if j, err := s.ForDate("2026-12-07"); j != nil || err != nil {
		t.Fatalf("empty day %+v %v", j, err)
	}
	j := must[*Journal](t)(s.Save(JournalInput{Date: "2026-12-07", Summary: "Monday", Body: "Felt **good**."}))
	if j.Date != "2026-12-07" || !strings.Contains(j.HTML, "<strong>good</strong>") {
		t.Errorf("saved %+v", j)
	}
	must[*Journal](t)(s.Save(JournalInput{Date: "2026-11-30", Body: "Earlier."}))
	got := must[*Journal](t)(s.ForDate("2026-12-07"))
	if got == nil || got.ID != j.ID {
		t.Fatalf("for date %+v", got)
	}
	list := must[[]JournalSummary](t)(s.List("2026-12-01", "2026-12-31"))
	if len(list) != 1 || list[0].ID != j.ID {
		t.Errorf("range %+v", list)
	}
	if all := must[[]JournalSummary](t)(s.List("", "")); len(all) != 2 || all[0].Date != "2026-12-07" {
		t.Errorf("all %+v", all)
	}
	nd := must[*editflow.Draft](t)(s.New("2026-12-08", ""))
	if !strings.Contains(nd.Content, "2026-12-08") {
		t.Errorf("new draft %s", nd.Content)
	}
	res := must[*SubmitResult](t)(a.Items.Submit(nd.ID, nd.Content+"\nTuesday notes.\n"))
	if res.Outcome != "saved" {
		t.Fatalf("submit %+v", res)
	}
	if got := must[*Journal](t)(s.ForDate("2026-12-08")); got == nil || !strings.Contains(got.Body, "Tuesday notes.") {
		t.Errorf("new entry %+v", got)
	}
}

func TestContacts(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	s := a.Contacts
	c := must[*Contact](t)(s.Save(ContactInput{Name: "Ada Lovelace", Given: "Ada", Family: "Lovelace", Org: "Analytical",
		Emails: []string{"ada@example.org", " "}, Phones: []string{"+32 470 12 34 56"}, Birthday: "--12-10"}))
	if c.Book != "contacts" || len(c.Emails) != 1 || c.Birthday.Date != "--12-10" {
		t.Errorf("saved %+v", c)
	}
	must[*Contact](t)(s.Save(ContactInput{Name: "Grace Hopper"}))
	if got := must[[]ContactSummary](t)(s.Search("0470 12 34")); len(got) != 1 || got[0].ID != c.ID || got[0].Org != "Analytical" {
		t.Errorf("by phone %+v", got)
	}
	if got := must[[]ContactSummary](t)(s.List()); len(got) != 2 || got[0].Name != "Ada Lovelace" {
		t.Errorf("list %+v", got)
	}
	in := ContactInput{ID: c.ID, Name: c.Name, Given: c.Given, Family: c.Family, Org: c.Org, Emails: c.Emails,
		Phones: append(c.Phones, "+32 2 123 45 67"), Birthday: c.Birthday.Date}
	got := must[*Contact](t)(s.Save(in))
	if len(got.Phones) != 2 {
		t.Errorf("phones %+v", got.Phones)
	}
	if _, err := s.Save(ContactInput{Name: "x", Birthday: "tomorrow"}); err == nil {
		t.Error("bad birthday accepted")
	}
	if err := s.Delete(c.ID); err != nil {
		t.Fatal(err)
	}
}

func TestSearchAndConflicts(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Été à la mer", Tags: []string{"travel"}}))
	must[*Event](t)(a.Calendar.SaveEvent(EventInput{Summary: "Mer trip", Start: When{Date: "2026-12-20"}, End: When{Date: "2026-12-20"}, AllDay: true}))
	rs := must[[]SearchResult](t)(a.Search.Query("ete", 0))
	if len(rs) != 1 || rs[0].Kind != "note" {
		t.Errorf("diacritics %+v", rs)
	}
	if rs := must[[]SearchResult](t)(a.Search.Query("mer", 0)); len(rs) != 2 {
		t.Errorf("items and events %+v", rs)
	}
	if rs := must[[]SearchResult](t)(a.Search.Query("mer type:note", 0)); len(rs) != 1 {
		t.Errorf("type filter %+v", rs)
	}
	if cs := must[[]client.Conflict](t)(a.Conflicts.List(false)); len(cs) != 0 {
		t.Errorf("conflicts %+v", cs)
	}
}

// A time block is an event naming its task (decision 0103): the agenda and
// the event say which task; editing the event keeps the link.
func TestTimeBlock(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	task := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{Summary: "Homelab backups"}))
	ev := must[*Event](t)(a.Calendar.SaveEvent(EventInput{Summary: task.Summary, Task: task.ID,
		Start: When{Date: "2026-12-08", Time: "18:30"}, End: When{Date: "2026-12-08", Time: "19:45"}}))
	if ev.Task == nil || ev.Task.ID != task.ID || ev.Task.Summary != "Homelab backups" || ev.Task.Done {
		t.Fatalf("event task: %+v", ev.Task)
	}
	occ := must[[]Occurrence](t)(a.Calendar.Agenda("2026-12-08", "2026-12-09", nil))
	if len(occ) != 1 || occ[0].Task == nil || occ[0].Task.ID != task.ID {
		t.Fatalf("agenda: %+v", occ)
	}
	// Changing the event keeps its task.
	ev = must[*Event](t)(a.Calendar.SaveEvent(EventInput{ID: ev.ID, Summary: "Backups", Start: ev.Start,
		End: When{Date: "2026-12-08", Time: "20:00", Zone: ev.End.Zone}}))
	if ev.Task == nil || ev.Task.ID != task.ID {
		t.Errorf("after a change: %+v", ev.Task)
	}
	must[bool](t)(a.Tasks.Complete(task.ID))
	if occ := must[[]Occurrence](t)(a.Calendar.Agenda("2026-12-08", "2026-12-09", nil)); !occ[0].Task.Done {
		t.Error("the block does not show its task done")
	}
	// An unknown task is refused; a deleted one leaves a plain event.
	if _, err := a.Calendar.SaveEvent(EventInput{Summary: "x", Task: "01JD8K2Q7XG4M9T3V5W8Y0ZB1C",
		Start: When{Date: "2026-12-08", Time: "09:00"}, End: When{Date: "2026-12-08", Time: "10:00"}}); err == nil {
		t.Error("an unknown task was accepted")
	}
	if err := a.Tasks.Delete(task.ID); err != nil {
		t.Fatal(err)
	}
	if occ := must[[]Occurrence](t)(a.Calendar.Agenda("2026-12-08", "2026-12-09", nil)); occ[0].Task != nil {
		t.Errorf("deleted task still named: %+v", occ[0].Task)
	}
}

// Mood and tags (decision 0101): saved when given, kept when not; search;
// word counts.
func TestJournalMoodAndTags(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	s := a.Journal
	good, tags := "Good", []string{"#homelab", "life-suite", " homelab ", ""}
	j := must[*Journal](t)(s.Save(JournalInput{Date: "2026-12-07", Body: "## Highlights\n- Fixed the *backups* - at last", Mood: &good, Tags: &tags}))
	if j.Mood != "good" || !slices.Equal(j.Tags, []string{"homelab", "life-suite"}) || j.Words != 6 {
		t.Fatalf("saved %+v", j)
	}
	// Today's inline entry saves the text alone: mood and tags stay.
	j = must[*Journal](t)(s.Save(JournalInput{ID: j.ID, Date: j.Date, Body: "Fixed the backups."}))
	if j.Mood != "good" || len(j.Tags) != 2 {
		t.Fatalf("kept %+v", j)
	}
	bad := "ecstatic"
	if _, err := s.Save(JournalInput{ID: j.ID, Date: j.Date, Body: j.Body, Mood: &bad}); err == nil {
		t.Error("ecstatic accepted")
	}
	none, empty := "", []string{}
	j = must[*Journal](t)(s.Save(JournalInput{ID: j.ID, Date: j.Date, Body: j.Body, Mood: &none, Tags: &empty}))
	if j.Mood != "" || len(j.Tags) != 0 {
		t.Fatalf("cleared %+v", j)
	}
	must[*Journal](t)(s.Save(JournalInput{Date: "2026-11-08", Summary: "Rain", Body: "A quiet day.", Tags: &tags}))
	for q, want := range map[string]int{"backups": 1, "QUIET day": 1, "rain": 1, "homelab": 1, "fixed quiet": 0, "": 2} {
		if got := must[[]JournalSummary](t)(s.Search(q)); len(got) != want {
			t.Errorf("search %q: %d entries, want %d", q, len(got), want)
		}
	}
	if l := must[[]JournalSummary](t)(s.List("", "")); l[1].Words != 3 || len(l[1].Tags) != 2 {
		t.Errorf("list %+v", l)
	}
}

// This day: tasks done, items, memos and events of the day, entries of
// earlier years on the same day, and the last entry before it.
func TestJournalDay(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil) // the clock says 2026-12-07 09:00
	note := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Neovim"}))
	memo := must[*Item](t)(a.Items.Create(NewItem{Type: "memo", Title: "Order a filter"}))
	task := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{Summary: "Defrost fridge"}))
	must[*TaskDetail](t)(a.Tasks.Save(TaskInput{Summary: "Still open"}))
	if _, err := a.Tasks.Complete(task.ID); err != nil {
		t.Fatal(err)
	}
	must[*Event](t)(a.Calendar.SaveEvent(EventInput{Summary: "Dentist", Start: When{Date: "2026-12-07", Time: "14:00"}, End: When{Date: "2026-12-07", Time: "15:00"}}))
	must[*Event](t)(a.Calendar.SaveEvent(EventInput{Summary: "Tomorrow", Start: When{Date: "2026-12-08", Time: "14:00"}, End: When{Date: "2026-12-08", Time: "15:00"}}))
	for _, d := range []string{"2025-12-07", "2024-12-07", "2026-12-01", "2025-12-08"} {
		must[*Journal](t)(a.Journal.Save(JournalInput{Date: d, Body: "Entry of " + d}))
	}

	d := must[*JournalDay](t)(a.Journal.Day("2026-12-07"))
	if len(d.Done) != 1 || d.Done[0].Title != "Defrost fridge" || d.Done[0].Time != "09:00" || !strings.HasPrefix(d.Done[0].Ref, "dav:calendars/") {
		t.Errorf("done %+v", d.Done)
	}
	if len(d.Edited) != 1 || d.Edited[0].ID != note.ID || d.Edited[0].Type != "note" || d.Edited[0].Ref != note.ID {
		t.Errorf("edited %+v", d.Edited)
	}
	if len(d.Memos) != 1 || d.Memos[0].ID != memo.ID {
		t.Errorf("memos %+v", d.Memos)
	}
	if len(d.Events) != 1 || d.Events[0].Title != "Dentist" || d.Events[0].Time != "14:00" || !strings.HasPrefix(d.Events[0].Ref, "dav:calendars/") {
		t.Errorf("events %+v", d.Events)
	}
	if len(d.OnThisDay) != 2 || d.OnThisDay[0].Date != "2025-12-07" || d.OnThisDay[1].Date != "2024-12-07" {
		t.Errorf("on this day %+v", d.OnThisDay)
	}
	if d.Last == nil || d.Last.Date != "2026-12-01" {
		t.Errorf("last %+v", d.Last)
	}

	other := must[*JournalDay](t)(a.Journal.Day("2026-12-06"))
	if len(other.Done)+len(other.Edited)+len(other.Memos)+len(other.Events) != 0 || other.Last == nil || other.Last.Date != "2026-12-01" {
		t.Errorf("another day %+v", other)
	}
	if _, err := a.Journal.Day("7 Dec"); err == nil {
		t.Error("bad date accepted")
	}
}
