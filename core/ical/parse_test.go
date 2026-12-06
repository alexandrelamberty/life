package ical

import (
	"strings"
	"testing"

	"life/core/model"
)

func card(lines ...string) []byte {
	return []byte(strings.Join(append(append([]string{"BEGIN:VCARD"}, lines...), "END:VCARD", ""), "\r\n"))
}

func TestParse(t *testing.T) {
	tests := []struct {
		name     string
		raw      []byte
		hrefUID  string
		wantComp model.Component
		wantUID  string
		wantCode Code // "" = valid
	}{
		{name: "event", raw: cal(vevent("DTSTART:20240101T100000Z")...), wantComp: model.CompEvent, wantUID: "u1"},
		{name: "todo without dates", raw: cal("BEGIN:VTODO", "UID:t1", "SUMMARY:x", "END:VTODO"), wantComp: model.CompTodo, wantUID: "t1"},
		{name: "journal", raw: cal("BEGIN:VJOURNAL", "UID:j1", "DTSTART;VALUE=DATE:20240101", "END:VJOURNAL"), wantComp: model.CompJournal, wantUID: "j1"},
		{name: "with VTIMEZONE and X- component", raw: cal(append(append([]string{}, brussels...),
			append(vevent("DTSTART;TZID=Custom Brussels:20240101T100000"), "BEGIN:X-THING", "X-A:1", "END:X-THING")...)...),
			wantComp: model.CompEvent, wantUID: "u1"},
		{name: "byte order mark", raw: append([]byte("\xef\xbb\xbf"), cal(vevent()...)...), wantComp: model.CompEvent, wantUID: "u1"},
		{name: "LF line ends", raw: []byte("BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\nUID:a\nDTSTART:20240101T100000Z\nEND:VEVENT\nEND:VCALENDAR\n"),
			wantComp: model.CompEvent, wantUID: "a"},
		{name: "folded UID", raw: cal("BEGIN:VEVENT", "UID:abc", " def", "END:VEVENT"), wantComp: model.CompEvent, wantUID: "abcdef"},
		{name: "vcard 4.0", raw: card("VERSION:4.0", "UID:urn:uuid:c1", "FN:Ann"), wantComp: model.CompCard, wantUID: "urn:uuid:c1"},
		{name: "vcard 3.0 without UID takes the href's", raw: card("VERSION:3.0", "FN:Ann"), hrefUID: "ann", wantComp: model.CompCard, wantUID: "ann"},

		{name: "empty", raw: nil, wantCode: CodeInvalid},
		{name: "not iCalendar", raw: []byte("hello"), wantCode: CodeInvalid},
		{name: "VTODO at top", raw: []byte("BEGIN:VTODO\r\nUID:x\r\nEND:VTODO\r\n"), wantCode: CodeInvalid},
		{name: "unterminated", raw: []byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:x\r\n"), wantCode: CodeInvalid},
		{name: "mismatched END", raw: []byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:x\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"), wantCode: CodeInvalid},
		{name: "no component", raw: cal(brussels...), wantCode: CodeComponent},
		{name: "free/busy", raw: cal("BEGIN:VFREEBUSY", "UID:f", "END:VFREEBUSY"), wantCode: CodeComponent},
		{name: "mixed components", raw: cal(append(vevent(), "BEGIN:VTODO", "UID:u1", "END:VTODO")...), wantCode: CodeComponent},
		{name: "missing UID", raw: cal("BEGIN:VEVENT", "DTSTART:20240101T100000Z", "END:VEVENT"), wantCode: CodeUID},
		{name: "two UIDs", raw: cal(append(vevent(), "BEGIN:VEVENT", "UID:u2", "END:VEVENT")...), wantCode: CodeUID},
		{name: "two masters", raw: cal(append(vevent(), vevent()...)...), wantCode: CodeUID},
		{name: "same RECURRENCE-ID twice", raw: cal("BEGIN:VEVENT", "UID:u", "RECURRENCE-ID:20240101T100000Z", "END:VEVENT",
			"BEGIN:VEVENT", "UID:u", "RECURRENCE-ID:20240101T100000Z", "END:VEVENT"), wantCode: CodeInvalid},
		{name: "bad DTSTART", raw: cal(vevent("DTSTART:2024-01-01")...), wantCode: CodeInvalid},
		{name: "bad EXDATE", raw: cal(vevent("DTSTART:20240101T100000Z", "RRULE:FREQ=DAILY", "EXDATE:tomorrow")...), wantCode: CodeInvalid},
		{name: "bad RRULE", raw: cal(vevent("DTSTART:20240101T100000Z", "RRULE:FREQ=SOMETIMES")...), wantCode: CodeInvalid},
		{name: "RRULE without DTSTART", raw: cal(vevent("RRULE:FREQ=DAILY")...), wantCode: CodeInvalid},
		{name: "bad DURATION", raw: cal(vevent("DTSTART:20240101T100000Z", "DURATION:1h")...), wantCode: CodeInvalid},
		{name: "two vcards", raw: append(card("VERSION:4.0", "UID:a"), card("VERSION:4.0", "UID:b")...), wantCode: CodeComponent},
		{name: "vcard without version", raw: card("UID:a", "FN:x"), wantCode: CodeInvalid},
		{name: "vcard 2.1", raw: card("VERSION:2.1", "UID:a"), wantCode: CodeInvalid},
		{name: "vcard without UID", raw: card("VERSION:4.0", "FN:x"), wantCode: CodeUID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, err := Parse(tt.raw, tt.hrefUID)
			if tt.wantCode != "" {
				if !IsCode(err, tt.wantCode) {
					t.Fatalf("err = %v, want code %s", err, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if o.Component != tt.wantComp || o.UID != tt.wantUID {
				t.Errorf("got %s %q, want %s %q", o.Component, o.UID, tt.wantComp, tt.wantUID)
			}
		})
	}
}

func TestETag(t *testing.T) {
	a, b := ETag([]byte("x")), ETag([]byte("x\r\n"))
	if a == b || !strings.HasPrefix(a, `"`) || len(a) != 66 {
		t.Errorf("ETag: %s %s", a, b)
	}
}

func TestParseDuration(t *testing.T) {
	tests := []struct {
		in   string
		want duration
		bad  bool
	}{
		{in: "PT1H30M", want: duration{Secs: 5400}},
		{in: "P1D", want: duration{Days: 1}},
		{in: "P2W", want: duration{Days: 14}},
		{in: "P1DT12H", want: duration{Days: 1, Secs: 43200}},
		{in: "-PT15M", want: duration{Secs: -900}},
		{in: "+P0D", want: duration{}},
		{in: "P", bad: true},
		{in: "PT", bad: true},
		{in: "P1H", bad: true},
		{in: "PT1D", bad: true},
		{in: "1D", bad: true},
		{in: "P1DT", bad: true},
	}
	for _, tt := range tests {
		got, err := parseDuration(tt.in)
		if (err != nil) != tt.bad || got != tt.want {
			t.Errorf("parseDuration(%q) = %v, %v", tt.in, got, err)
		}
	}
}
