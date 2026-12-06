package ical

import (
	"errors"
	"testing"
	"time"
)

func rng(start, end string) *TimeRange {
	r := &TimeRange{}
	if start != "" {
		r.Start = utc(start)
	}
	if end != "" {
		r.End = utc(end)
	}
	return r
}

// inRange runs a calendar-query with one time-range on the main component.
func inRange(t *testing.T, raw []byte, comp string, r *TimeRange) bool {
	t.Helper()
	o, err := Parse(raw, "")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	ok, err := o.MatchCalendar(CompFilter{Name: "VCALENDAR", Comps: []CompFilter{{Name: comp, TimeRange: r}}}, time.UTC)
	if err != nil {
		t.Fatalf("Match: %v", err)
	}
	return ok
}

func vtodo(lines ...string) []string {
	return append(append([]string{"BEGIN:VTODO", "UID:t1"}, lines...), "END:VTODO")
}

// TestTimeRangeRFC4791 follows the tables of RFC 4791 §9.9, with the range
// [10:00, 12:00) on 2024-01-01 unless a case says otherwise.
func TestTimeRangeRFC4791(t *testing.T) {
	r := rng("2024-01-01T10:00Z", "2024-01-01T12:00Z")
	tests := []struct {
		name  string
		raw   []byte
		comp  string
		r     *TimeRange
		match bool
	}{
		// VEVENT with DTEND.
		{"event inside", cal(vevent("DTSTART:20240101T103000Z", "DTEND:20240101T110000Z")...), "VEVENT", r, true},
		{"event ending at range start", cal(vevent("DTSTART:20240101T090000Z", "DTEND:20240101T100000Z")...), "VEVENT", r, false},
		{"event starting at range end", cal(vevent("DTSTART:20240101T120000Z", "DTEND:20240101T130000Z")...), "VEVENT", r, false},
		{"event covering range", cal(vevent("DTSTART:20240101T080000Z", "DTEND:20240101T140000Z")...), "VEVENT", r, true},
		// VEVENT with DURATION.
		{"duration overlapping", cal(vevent("DTSTART:20240101T093000Z", "DURATION:PT1H")...), "VEVENT", r, true},
		{"duration ending at start", cal(vevent("DTSTART:20240101T090000Z", "DURATION:PT1H")...), "VEVENT", r, false},
		{"zero duration at range start", cal(vevent("DTSTART:20240101T100000Z", "DURATION:PT0S")...), "VEVENT", r, true},
		{"zero duration at range end", cal(vevent("DTSTART:20240101T120000Z", "DURATION:PT0S")...), "VEVENT", r, false},
		// VEVENT without end.
		{"instant at range start", cal(vevent("DTSTART:20240101T100000Z")...), "VEVENT", r, true},
		{"instant before range", cal(vevent("DTSTART:20240101T095959Z")...), "VEVENT", r, false},
		{"all-day without end covers its day", cal(vevent("DTSTART;VALUE=DATE:20240101")...), "VEVENT", r, true},
		{"all-day the day before", cal(vevent("DTSTART;VALUE=DATE:20231231")...), "VEVENT", r, false},
		{"no DTSTART never matches", cal(vevent("SUMMARY:x")...), "VEVENT", r, false},
		// Open ranges.
		{"open end", cal(vevent("DTSTART:20300101T100000Z")...), "VEVENT", rng("2024-01-01T10:00Z", ""), true},
		{"open start", cal(vevent("DTSTART:20000101T100000Z")...), "VEVENT", rng("", "2024-01-01T10:00Z"), true},
		// Recurrence: the third occurrence falls in the range.
		{"recurring hit", cal(vevent("DTSTART:20231230T103000Z", "DURATION:PT30M", "RRULE:FREQ=DAILY")...), "VEVENT", r, true},
		{"recurring excluded", cal(vevent("DTSTART:20231230T103000Z", "DURATION:PT30M", "RRULE:FREQ=DAILY",
			"EXDATE:20240101T103000Z")...), "VEVENT", r, false},
		{"recurring ended", cal(vevent("DTSTART:20231230T103000Z", "RRULE:FREQ=DAILY;COUNT=2")...), "VEVENT", r, false},
		{"override moved into range", cal(append(vevent("DTSTART:20231201T080000Z", "RRULE:FREQ=WEEKLY;COUNT=2"),
			"BEGIN:VEVENT", "UID:u1", "RECURRENCE-ID:20231208T080000Z", "DTSTART:20240101T110000Z", "END:VEVENT")...), "VEVENT", r, true},
		{"override moved out of range", cal(append(vevent("DTSTART:20240101T110000Z", "RRULE:FREQ=DAILY;COUNT=1"),
			"BEGIN:VEVENT", "UID:u1", "RECURRENCE-ID:20240101T110000Z", "DTSTART:20240105T110000Z", "END:VEVENT")...), "VEVENT", r, false},
		// VTODO, one row of the table each.
		{"todo start+duration", cal(vtodo("DTSTART:20240101T090000Z", "DURATION:PT1H")...), "VTODO", r, true},
		{"todo start+duration before", cal(vtodo("DTSTART:20240101T080000Z", "DURATION:PT1H")...), "VTODO", r, false},
		{"todo start+due", cal(vtodo("DTSTART:20240101T080000Z", "DUE:20240101T103000Z")...), "VTODO", r, true},
		{"todo start+due, due at range start", cal(vtodo("DTSTART:20240101T080000Z", "DUE:20240101T100000Z")...), "VTODO", r, false},
		{"todo start only", cal(vtodo("DTSTART:20240101T110000Z")...), "VTODO", r, true},
		{"todo start only at end", cal(vtodo("DTSTART:20240101T120000Z")...), "VTODO", r, false},
		{"todo due only at end", cal(vtodo("DUE:20240101T120000Z")...), "VTODO", r, true},
		{"todo due only at start", cal(vtodo("DUE:20240101T100000Z")...), "VTODO", r, false},
		{"todo completed+created spanning", cal(vtodo("CREATED:20231201T000000Z", "COMPLETED:20240201T000000Z")...), "VTODO", r, true},
		{"todo completed only, inside", cal(vtodo("COMPLETED:20240101T110000Z")...), "VTODO", r, true},
		{"todo completed only, before", cal(vtodo("COMPLETED:20231231T110000Z")...), "VTODO", r, false},
		{"todo created only, before range end", cal(vtodo("CREATED:20200101T000000Z")...), "VTODO", r, true},
		{"todo created only, after range", cal(vtodo("CREATED:20250101T000000Z")...), "VTODO", r, false},
		{"todo without dates always", cal(vtodo("SUMMARY:x")...), "VTODO", r, true},
		// VJOURNAL.
		{"journal date-time", cal("BEGIN:VJOURNAL", "UID:j", "DTSTART:20240101T100000Z", "END:VJOURNAL"), "VJOURNAL", r, true},
		{"journal date", cal("BEGIN:VJOURNAL", "UID:j", "DTSTART;VALUE=DATE:20240101", "END:VJOURNAL"), "VJOURNAL", r, true},
		{"journal without DTSTART", cal("BEGIN:VJOURNAL", "UID:j", "END:VJOURNAL"), "VJOURNAL", r, false},
		// Wrong component.
		{"event asked as todo", cal(vevent("DTSTART:20240101T103000Z")...), "VTODO", r, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := inRange(t, tt.raw, tt.comp, tt.r); got != tt.match {
				t.Errorf("match = %v, want %v", got, tt.match)
			}
		})
	}
}

func TestMatchFilters(t *testing.T) {
	raw := cal(append(vevent("DTSTART:20240101T100000Z", "SUMMARY:Team Meeting", "CATEGORIES:work,project:01H",
		"ATTENDEE;PARTSTAT=ACCEPTED:mailto:a@example.com"),
		"BEGIN:VEVENT", "UID:u1", "RECURRENCE-ID:20240108T100000Z", "DTSTART:20240108T100000Z", "END:VEVENT")...)
	o, err := Parse(raw, "")
	if err != nil {
		t.Fatal(err)
	}
	ev := func(f CompFilter) CompFilter { return CompFilter{Name: "VCALENDAR", Comps: []CompFilter{f}} }
	tests := []struct {
		name  string
		f     CompFilter
		match bool
	}{
		{"component exists", ev(CompFilter{Name: "VEVENT"}), true},
		{"component missing", ev(CompFilter{Name: "VTODO"}), false},
		{"component not defined", ev(CompFilter{Name: "VTODO", IsNotDefined: true}), true},
		{"event is defined", ev(CompFilter{Name: "VEVENT", IsNotDefined: true}), false},
		{"summary contains, ascii casemap", ev(CompFilter{Name: "VEVENT", Props: []PropFilter{{Name: "SUMMARY", TextMatch: &TextMatch{Text: "meeting"}}}}), true},
		{"summary octet is case-sensitive", ev(CompFilter{Name: "VEVENT", Props: []PropFilter{{Name: "SUMMARY",
			TextMatch: &TextMatch{Text: "meeting", Collation: CollationOctet}}}}), false},
		{"negated text match", ev(CompFilter{Name: "VEVENT", Props: []PropFilter{{Name: "SUMMARY", TextMatch: &TextMatch{Text: "lunch", Negate: true}}}}), true},
		{"negated text match on present text", ev(CompFilter{Name: "VEVENT", Props: []PropFilter{{Name: "SUMMARY", TextMatch: &TextMatch{Text: "meeting", Negate: true}}}}), false},
		{"categories contain a project", ev(CompFilter{Name: "VEVENT", Props: []PropFilter{{Name: "CATEGORIES", TextMatch: &TextMatch{Text: "project:01H"}}}}), true},
		{"property not defined", ev(CompFilter{Name: "VEVENT", Props: []PropFilter{{Name: "LOCATION", IsNotDefined: true}}}), true},
		{"param match", ev(CompFilter{Name: "VEVENT", Props: []PropFilter{{Name: "ATTENDEE",
			Params: []ParamFilter{{Name: "PARTSTAT", TextMatch: &TextMatch{Text: "ACCEPTED"}}}}}}), true},
		{"param not defined", ev(CompFilter{Name: "VEVENT", Props: []PropFilter{{Name: "ATTENDEE",
			Params: []ParamFilter{{Name: "ROLE", IsNotDefined: true}}}}}), true},
		{"prop time-range", ev(CompFilter{Name: "VEVENT", Props: []PropFilter{{Name: "DTSTART", TimeRange: rng("2024-01-01T00:00Z", "2024-01-02T00:00Z")}}}), true},
		{"no alarm", ev(CompFilter{Name: "VEVENT", Comps: []CompFilter{{Name: "VALARM"}}}), false},
		{"top filter must be VCALENDAR", CompFilter{Name: "VEVENT"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := o.MatchCalendar(tt.f, time.UTC)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.match {
				t.Errorf("match = %v, want %v", got, tt.match)
			}
		})
	}
	_, err = o.MatchCalendar(ev(CompFilter{Name: "VEVENT", Props: []PropFilter{{Name: "SUMMARY",
		TextMatch: &TextMatch{Text: "x", Collation: "i;klingon"}}}}), time.UTC)
	var ec ErrCollation
	if !errors.As(err, &ec) {
		t.Errorf("unknown collation: err = %v", err)
	}
}

func TestFloatingRangeUsesLocation(t *testing.T) {
	// 09:00 floating is 14:00Z in New York: outside [10:00, 12:00)Z in UTC,
	// inside [13:00, 15:00)Z when read in New York.
	o, err := Parse(cal(vevent("DTSTART:20240101T090000")...), "")
	if err != nil {
		t.Fatal(err)
	}
	ny, _ := time.LoadLocation("America/New_York")
	f := CompFilter{Name: "VCALENDAR", Comps: []CompFilter{{Name: "VEVENT", TimeRange: rng("2024-01-01T13:00Z", "2024-01-01T15:00Z")}}}
	if ok, _ := o.MatchCalendar(f, time.UTC); ok {
		t.Error("matched in UTC")
	}
	if ok, _ := o.MatchCalendar(f, ny); !ok {
		t.Error("no match in New York")
	}
}
