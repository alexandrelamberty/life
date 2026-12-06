package ical

import (
	"reflect"
	"testing"
	"time"

	"life/core/model"
)

func tsp(s string) *model.Timestamp { return ts(utc(s)) }

func TestIndex(t *testing.T) {
	pri := func(n int) *int { return &n }
	str := func(s string) *string { return &s }
	yes, no := true, false
	tests := []struct {
		name string
		raw  []byte
		want model.DavObject
	}{
		{
			name: "single event",
			raw:  cal(vevent("SUMMARY:Lunch\\, Bob", "DTSTART:20240101T120000Z", "DTEND:20240101T130000Z", "CATEGORIES:a,b", "CATEGORIES:a")...),
			want: model.DavObject{UID: "u1", Component: model.CompEvent, Summary: str("Lunch, Bob"), AllDay: &no,
				DTStart: tsp("2024-01-01T12:00Z"), DTEnd: tsp("2024-01-01T13:00Z"), Categories: []string{"a", "b"}},
		},
		{
			name: "unescaped comma in SUMMARY is kept",
			raw:  cal(vevent("SUMMARY:Lunch, Bob", "DTSTART:20240101T120000Z")...),
			want: model.DavObject{UID: "u1", Component: model.CompEvent, Summary: str("Lunch, Bob"), AllDay: &no,
				DTStart: tsp("2024-01-01T12:00Z"), DTEnd: tsp("2024-01-01T12:00Z")},
		},
		{
			name: "all-day is floating: widened by 14 h",
			raw:  cal(vevent("DTSTART;VALUE=DATE:20240101")...),
			want: model.DavObject{UID: "u1", Component: model.CompEvent, AllDay: &yes,
				DTStart: tsp("2023-12-31T10:00Z"), DTEnd: tsp("2024-01-02T14:00Z")},
		},
		{
			name: "counted rule: until is the end of the last occurrence",
			raw:  cal(vevent("DTSTART:20240101T100000Z", "DURATION:PT1H", "RRULE:FREQ=DAILY;COUNT=3")...),
			want: model.DavObject{UID: "u1", Component: model.CompEvent, AllDay: &no, HasRRule: true,
				DTStart: tsp("2024-01-01T10:00Z"), DTEnd: tsp("2024-01-01T11:00Z"), RRuleUntil: tsp("2024-01-03T11:00Z")},
		},
		{
			name: "infinite rule",
			raw:  cal(vevent("DTSTART:20240101T100000Z", "RRULE:FREQ=WEEKLY")...),
			want: model.DavObject{UID: "u1", Component: model.CompEvent, AllDay: &no, HasRRule: true,
				DTStart: tsp("2024-01-01T10:00Z"), DTEnd: tsp("2024-01-01T10:00Z")},
		},
		{
			name: "RDATE only recurs",
			raw:  cal(vevent("DTSTART:20240101T100000Z", "RDATE:20240301T100000Z")...),
			want: model.DavObject{UID: "u1", Component: model.CompEvent, AllDay: &no, HasRRule: true,
				DTStart: tsp("2024-01-01T10:00Z"), DTEnd: tsp("2024-01-01T10:00Z"), RRuleUntil: tsp("2024-03-01T10:00Z")},
		},
		{
			name: "override moved after the rule's end widens dtend",
			raw: cal(append(vevent("DTSTART:20240101T100000Z", "RRULE:FREQ=DAILY;COUNT=2"),
				"BEGIN:VEVENT", "UID:u1", "RECURRENCE-ID:20240102T100000Z", "DTSTART:20240601T100000Z", "END:VEVENT")...),
			want: model.DavObject{UID: "u1", Component: model.CompEvent, AllDay: &no, HasRRule: true,
				DTStart: tsp("2024-01-01T10:00Z"), DTEnd: tsp("2024-06-01T10:00Z"), RRuleUntil: tsp("2024-01-01T10:00Z")},
		},
		{
			name: "task with due, status, priority, completed",
			raw: cal(vtodo("SUMMARY:Pay", "DUE:20240110T170000Z", "STATUS:completed", "PRIORITY:1",
				"COMPLETED:20240109T080000Z", "CATEGORIES:project:01HXYZ")...),
			want: model.DavObject{UID: "t1", Component: model.CompTodo, Summary: str("Pay"), Due: tsp("2024-01-10T17:00Z"),
				Status: str("COMPLETED"), Priority: pri(1), Completed: tsp("2024-01-09T08:00Z"), Categories: []string{"project:01HXYZ"},
				DTStart: tsp("2024-01-10T17:00Z"), DTEnd: tsp("2024-01-10T17:00Z")},
		},
		{
			name: "task with only CREATED is open-ended",
			raw:  cal(vtodo("CREATED:20240101T000000Z")...),
			want: model.DavObject{UID: "t1", Component: model.CompTodo, DTStart: tsp("2024-01-01T00:00Z")},
		},
		{
			name: "task without dates is unbounded",
			raw:  cal(vtodo("SUMMARY:x")...),
			want: model.DavObject{UID: "t1", Component: model.CompTodo, Summary: str("x")},
		},
		{
			name: "contact",
			raw: card("VERSION:3.0", "UID:c1", "FN:Ann Lee", "EMAIL;TYPE=work:ann@example.com", "EMAIL:a@x.org",
				"TEL:+32 2 123", "CATEGORIES:friends,work"),
			want: model.DavObject{UID: "c1", Component: model.CompCard, Summary: str("Ann Lee"),
				Emails: []string{"ann@example.com", "a@x.org"}, Phones: []string{"+32 2 123"}, Categories: []string{"friends", "work"}},
		},
		{
			name: "contact 4.0 with URI values and no FN",
			raw:  card("VERSION:4.0", "UID:c2", "N:Lee;Ann;;;", "TEL;VALUE=uri:tel:+32-2-123", "EMAIL:mailto:ann@example.com"),
			want: model.DavObject{UID: "c2", Component: model.CompCard, Summary: str("Ann Lee"),
				Emails: []string{"ann@example.com"}, Phones: []string{"+32-2-123"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, err := Parse(tt.raw, "")
			if err != nil {
				t.Fatal(err)
			}
			var got model.DavObject
			o.Index(&got)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %+v\nwant %+v", show(got), show(tt.want))
			}
		})
	}
}

// show makes pointer fields readable in failures.
func show(d model.DavObject) map[string]any {
	m := map[string]any{"uid": d.UID, "comp": d.Component, "rrule": d.HasRRule, "cats": d.Categories,
		"emails": d.Emails, "phones": d.Phones}
	put := func(k string, v any, ok bool) {
		if ok {
			m[k] = v
		}
	}
	if d.Summary != nil {
		m["summary"] = *d.Summary
	}
	for k, p := range map[string]*model.Timestamp{"start": d.DTStart, "end": d.DTEnd, "until": d.RRuleUntil,
		"due": d.Due, "completed": d.Completed} {
		if p != nil {
			put(k, p.String(), true)
		}
	}
	if d.AllDay != nil {
		m["allday"] = *d.AllDay
	}
	if d.Status != nil {
		m["status"] = *d.Status
	}
	if d.Priority != nil {
		m["priority"] = *d.Priority
	}
	return m
}

// TestIndexBoundsAreConservative checks the property the coarse SQL filter
// relies on: whenever the exact check matches a range, the index bounds
// overlap it too.
func TestIndexBoundsAreConservative(t *testing.T) {
	objects := [][]byte{
		cal(vevent("DTSTART;VALUE=DATE:20240101")...),
		cal(vevent("DTSTART:20240101T090000", "DURATION:PT2H")...),
		cal(vevent("DTSTART;TZID=Europe/Brussels:20240101T100000", "RRULE:FREQ=DAILY;COUNT=5", "DTEND;TZID=Europe/Brussels:20240101T110000")...),
		cal(append(vevent("DTSTART:20240101T100000Z", "RRULE:FREQ=DAILY;COUNT=2"),
			"BEGIN:VEVENT", "UID:u1", "RECURRENCE-ID:20240102T100000Z", "DTSTART:20240103T200000Z", "END:VEVENT")...),
		cal(vtodo("DTSTART:20240101T100000Z", "DUE:20240102T100000Z")...),
		cal(vtodo("CREATED:20240101T000000Z", "COMPLETED:20240103T000000Z")...),
		cal("BEGIN:VJOURNAL", "UID:j", "DTSTART;VALUE=DATE:20240102", "END:VJOURNAL"),
	}
	zones := []string{"UTC", "Pacific/Kiritimati", "Pacific/Pago_Pago", "Europe/Brussels"}
	base := utc("2023-12-30T00:00Z")
	for i, raw := range objects {
		o, err := Parse(raw, "")
		if err != nil {
			t.Fatal(err)
		}
		var d model.DavObject
		o.Index(&d)
		for _, zn := range zones {
			loc, _ := time.LoadLocation(zn)
			for h := 0; h < 24*8; h += 3 {
				r := TimeRange{Start: base.Add(time.Duration(h) * time.Hour), End: base.Add(time.Duration(h+2) * time.Hour)}
				f := CompFilter{Name: "VCALENDAR", Comps: []CompFilter{{Name: string(o.Component), TimeRange: &r}}}
				exact, _ := o.MatchCalendar(f, loc)
				if exact && !coarse(d, r) {
					t.Errorf("object %d, zone %s, range %v: exact match but coarse filter misses it (%v)", i, zn, r, show(d))
				}
			}
		}
	}
}

// coarse mirrors the SQL filter of core/store.
func coarse(d model.DavObject, r TimeRange) bool {
	if d.DTStart != nil && d.DTStart.After(r.End) {
		return false
	}
	if d.DTEnd == nil || !d.DTEnd.Before(r.Start) {
		return true
	}
	return d.HasRRule && (d.RRuleUntil == nil || !d.RRuleUntil.Before(r.Start))
}
