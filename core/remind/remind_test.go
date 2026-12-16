package remind

import (
	"strings"
	"testing"
	"time"

	"life/core/ical"
	"life/core/model"
)

var brussels, _ = time.LoadLocation("Europe/Brussels")

func bx(y, mo, d, h, mi int) time.Time { return time.Date(y, time.Month(mo), d, h, mi, 0, 0, brussels) }

var all = Options{Events: true, Tasks: true, Memos: true, Overdue: true, DayTime: 9 * 60, Loc: brussels}

// cal wraps component lines in a VCALENDAR and parses it.
func cal(t *testing.T, lines ...string) *ical.Object {
	t.Helper()
	raw := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//test//EN\r\n" + strings.Join(lines, "\r\n") + "\r\nEND:VCALENDAR\r\n"
	o, err := ical.Parse([]byte(raw), "")
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func valarm(trigger string, extra ...string) string {
	return strings.Join(append([]string{"BEGIN:VALARM", "TRIGGER" + trigger}, append(extra, "END:VALARM")...), "\r\n")
}

func event(body ...string) []string {
	return append(append([]string{"BEGIN:VEVENT", "UID:e1", "DTSTAMP:20261201T000000Z", "SUMMARY:Dentist"}, body...), "END:VEVENT")
}

func todo(body ...string) []string {
	return append(append([]string{"BEGIN:VTODO", "UID:t1", "DTSTAMP:20261201T000000Z", "SUMMARY:Pay rent"}, body...), "END:VTODO")
}

type got struct {
	key string
	at  time.Time
}

func check(t *testing.T, name string, rs []Reminder, want []got) {
	t.Helper()
	Sort(rs)
	if len(rs) != len(want) {
		t.Fatalf("%s: %d reminders, want %d: %+v", name, len(rs), len(want), rs)
	}
	for i, w := range want {
		if rs[i].Key != w.key || !rs[i].At.Equal(w.at) {
			t.Errorf("%s: #%d = %s at %v, want %s at %v", name, i, rs[i].Key, rs[i].At.In(brussels), w.key, w.at)
		}
	}
}

func TestEventReminders(t *testing.T) {
	from, to := bx(2026, 12, 16, 0, 0), bx(2026, 12, 17, 0, 0) // one day
	start := bx(2026, 12, 16, 10, 0)
	s := unix(start)
	before15 := Options{Events: true, EventBefore: 15 * time.Minute, DayTime: 9 * 60, Loc: brussels}
	for _, c := range []struct {
		name  string
		lines []string
		opt   Options
		want  []got
	}{
		{"relative to the start", event("DTSTART;TZID=Europe/Brussels:20261216T100000", "DTEND;TZID=Europe/Brussels:20261216T110000",
			valarm(":-PT15M", "ACTION:DISPLAY", "DESCRIPTION:x")), all,
			[]got{{"event:e1:" + s + ":0", bx(2026, 12, 16, 9, 45)}}},
		{"relative to the end", event("DTSTART;TZID=Europe/Brussels:20261216T100000", "DTEND;TZID=Europe/Brussels:20261216T110000",
			valarm(";RELATED=END:-PT5M", "ACTION:AUDIO")), all,
			[]got{{"event:e1:" + s + ":0", bx(2026, 12, 16, 10, 55)}}},
		{"absolute trigger", event("DTSTART;TZID=Europe/Brussels:20261216T100000",
			valarm(";VALUE=DATE-TIME:20261216T070000Z", "ACTION:DISPLAY")), all,
			[]got{{"event:e1:" + s + ":0", bx(2026, 12, 16, 8, 0)}}},
		{"email alarms are not ours", event("DTSTART;TZID=Europe/Brussels:20261216T100000",
			valarm(":-PT15M", "ACTION:EMAIL")), all, nil},
		{"no action counts as display", event("DTSTART;TZID=Europe/Brussels:20261216T100000", valarm(":-PT1H")), all,
			[]got{{"event:e1:" + s + ":0", bx(2026, 12, 16, 9, 0)}}},
		{"two alarms, one a day before (outside)", event("DTSTART;TZID=Europe/Brussels:20261216T100000",
			valarm(":-P1D"), valarm(":-PT10M")), all,
			[]got{{"event:e1:" + s + ":1", bx(2026, 12, 16, 9, 50)}}},
		{"a day before an event tomorrow", event("DTSTART;TZID=Europe/Brussels:20261217T100000", valarm(":-P1D")), all,
			[]got{{"event:e1:" + unix(bx(2026, 12, 17, 10, 0)) + ":0", bx(2026, 12, 16, 10, 0)}}},
		{"the same time twice is one", event("DTSTART;TZID=Europe/Brussels:20261216T100000", valarm(":-PT15M"), valarm(":-PT15M")), all,
			[]got{{"event:e1:" + s + ":0", bx(2026, 12, 16, 9, 45)}}},
		{"an unreadable trigger is skipped", event("DTSTART;TZID=Europe/Brussels:20261216T100000", valarm(":soon"), valarm(":-PT5M")), all,
			[]got{{"event:e1:" + s + ":1", bx(2026, 12, 16, 9, 55)}}},
		{"no alarm, no default", event("DTSTART;TZID=Europe/Brussels:20261216T100000"), all, nil},
		{"no alarm, the default", event("DTSTART;TZID=Europe/Brussels:20261216T100000"), before15,
			[]got{{"event:e1:" + s + ":default", bx(2026, 12, 16, 9, 45)}}},
		{"all-day default at the day's time", event("DTSTART;VALUE=DATE:20261216"), before15,
			[]got{{"event:e1:" + unix(bx(2026, 12, 16, 0, 0)) + ":default", bx(2026, 12, 16, 9, 0)}}},
		{"an alarm wins over the default", event("DTSTART;TZID=Europe/Brussels:20261216T100000", valarm(":-PT30M")), before15,
			[]got{{"event:e1:" + s + ":0", bx(2026, 12, 16, 9, 30)}}},
		{"cancelled", event("DTSTART;TZID=Europe/Brussels:20261216T100000", "STATUS:CANCELLED", valarm(":-PT15M")), all, nil},
		{"events off", event("DTSTART;TZID=Europe/Brussels:20261216T100000", valarm(":-PT15M")), Options{Loc: brussels}, nil},
		{"floating time read locally", event("DTSTART:20261216T100000", valarm(":-PT15M")), all,
			[]got{{"event:e1:" + s + ":0", bx(2026, 12, 16, 9, 45)}}},
		{"daily: today's occurrence only", event("DTSTART;TZID=Europe/Brussels:20261210T100000", "RRULE:FREQ=DAILY",
			valarm(":-PT15M")), all,
			[]got{{"event:e1:" + s + ":0", bx(2026, 12, 16, 9, 45)}}},
		{"a day of DST: calendar days", event("DTSTART;TZID=Europe/Brussels:20270329T100000", valarm(":-P1D")),
			all, nil}, // outside the window; checked below with its own window
	} {
		check(t, c.name, EventReminders(cal(t, c.lines...), "e1", from, to, c.opt), c.want)
	}
	// -P1D before 2027-03-29 10:00 is 2027-03-28 10:00 local, across the change to summer time.
	o := cal(t, event("DTSTART;TZID=Europe/Brussels:20270329T100000", valarm(":-P1D"))...)
	check(t, "DST", EventReminders(o, "e1", bx(2027, 3, 28, 0, 0), bx(2027, 3, 29, 0, 0), all),
		[]got{{"event:e1:" + unix(bx(2027, 3, 29, 10, 0)) + ":0", bx(2027, 3, 28, 10, 0)}})
}

func TestEventReminderFields(t *testing.T) {
	o := cal(t, event("DTSTART;TZID=Europe/Brussels:20261216T100000", "DTEND;TZID=Europe/Brussels:20261216T110000", valarm(":-PT15M"))...)
	rs := EventReminders(o, "e1", bx(2026, 12, 16, 0, 0), bx(2026, 12, 17, 0, 0), all)
	if len(rs) != 1 {
		t.Fatal(rs)
	}
	r := rs[0]
	if r.Kind != Event || r.Title != "Dentist" || r.Ref != "e1" || !r.When.Equal(bx(2026, 12, 16, 10, 0)) ||
		!r.Until.Equal(bx(2026, 12, 16, 11, 0)) || r.AllDay {
		t.Errorf("%+v", r)
	}
}

func TestUntitled(t *testing.T) {
	o := cal(t, "BEGIN:VEVENT", "UID:e2", "DTSTAMP:20261201T000000Z", "DTSTART;TZID=Europe/Brussels:20261216T100000", valarm(":-PT15M"), "END:VEVENT")
	rs := EventReminders(o, "e2", bx(2026, 12, 16, 0, 0), bx(2026, 12, 17, 0, 0), all)
	if len(rs) != 1 || rs[0].Title != "Untitled event" || !rs[0].Untitled {
		t.Errorf("event: %+v", rs)
	}
	o = cal(t, "BEGIN:VTODO", "UID:t2", "DTSTAMP:20261201T000000Z", "DUE;TZID=Europe/Brussels:20261216T170000", "END:VTODO")
	rs = TaskReminders(o, "t2", bx(2026, 12, 16, 0, 0), bx(2026, 12, 17, 0, 0), all)
	if len(rs) != 1 || rs[0].Title != "Untitled task" || !rs[0].Untitled {
		t.Errorf("task: %+v", rs)
	}
	o = cal(t, event("DTSTART;TZID=Europe/Brussels:20261216T100000", valarm(":-PT15M"))...)
	if rs = EventReminders(o, "e1", bx(2026, 12, 16, 0, 0), bx(2026, 12, 17, 0, 0), all); len(rs) != 1 || rs[0].Untitled {
		t.Errorf("titled: %+v", rs)
	}
}

func TestTaskReminders(t *testing.T) {
	from, to := bx(2026, 12, 16, 0, 0), bx(2026, 12, 17, 0, 0)
	due := bx(2026, 12, 16, 17, 0)
	day := bx(2026, 12, 16, 0, 0)
	for _, c := range []struct {
		name  string
		lines []string
		opt   Options
		want  []got
	}{
		{"due time", todo("DUE;TZID=Europe/Brussels:20261216T170000"), all,
			[]got{{"task:t1:" + unix(due) + ":due", due}}},
		{"due day at the day's time", todo("DUE;VALUE=DATE:20261216"), all,
			[]got{{"task:t1:" + unix(day) + ":due", bx(2026, 12, 16, 9, 0)}}},
		{"another day's time", todo("DUE;VALUE=DATE:20261216"), Options{Tasks: true, DayTime: 7*60 + 30, Loc: brussels},
			[]got{{"task:t1:" + unix(day) + ":due", bx(2026, 12, 16, 7, 30)}}},
		{"an alarm before the due time", todo("DUE;TZID=Europe/Brussels:20261216T170000", valarm(";RELATED=END:-PT1H")), all,
			[]got{{"task:t1:" + unix(due) + ":0", bx(2026, 12, 16, 16, 0)}}},
		{"an alarm from the start", todo("DTSTART;TZID=Europe/Brussels:20261216T080000", "DUE;TZID=Europe/Brussels:20261216T170000",
			valarm(":PT1H")), all,
			[]got{{"task:t1:" + unix(due) + ":0", bx(2026, 12, 16, 9, 0)}}},
		{"start alarm without a start", todo("DUE;TZID=Europe/Brussels:20261216T170000", valarm(":PT1H")), all, nil},
		{"completed", todo("DUE;TZID=Europe/Brussels:20261216T170000", "STATUS:COMPLETED"), all, nil},
		{"completed time only", todo("DUE;TZID=Europe/Brussels:20261216T170000", "COMPLETED:20261216T080000Z"), all, nil},
		{"cancelled", todo("DUE;TZID=Europe/Brussels:20261216T170000", "STATUS:CANCELLED"), all, nil},
		{"no due date", todo(), all, nil},
		{"due tomorrow", todo("DUE;TZID=Europe/Brussels:20261217T170000"), all, nil},
		{"tasks off", todo("DUE;TZID=Europe/Brussels:20261216T170000"), Options{Overdue: true, Loc: brussels}, nil},
	} {
		check(t, c.name, TaskReminders(cal(t, c.lines...), "t1", from, to, c.opt), c.want)
	}
}

func memo(id, due string) *model.Item {
	return &model.Item{ID: id, Type: model.TypeMemo, Body: "Call the plumber\nabout the boiler", Meta: &model.MemoMeta{Due: model.Date(due)}}
}

func TestMemoReminder(t *testing.T) {
	from, to := bx(2026, 12, 16, 0, 0), bx(2026, 12, 17, 0, 0)
	archived := memo("m1", "2026-12-16")
	archived.Archived = true
	for _, c := range []struct {
		name string
		it   *model.Item
		opt  Options
		want []got
	}{
		{"due today", memo("m1", "2026-12-16"), all, []got{{"memo:m1:2026-12-16", bx(2026, 12, 16, 9, 0)}}},
		{"due tomorrow", memo("m1", "2026-12-17"), all, nil},
		{"no due date", memo("m1", ""), all, nil},
		{"archived", archived, all, nil},
		{"a note", &model.Item{ID: "n1", Type: model.TypeNote, Meta: &model.NoteMeta{}}, all, nil},
		{"memos off", memo("m1", "2026-12-16"), Options{Loc: brussels}, nil},
	} {
		var rs []Reminder
		if r, ok := MemoReminder(c.it, from, to, c.opt); ok {
			rs = append(rs, r)
		}
		check(t, c.name, rs, c.want)
	}
	r, _ := MemoReminder(memo("m1", "2026-12-16"), from, to, all)
	if r.Title != "Call the plumber" || r.Ref != "m1" || !r.AllDay || r.Kind != Memo {
		t.Errorf("%+v", r)
	}
}

func TestOverdueReminders(t *testing.T) {
	due := []time.Time{
		bx(2026, 12, 14, 0, 0),  // a day, two days before
		bx(2026, 12, 15, 18, 0), // yesterday evening
		bx(2026, 12, 16, 0, 0),  // today: not yet past due
		bx(2026, 12, 16, 8, 0),  // this morning: not at the start of the day
	}
	rs := OverdueReminders(due, bx(2026, 12, 16, 0, 0), bx(2026, 12, 18, 0, 0), all)
	check(t, "two days", rs, []got{{"overdue:2026-12-16", bx(2026, 12, 16, 9, 0)}, {"overdue:2026-12-17", bx(2026, 12, 17, 9, 0)}})
	if rs[0].Count != 2 || rs[0].Title != "2 things past due" || rs[1].Count != 4 || !rs[0].Until.Equal(bx(2026, 12, 17, 0, 0)) {
		t.Errorf("%+v", rs)
	}
	check(t, "window after the day's time", OverdueReminders(due, bx(2026, 12, 16, 10, 0), bx(2026, 12, 17, 0, 0), all), nil)
	check(t, "nothing past due", OverdueReminders(due[2:], bx(2026, 12, 16, 0, 0), bx(2026, 12, 17, 0, 0), all), nil)
	check(t, "off", OverdueReminders(due, bx(2026, 12, 16, 0, 0), bx(2026, 12, 17, 0, 0), Options{Loc: brussels}), nil)
	if one := OverdueReminders(due[:1], bx(2026, 12, 16, 0, 0), bx(2026, 12, 17, 0, 0), all); one[0].Title != "1 thing past due" {
		t.Errorf("%+v", one)
	}
}
