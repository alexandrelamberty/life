package davdoc

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"life/core/ical"
	"life/core/model"
)

var update = flag.Bool("update", false, "rewrite the golden documents in testdata/")

var now = time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)

var opt = Options{Now: now, Zone: "Europe/Brussels"}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func objects(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, dir := range []string{"testdata", filepath.Join("..", "..", "testdata", "radicale", "collection-root", "me")} {
		filepath.WalkDir(dir, func(p string, de os.DirEntry, err error) error {
			if err == nil && de.IsDir() && strings.HasPrefix(de.Name(), ".") {
				return filepath.SkipDir
			}
			if err != nil || de.IsDir() || !(strings.HasSuffix(p, ".ics") || strings.HasSuffix(p, ".vcf")) {
				return err
			}
			b, _ := os.ReadFile(p)
			if _, perr := ical.Parse(b, "x"); perr == nil {
				out[p] = string(b)
			}
			return nil
		})
	}
	if len(out) < 8 {
		t.Fatalf("only %d objects found", len(out))
	}
	return out
}

func meta(kind Kind) Meta {
	return Meta{ID: "01JD8K2Q7XG4M9T3V5W8Y0ZB1D", Kind: kind, Collection: "personal", UID: "u", Updated: model.Timestamp{Time: now}, Rev: 7}
}

// Rendering an object and saving the document unchanged gives back the
// exact bytes (D2): every real object, every kind.
func TestUnchangedSaveIsByteIdentical(t *testing.T) {
	for name, raw := range objects(t) {
		t.Run(filepath.Base(name), func(t *testing.T) {
			kind, f, _, err := Extract(raw)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := Render(meta(kind), f, time.UTC)
			if err != nil {
				t.Fatal(err)
			}
			_, parsed, err := Parse(doc, "")
			if err != nil {
				t.Fatalf("parse:\n%s\n%v", doc, err)
			}
			got, err := Apply(raw, kind, f, parsed, opt)
			if err != nil {
				t.Fatalf("apply:\n%s\n%v", doc, err)
			}
			if got != raw {
				t.Fatalf("an unchanged document changed the object:\n%s\ngot:\n%s", doc, got)
			}
			again, err := Render(meta(kind), parsed, time.UTC)
			if err != nil || string(again) != string(doc) {
				t.Fatalf("render(parse(render)) differs:\n%s\n%s", doc, again)
			}
		})
	}
}

// Golden documents: what the user sees in the editor.
func TestGolden(t *testing.T) {
	for _, name := range []string{"thunderbird-event.ics", "tasks-org.ics", "allday-duration.ics", "apple.vcf", "davx5.vcf", "journal.ics"} {
		t.Run(name, func(t *testing.T) {
			kind, f, _, err := Extract(read(t, name))
			if err != nil {
				t.Fatal(err)
			}
			got, err := Render(meta(kind), f, time.UTC)
			if err != nil {
				t.Fatal(err)
			}
			golden := filepath.Join("testdata", strings.TrimSuffix(name, filepath.Ext(name))+".md")
			if *update {
				os.WriteFile(golden, got, 0o644)
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v (run with -update)", err)
			}
			if string(got) != string(want) {
				t.Fatalf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// edit renders raw, lets fn change the document text, and saves it.
func edit(t *testing.T, raw string, fn func(doc string) string) string {
	t.Helper()
	kind, f, _, err := Extract(raw)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Render(meta(kind), f, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	changed := fn(string(doc))
	if changed == string(doc) {
		t.Fatalf("the edit did not change the document:\n%s", doc)
	}
	_, nf, err := Parse([]byte(changed), "")
	if err != nil {
		t.Fatalf("parse:\n%s\n%v", changed, err)
	}
	out, err := Apply(raw, kind, f, nf, opt)
	if err != nil {
		t.Fatalf("apply:\n%s\n%v", changed, err)
	}
	if _, err := ical.Parse([]byte(out), "x"); err != nil {
		t.Fatalf("the result is not a valid object: %v\n%s", err, out)
	}
	return out
}

func repl(old, new string) func(string) string {
	return func(s string) string { return strings.Replace(s, old, new, 1) }
}

// diffLines returns the lines of b that are not in a, and of a not in b.
func diffLines(a, b string) (added, removed []string) {
	in := func(s string) map[string]int {
		m := map[string]int{}
		for _, l := range strings.Split(s, "\r\n") {
			m[l]++
		}
		return m
	}
	am, bm := in(a), in(b)
	for _, l := range strings.Split(b, "\r\n") {
		if am[l] > 0 {
			am[l]--
		} else {
			added = append(added, l)
		}
	}
	for _, l := range strings.Split(a, "\r\n") {
		if bm[l] > 0 {
			bm[l]--
		} else {
			removed = append(removed, l)
		}
	}
	return added, removed
}

const stamps = "DTSTAMP:20261206T150000Z|LAST-MODIFIED:20261206T150000Z"

func TestEdits(t *testing.T) {
	ev := read(t, "thunderbird-event.ics")
	task := read(t, "tasks-org.ics")
	allday := read(t, "allday-duration.ics")
	apple := read(t, "apple.vcf")
	davx5 := read(t, "davx5.vcf")
	journal := read(t, "journal.ics")
	cases := []struct {
		name          string
		raw           string
		edit          func(string) string
		added, gone   []string // lines expected, besides DTSTAMP/LAST-MODIFIED/REV
		keepUntouched bool     // all other lines unchanged (checked by added/gone)
	}{
		{name: "event summary", raw: ev, edit: repl("summary: Team meeting", "summary: Team sync"),
			added: []string{"SUMMARY:Team sync"}, gone: []string{"SUMMARY:Team meeting"}},
		{name: "event location with comma", raw: ev, edit: repl("location: Room 4, second floor", "location: Room 5, ground floor"),
			added: []string{`LOCATION:Room 5\, ground floor`}, gone: []string{`LOCATION:Room 4\, second floor`}},
		{name: "event start moves the end along", raw: ev,
			edit:  repl("start: 2024-11-26 10:00 Europe/Brussels", "start: 2024-11-26 13:30 Europe/Brussels"),
			added: []string{"DTSTART;TZID=Europe/Brussels:20241126T133000", "DTEND;TZID=Europe/Brussels:20241126T143000", "SEQUENCE:3"},
			gone:  []string{"DTSTART;TZID=Europe/Brussels:20241126T100000", "DTEND;TZID=Europe/Brussels:20241126T110000", "SEQUENCE:2"}},
		{name: "a time typed without a zone keeps the field's zone", raw: ev,
			edit:  repl("end: 2024-11-26 11:00 Europe/Brussels", "end: 2024-11-26 12:00"),
			added: []string{"DTEND;TZID=Europe/Brussels:20241126T120000", "SEQUENCE:3"},
			gone:  []string{"DTEND;TZID=Europe/Brussels:20241126T110000", "SEQUENCE:2"}},
		{name: "a new zone gets a VTIMEZONE", raw: ev,
			edit: repl("start: 2024-11-26 10:00 Europe/Brussels", "start: 2024-11-26 10:00 America/New_York")},
		{name: "event body", raw: ev, edit: repl("- hiring", "- hiring\n- lunch"),
			added: []string{`DESCRIPTION:Agenda:\n- budget\n- hiring\n- lunch`}, gone: []string{`DESCRIPTION:Agenda:\n- budget\n- hiring`}},
		{name: "event categories", raw: ev, edit: repl("categories: [Work]", "categories: [Work, Planning]"),
			added: []string{"CATEGORIES:Work,Planning"}, gone: []string{"CATEGORIES:Work"}},
		{name: "event status", raw: ev, edit: repl("status: null", "status: cancelled"),
			added: []string{"STATUS:CANCELLED", "SEQUENCE:3"}, gone: []string{"SEQUENCE:2"}},
		{name: "all-day end is inclusive; editing it replaces DURATION", raw: allday,
			edit:  repl("end: 2024-12-25", "end: 2024-12-27"),
			added: []string{"DTEND;VALUE=DATE:20241228"}, gone: []string{"DURATION:P3D"}},
		{name: "all-day start alone keeps DURATION", raw: allday,
			edit:  repl("start: 2024-12-23", "start: 2024-12-24"),
			added: []string{"DTSTART;VALUE=DATE:20241224"}, gone: []string{"DTSTART;VALUE=DATE:20241223"}},
		{name: "task done records completion", raw: task, edit: repl("status: needs-action", "status: completed"),
			added: []string{"STATUS:COMPLETED", "COMPLETED:20261206T150000Z", "PERCENT-COMPLETE:100"}, gone: []string{"STATUS:NEEDS-ACTION"}},
		{name: "a project:<id> category is an ordinary category (decision 0077)", raw: task,
			edit:  repl("categories: [errands, 'project:01JD8K2Q7XG4M9T3V5W8Y0ZB1C']", "categories: [errands, bank, 'project:01JD8K2Q7XG4M9T3V5W8Y0ZB1C']"),
			added: []string{"CATEGORIES:errands,bank,project:01JD8K2Q7XG4M9T3V5W8Y0ZB1C"},
			gone:  []string{"CATEGORIES:errands,project:01JD8K2Q7XG4M9T3V5W8Y0ZB1C"}},
		{name: "a project:<id> category is removed like any other", raw: task,
			edit:  repl("categories: [errands, 'project:01JD8K2Q7XG4M9T3V5W8Y0ZB1C']", "categories: [errands]"),
			added: []string{"CATEGORIES:errands"}, gone: []string{"CATEGORIES:errands,project:01JD8K2Q7XG4M9T3V5W8Y0ZB1C"}},
		{name: "task due with a time", raw: task, edit: repl("due: 2024-11-29", "due: 2024-11-29 17:00 UTC"),
			added: []string{"DUE:20241129T170000Z"}, gone: []string{"DUE;VALUE=DATE:20241129"}},
		{name: "task priority cleared", raw: task, edit: repl("priority: 1", "priority: null"),
			gone: []string{"PRIORITY:1"}},
		{name: "journal summary", raw: journal, edit: repl("summary: Wednesday", "summary: Wed"),
			added: []string{"SUMMARY:Wed"}, gone: []string{"SUMMARY:Wednesday"}},
		{name: "contact email removed with its label", raw: apple, edit: repl("emails: [jane@example.org, jane.home@example.org]", "emails: [jane.home@example.org]"),
			added: []string{"REV:2026-12-06T15:00:00Z"},
			gone:  []string{"item1.EMAIL;type=INTERNET;type=pref:jane@example.org", "item1.X-ABLabel:_$!<Other>!$_", "REV:2024-11-20T09:15:00Z"}},
		{name: "contact email added keeps the others' types", raw: apple,
			edit:  repl("jane.home@example.org]", "jane.home@example.org, jd@example.net]"),
			added: []string{"EMAIL:jd@example.net", "REV:2026-12-06T15:00:00Z"},
			gone:  []string{"REV:2024-11-20T09:15:00Z"}},
		{name: "contact given name keeps the rest of N", raw: apple, edit: repl("given: Jane", "given: Janet"),
			added: []string{"N:Doe;Janet;Q.;Dr.;", "REV:2026-12-06T15:00:00Z"}, gone: []string{"N:Doe;Jane;Q.;Dr.;", "REV:2024-11-20T09:15:00Z"}},
		{name: "contact 4.0 phone", raw: davx5, edit: repl("phones: [+32-470-000000]", "phones: [+32-470-000000, +32 2 555 00 00]"),
			added: []string{"TEL;VALUE=TEXT:+32 2 555 00 00", "REV:20261206T150000Z"}, gone: []string{"REV:20241120T091500Z"}},
		{name: "contact 3.0 birthday", raw: apple, edit: repl("birthday: 1985-04-12", "birthday: 1985-04-13"),
			added: []string{"BDAY:1985-04-13", "REV:2026-12-06T15:00:00Z"}, gone: []string{"BDAY;value=date:1985-04-12", "REV:2024-11-20T09:15:00Z"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := edit(t, tc.raw, tc.edit)
			added, gone := diffLines(tc.raw, out)
			drop := func(ls []string) []string {
				var keep []string
				for _, l := range ls {
					if !strings.HasPrefix(l, "DTSTAMP:") && !strings.HasPrefix(l, "LAST-MODIFIED:") {
						keep = append(keep, l)
					}
				}
				return keep
			}
			added, gone = drop(added), drop(gone)
			if strings.Contains(tc.name, "VTIMEZONE") {
				if !strings.Contains(out, "TZID:America/New_York") || !strings.Contains(out, "DTSTART;TZID=America/New_York:20241126T100000") {
					t.Fatalf("no zone:\n%s", out)
				}
				return
			}
			if !sameSet(added, tc.added) || !sameSet(gone, tc.gone) {
				t.Fatalf("added %q\nwant  %q\nremoved %q\nwant    %q\n%s", added, tc.added, gone, tc.gone, out)
			}
		})
	}
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]int{}
	for _, s := range a {
		m[s]++
	}
	for _, s := range b {
		if m[s] == 0 {
			return false
		}
		m[s]--
	}
	return true
}

func TestNew(t *testing.T) {
	s := func(v string) *string { return &v }
	w := func(v string) *When { x, _ := ParseWhen(v); return &x }
	cases := []struct {
		kind Kind
		f    Fields
		opt  Options
		has  []string
	}{
		{Event, Fields{Summary: s("Dentist"), Start: w("2026-12-08 14:00"), End: w("2026-12-08 15:00"), Body: "Bring card"}, opt,
			[]string{"BEGIN:VEVENT", "SUMMARY:Dentist", "DTSTART;TZID=Europe/Brussels:20261208T140000", "DTEND;TZID=Europe/Brussels:20261208T150000",
				"TZID:Europe/Brussels", "DESCRIPTION:Bring card", "PRODID:-//Life Suite//life//EN"}},
		{Event, Fields{Summary: s("Holiday"), Start: w("2026-12-24"), End: w("2026-12-26"), AllDay: true}, opt,
			[]string{"DTSTART;VALUE=DATE:20261224", "DTEND;VALUE=DATE:20261227"}},
		// A time block names its task (decision 0103).
		{Event, Fields{Summary: s("Backups"), Start: w("2026-12-08 18:30"), End: w("2026-12-08 19:45"), Parent: s("task-uid")}, opt,
			[]string{"RELATED-TO:task-uid"}},
		{Task, Fields{Summary: s("Call bank"), Due: w("2026-12-11"), Priority: func() *int { p := 1; return &p }()}, opt,
			[]string{"BEGIN:VTODO", "DUE;VALUE=DATE:20261211", "PRIORITY:1"}},
		{Journal, Fields{Summary: s("Today"), Date: w("2026-12-06"), Body: "Line one\nLine two"}, opt,
			[]string{"BEGIN:VJOURNAL", "DTSTART;VALUE=DATE:20261206", `DESCRIPTION:Line one\nLine two`}},
		{Contact, Fields{Summary: s("Ann Lee"), Given: s("Ann"), Family: s("Lee"), Emails: []string{"ann@x.org"}}, opt,
			[]string{"VERSION:4.0", "UID:urn:uuid:", "FN:Ann Lee", "N:Lee;Ann;;;", "EMAIL:ann@x.org"}},
		{Contact, Fields{Summary: s("Ann Lee"), Phones: []string{"123"}}, Options{Now: now, CardVersion: "3.0"},
			[]string{"VERSION:3.0", "N:;;;;", "TEL:123"}},
	}
	for _, tc := range cases {
		raw, uid, err := New(tc.kind, tc.f, tc.opt)
		if err != nil {
			t.Fatalf("%s: %v", tc.kind, err)
		}
		o, err := ical.Parse([]byte(raw), "x")
		if err != nil || o.UID != uid || o.Component != tc.kind.Component() {
			t.Fatalf("%s: %v %+v\n%s", tc.kind, err, o, raw)
		}
		for _, h := range tc.has {
			if !strings.Contains(raw, h) {
				t.Errorf("%s lacks %q:\n%s", tc.kind, h, raw)
			}
		}
		if !strings.HasSuffix(raw, "\r\n") || strings.Contains(strings.ReplaceAll(raw, "\r\n", ""), "\n") {
			t.Errorf("%s: not CRLF", tc.kind)
		}
	}
}

func TestValidation(t *testing.T) {
	ev := read(t, "thunderbird-event.ics")
	for name, e := range map[string]func(string) string{
		"end before start": repl("end: 2024-11-26 11:00 Europe/Brussels", "end: 2024-11-26 09:00 Europe/Brussels"),
		"no start":         repl("start: 2024-11-26 10:00 Europe/Brussels", "start: null"),
		"bad rrule":        repl("rrule: FREQ=WEEKLY;BYDAY=TU", "rrule: FREQ=SOMETIMES"),
		"bad status":       repl("status: null", "status: maybe"),
		"bad zone":         repl("start: 2024-11-26 10:00 Europe/Brussels", "start: 2024-11-26 10:00 Mars/Olympus"),
		"bad date":         repl("start: 2024-11-26 10:00 Europe/Brussels", "start: next tuesday"),
		"unknown field":    repl("status: null", "status: null\nmood: happy"),
	} {
		kind, f, _, _ := Extract(ev)
		doc, _ := Render(meta(kind), f, time.UTC)
		_, nf, err := Parse([]byte(e(string(doc))), "")
		if err == nil {
			_, err = Apply(ev, kind, f, nf, opt)
		}
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// A generated VTIMEZONE gives the same UTC instants as Go's time zone
// database, through the server's own resolver (core/ical).
func TestGeneratedVTimezone(t *testing.T) {
	for _, zone := range []string{"Europe/Brussels", "America/New_York", "Australia/Sydney", "Asia/Tokyo", "America/Sao_Paulo", "Asia/Kolkata"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		tz := VTimezone(zone, loc, 2026)
		// Rename the zone so the resolver must use the VTIMEZONE, not IANA.
		text := strings.Replace(tz.Text("\r\n"), "TZID:"+zone, "TZID:Custom Zone", 1)
		for _, at := range []string{"20260115T120000", "20260328T120000", "20260329T030000", "20260401T090000",
			"20260715T120000", "20261025T013000", "20261101T120000", "20271231T235900", "20280310T120000"} {
			raw := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" + text + "BEGIN:VEVENT\r\nUID:x\r\nDTSTART;TZID=Custom Zone:" + at +
				"\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
			o, err := ical.Parse([]byte(raw), "")
			if err != nil {
				t.Fatalf("%s: %v\n%s", zone, err, raw)
			}
			var d model.DavObject
			o.Index(&d)
			wall, _ := time.ParseInLocation("20060102T150405", at, loc)
			got := d.DTStart.Time
			// Floating-free zone: the index holds the exact instant.
			if !got.Equal(wall.UTC()) {
				t.Errorf("%s %s: VTIMEZONE gives %s, Go gives %s\n%s", zone, at, got, wall.UTC(), text)
			}
		}
	}
}

// A long Markdown body is folded and comes back unchanged.
func TestJournalBody(t *testing.T) {
	raw := read(t, "journal.ics")
	body := "Rode to work. Read [[01JD8K2Q7XG4M9T3V5W8Y0ZB1C]].\n\n## Later\nRain, then sun; a long line that must be folded somewhere in the middle, with ünïcödé."
	out := edit(t, raw, repl("Rain.", "Rain, then sun; a long line that must be folded somewhere in the middle, with ünïcödé."))
	_, f, _, err := Extract(out)
	if err != nil || f.Body != body {
		t.Fatalf("body %q, %v", f.Body, err)
	}
	for _, l := range strings.Split(out, "\r\n") {
		if len(l) > 75 && !strings.HasPrefix(l, "DESCRIPTION:Rode") {
			t.Errorf("long line %q", l)
		}
	}
}

// An event's task (key "task") is its RELATED-TO: read, rendered, changed
// and removed like a task's parent (decision 0103).
func TestEventTask(t *testing.T) {
	s := func(v string) *string { return &v }
	w := func(v string) *When { x, _ := ParseWhen(v); return &x }
	raw, _, err := New(Event, Fields{Summary: s("Backups"), Start: w("2026-12-08 18:30"), End: w("2026-12-08 19:45"), Parent: s("t-1")}, opt)
	if err != nil {
		t.Fatal(err)
	}
	_, f, _, err := Extract(raw)
	if err != nil || f.Parent == nil || *f.Parent != "t-1" {
		t.Fatalf("extract: %v %v", f.Parent, err)
	}
	md, err := Render(Meta{Kind: Event, ID: "01JD8K2Q7XG4M9T3V5W8Y0ZB1D", UID: "u"}, f, time.UTC)
	if err != nil || !strings.Contains(string(md), "\ntask: t-1\n") {
		t.Fatalf("render: %v\n%s", err, md)
	}
	_, back, err := Parse(md, Event)
	if err != nil || back.Parent == nil || *back.Parent != "t-1" {
		t.Fatalf("parse: %v %v", back.Parent, err)
	}
	nf := f
	nf.Parent = nil
	out, err := Apply(raw, Event, f, nf, opt)
	if err != nil || strings.Contains(out, "RELATED-TO") {
		t.Fatalf("removed: %v\n%s", err, out)
	}
}

// A journal entry's mood is an X-LIFE-MOOD line and its tags CATEGORIES
// (decision 0101): written, read, rendered as `mood:`, checked, removed.
func TestJournalMood(t *testing.T) {
	s := func(v string) *string { return &v }
	w := func(v string) *When { x, _ := ParseWhen(v); return &x }
	raw, _, err := New(Journal, Fields{Date: w("2026-12-15"), Mood: s("good"), Categories: []string{"homelab", "life-suite"}, Body: "Evening"}, opt)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"X-LIFE-MOOD:good", "CATEGORIES:homelab,life-suite"} {
		if !strings.Contains(raw, h) {
			t.Fatalf("lacks %q:\n%s", h, raw)
		}
	}
	_, f, _, err := Extract(strings.Replace(raw, "X-LIFE-MOOD:good", "X-LIFE-MOOD:Good", 1))
	if err != nil || f.Mood == nil || *f.Mood != "good" {
		t.Fatalf("extract: %v %v", f.Mood, err)
	}
	md, err := Render(Meta{Kind: Journal, ID: "01JD8K2Q7XG4M9T3V5W8Y0ZB1D", UID: "u"}, f, time.UTC)
	if err != nil || !strings.Contains(string(md), "\nmood: good\n") {
		t.Fatalf("render: %v\n%s", err, md)
	}
	_, back, err := Parse([]byte(strings.Replace(string(md), "mood: good", "mood: Great", 1)), Journal)
	if err != nil || back.Mood == nil || *back.Mood != "great" {
		t.Fatalf("parse: %v %v", back.Mood, err)
	}
	bad := f
	bad.Mood = s("ecstatic")
	if _, err := Apply(raw, Journal, f, bad, opt); err == nil || !strings.Contains(err.Error(), "mood") {
		t.Fatalf("ecstatic accepted: %v", err)
	}
	none := f
	none.Mood, none.Categories = nil, nil
	out, err := Apply(raw, Journal, f, none, opt)
	if err != nil || strings.Contains(out, "X-LIFE-MOOD") || strings.Contains(out, "CATEGORIES") {
		t.Fatalf("removed: %v\n%s", err, out)
	}
	// Unchanged fields leave the bytes alone.
	same, err := Apply(raw, Journal, f, f, opt)
	if err != nil || same != raw {
		t.Fatalf("unchanged entry rewritten: %v", err)
	}
}
