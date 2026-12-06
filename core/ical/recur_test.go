package ical

import (
	"sort"
	"strings"
	"testing"
	"time"
)

// cal wraps component lines in a VCALENDAR with CRLF line ends.
func cal(lines ...string) []byte {
	all := append([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//life//test//EN"}, lines...)
	all = append(all, "END:VCALENDAR", "")
	return []byte(strings.Join(all, "\r\n"))
}

func vevent(lines ...string) []string {
	return append(append([]string{"BEGIN:VEVENT", "UID:u1", "DTSTAMP:20240101T000000Z"}, lines...), "END:VEVENT")
}

// brussels is a VTIMEZONE under a name no zone database knows, with the EU
// rules, so the VTIMEZONE fallback is what resolves it.
var brussels = []string{
	"BEGIN:VTIMEZONE", "TZID:Custom Brussels",
	"BEGIN:DAYLIGHT", "TZOFFSETFROM:+0100", "TZOFFSETTO:+0200", "DTSTART:19810329T020000",
	"RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU", "END:DAYLIGHT",
	"BEGIN:STANDARD", "TZOFFSETFROM:+0200", "TZOFFSETTO:+0100", "DTSTART:19961027T030000",
	"RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU", "END:STANDARD",
	"END:VTIMEZONE",
}

func utc(s string) time.Time {
	t, err := time.Parse("2006-01-02T15:04Z", s)
	if err != nil {
		panic(err)
	}
	return t
}

// occurrences lists "start/end" in UTC for every instance, sorted.
func occurrences(t *testing.T, raw []byte, until time.Time) []string {
	t.Helper()
	o, err := Parse(raw, "")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	var out []string
	o.Instances(time.UTC, until, func(in Instance) bool {
		s := in.Start.Format("2006-01-02T15:04Z")
		if in.EndKind != EndNone {
			s += "/" + in.End.Format("2006-01-02T15:04Z")
		}
		out = append(out, s)
		return true
	})
	sort.Strings(out)
	return out
}

func TestInstances(t *testing.T) {
	tests := []struct {
		name  string
		raw   []byte
		until string
		want  []string
	}{
		{
			name: "daily across the spring DST change (IANA TZID)",
			raw: cal(vevent("DTSTART;TZID=Europe/Brussels:20240329T090000", "DTEND;TZID=Europe/Brussels:20240329T100000",
				"RRULE:FREQ=DAILY;COUNT=4")...),
			want: []string{"2024-03-29T08:00Z/2024-03-29T09:00Z", "2024-03-30T08:00Z/2024-03-30T09:00Z",
				"2024-03-31T07:00Z/2024-03-31T08:00Z", "2024-04-01T07:00Z/2024-04-01T08:00Z"},
		},
		{
			name: "same rule through a VTIMEZONE only",
			raw: cal(append(brussels, vevent("DTSTART;TZID=Custom Brussels:20240329T090000",
				"DTEND;TZID=Custom Brussels:20240329T100000", "RRULE:FREQ=DAILY;COUNT=4")...)...),
			want: []string{"2024-03-29T08:00Z/2024-03-29T09:00Z", "2024-03-30T08:00Z/2024-03-30T09:00Z",
				"2024-03-31T07:00Z/2024-03-31T08:00Z", "2024-04-01T07:00Z/2024-04-01T08:00Z"},
		},
		{
			name: "Windows zone name without VTIMEZONE",
			raw:  cal(vevent("DTSTART;TZID=W. Europe Standard Time:20240715T090000", "DURATION:PT30M")...),
			want: []string{"2024-07-15T07:00Z/2024-07-15T07:30Z"},
		},
		{
			name: "Mozilla-style TZID prefix",
			raw:  cal(vevent("DTSTART;TZID=/mozilla.org/20050126_1/Europe/Berlin:20240115T090000")...),
			want: []string{"2024-01-15T08:00Z"},
		},
		{
			name: "weekly with UNTIL (inclusive) and EXDATE",
			raw: cal(vevent("DTSTART:20240101T100000Z", "DTEND:20240101T110000Z",
				"RRULE:FREQ=WEEKLY;UNTIL=20240129T100000Z", "EXDATE:20240115T100000Z")...),
			want: []string{"2024-01-01T10:00Z/2024-01-01T11:00Z", "2024-01-08T10:00Z/2024-01-08T11:00Z",
				"2024-01-22T10:00Z/2024-01-22T11:00Z", "2024-01-29T10:00Z/2024-01-29T11:00Z"},
		},
		{
			name: "EXDATE in UTC against a zoned rule",
			raw: cal(vevent("DTSTART;TZID=Europe/Brussels:20240101T100000", "RRULE:FREQ=DAILY;COUNT=3",
				"EXDATE:20240102T090000Z")...),
			want: []string{"2024-01-01T09:00Z", "2024-01-03T09:00Z"},
		},
		{
			name: "EXDATE as a list in one property",
			raw: cal(vevent("DTSTART:20240101T100000Z", "RRULE:FREQ=DAILY;COUNT=4",
				"EXDATE:20240102T100000Z,20240103T100000Z")...),
			want: []string{"2024-01-01T10:00Z", "2024-01-04T10:00Z"},
		},
		{
			name: "moved override replaces its occurrence",
			raw: cal(append(vevent("DTSTART:20240101T100000Z", "DTEND:20240101T110000Z", "RRULE:FREQ=WEEKLY;COUNT=3"),
				"BEGIN:VEVENT", "UID:u1", "DTSTAMP:20240101T000000Z", "RECURRENCE-ID:20240108T100000Z",
				"DTSTART:20240109T150000Z", "DTEND:20240109T160000Z", "END:VEVENT")...),
			want: []string{"2024-01-01T10:00Z/2024-01-01T11:00Z", "2024-01-09T15:00Z/2024-01-09T16:00Z",
				"2024-01-15T10:00Z/2024-01-15T11:00Z"},
		},
		{
			name: "override with a zoned RECURRENCE-ID",
			raw: cal(append(vevent("DTSTART;TZID=Europe/Brussels:20240101T100000", "RRULE:FREQ=DAILY;COUNT=2"),
				"BEGIN:VEVENT", "UID:u1", "DTSTAMP:20240101T000000Z", "RECURRENCE-ID:20240102T090000Z",
				"DTSTART:20240102T120000Z", "END:VEVENT")...),
			want: []string{"2024-01-01T09:00Z", "2024-01-02T12:00Z"},
		},
		{
			name: "overrides only (no master)",
			raw: cal("BEGIN:VEVENT", "UID:u1", "DTSTAMP:20240101T000000Z", "RECURRENCE-ID:20240108T100000Z",
				"DTSTART:20240108T120000Z", "END:VEVENT"),
			want: []string{"2024-01-08T12:00Z"},
		},
		{
			name: "RDATE list and PERIOD",
			raw: cal(vevent("DTSTART:20240101T100000Z", "DTEND:20240101T110000Z",
				"RDATE:20240105T120000Z,20240110T120000Z", "RDATE;VALUE=PERIOD:20240120T080000Z/PT2H")...),
			want: []string{"2024-01-01T10:00Z/2024-01-01T11:00Z", "2024-01-05T12:00Z/2024-01-05T13:00Z",
				"2024-01-10T12:00Z/2024-01-10T13:00Z", "2024-01-20T08:00Z/2024-01-20T10:00Z"},
		},
		{
			name:  "all-day yearly, bounded by until",
			raw:   cal(vevent("DTSTART;VALUE=DATE:20220215", "DTEND;VALUE=DATE:20220216", "RRULE:FREQ=YEARLY")...),
			until: "2024-12-31T00:00Z",
			want: []string{"2022-02-15T00:00Z/2022-02-16T00:00Z", "2023-02-15T00:00Z/2023-02-16T00:00Z",
				"2024-02-15T00:00Z/2024-02-16T00:00Z"},
		},
		{
			name: "all-day UNTIL as DATE includes that day",
			raw:  cal(vevent("DTSTART;VALUE=DATE:20240101", "RRULE:FREQ=DAILY;UNTIL=20240103")...),
			want: []string{"2024-01-01T00:00Z", "2024-01-02T00:00Z", "2024-01-03T00:00Z"},
		},
		{
			name: "floating time reads as UTC here",
			raw:  cal(vevent("DTSTART:20240101T090000", "DTEND:20240101T100000")...),
			want: []string{"2024-01-01T09:00Z/2024-01-01T10:00Z"},
		},
		{
			name: "nominal P1D across DST is 23 hours",
			raw:  cal(vevent("DTSTART;TZID=Europe/Brussels:20240330T120000", "DURATION:P1D")...),
			want: []string{"2024-03-30T11:00Z/2024-03-31T10:00Z"},
		},
		{
			name: "exact DTEND duration is kept across DST",
			raw: cal(vevent("DTSTART;TZID=Europe/Brussels:20240330T120000", "DTEND;TZID=Europe/Brussels:20240331T120000",
				"RRULE:FREQ=DAILY;COUNT=2")...),
			want: []string{"2024-03-30T11:00Z/2024-03-31T10:00Z", "2024-03-31T10:00Z/2024-04-01T09:00Z"}, // 23 h, the exact duration of the first
		},
		{
			name: "fall-back overlap takes the first reading (VTIMEZONE)",
			raw:  cal(append(brussels, vevent("DTSTART;TZID=Custom Brussels:20241027T023000")...)...),
			want: []string{"2024-10-27T00:30Z"},
		},
		{
			name: "spring-forward gap uses the offset before (VTIMEZONE)",
			raw:  cal(append(brussels, vevent("DTSTART;TZID=Custom Brussels:20240331T023000")...)...),
			want: []string{"2024-03-31T01:30Z"},
		},
		{
			name: "DTSTART not matching the rule is still the first occurrence",
			raw:  cal(vevent("DTSTART:20240102T100000Z", "RRULE:FREQ=WEEKLY;BYDAY=MO;COUNT=2")...),
			want: []string{"2024-01-02T10:00Z", "2024-01-08T10:00Z", "2024-01-15T10:00Z"},
		},
		{
			name:  "until stops an infinite rule",
			raw:   cal(vevent("DTSTART:20240101T100000Z", "RRULE:FREQ=MONTHLY")...),
			until: "2024-03-15T00:00Z",
			want:  []string{"2024-01-01T10:00Z", "2024-02-01T10:00Z", "2024-03-01T10:00Z"},
		},
		{
			name: "unknown TZID without VTIMEZONE is floating",
			raw:  cal(vevent("DTSTART;TZID=Nowhere/Special:20240101T090000")...),
			want: []string{"2024-01-01T09:00Z"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var until time.Time
			if tt.until != "" {
				until = utc(tt.until)
			}
			got := occurrences(t, tt.raw, until)
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("got\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(tt.want, "\n  "))
			}
		})
	}
}

func TestInstancesFloatingReadsInLocation(t *testing.T) {
	o, err := Parse(cal(vevent("DTSTART:20240101T090000")...), "")
	if err != nil {
		t.Fatal(err)
	}
	ny, _ := time.LoadLocation("America/New_York")
	var got time.Time
	o.Instances(ny, time.Time{}, func(in Instance) bool { got = in.Start; return false })
	if want := utc("2024-01-01T14:00Z"); !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestInstancesBounded(t *testing.T) {
	// A rule that never ends and matches nothing useful must still return.
	o, err := Parse(cal(vevent("DTSTART:20240101T000000Z", "RRULE:FREQ=SECONDLY")...), "")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	complete := o.Instances(time.UTC, time.Time{}, func(Instance) bool { n++; return true })
	if complete || n != maxSteps {
		t.Errorf("complete = %v, n = %d; want false, %d", complete, n, maxSteps)
	}
}
