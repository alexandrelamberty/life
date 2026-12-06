package ical

import (
	"testing"
	"time"

	"life/core/model"
)

// FuzzParse: parsing, indexing and matching never panic, and an accepted
// object always indexes (section 16; run nightly).
func FuzzParse(f *testing.F) {
	seeds := [][]byte{
		cal(vevent("DTSTART;TZID=Europe/Brussels:20240329T090000", "DURATION:PT1H", "RRULE:FREQ=DAILY;COUNT=4", "EXDATE:20240330T080000Z")...),
		cal(append(brussels, vevent("DTSTART;TZID=Custom Brussels:20240101T100000", "RRULE:FREQ=MONTHLY;BYDAY=-1FR")...)...),
		cal(vtodo("DUE;VALUE=DATE:20240101", "RRULE:FREQ=YEARLY", "DTSTART;VALUE=DATE:20230101")...),
		card("VERSION:4.0", "UID:x", "FN:y"),
	}
	for _, s := range seeds {
		f.Add(s)
	}
	r := TimeRange{Start: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)}
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 64<<10 {
			return
		}
		o, err := Parse(raw, "href")
		if err != nil {
			return
		}
		var d model.DavObject
		o.Index(&d)
		if o.Component == model.CompCard {
			_, _ = o.MatchCard(CardFilter{Props: []CardPropFilter{{Name: "FN", TextMatches: []TextMatch{{Text: "a"}}}}})
			return
		}
		_, _ = o.MatchCalendar(CompFilter{Name: "VCALENDAR", Comps: []CompFilter{{Name: string(o.Component), TimeRange: &r}}}, time.UTC)
	})
}
