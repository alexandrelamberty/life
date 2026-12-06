package davdoc

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"life/core/ical"
)

// ensureZone makes sure the calendar defines the time zone a new or changed
// time uses. A VTIMEZONE the object already has is kept as it is; a missing
// one is built from Go's time zone database (RFC 5545 requires one per
// TZID; decision 0026).
func ensureZone(d *ical.Doc, zone string, now time.Time) error {
	if zone == "" || zone == "UTC" || d.Root.Name != "VCALENDAR" {
		return nil
	}
	for _, tz := range d.Root.Children("VTIMEZONE") {
		if p := tz.Prop("TZID"); p != nil && strings.TrimSpace(p.Value) == zone {
			return nil
		}
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return invalid("time zone", "%q is not a time zone; use a name such as Europe/Brussels, or UTC", zone)
	}
	tz := VTimezone(zone, loc, now.Year())
	// Before the first component, so the zone comes before its first use.
	for i, e := range d.Root.Entries {
		if e.Node != nil {
			d.Root.Entries = append(d.Root.Entries[:i:i], append([]ical.Entry{{Node: tz}}, d.Root.Entries[i:]...)...)
			return nil
		}
	}
	d.Root.AddChild(tz)
	return nil
}

// transition is a change of UTC offset.
type transition struct {
	at       time.Time // the instant
	from, to int       // offsets in seconds
	name     string    // abbreviation after the change
}

// transitions finds the offset changes of a zone in one year.
func transitions(loc *time.Location, year int) []transition {
	var out []transition
	offset := func(t time.Time) int { _, o := t.In(loc).Zone(); return o }
	t := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(year+1, 1, 1, 0, 0, 0, 0, time.UTC)
	for t.Before(end) {
		next := t.Add(24 * time.Hour)
		if offset(t) != offset(next) {
			lo, hi := t, next // find the minute of the change
			for hi.Sub(lo) > time.Minute {
				mid := lo.Add(hi.Sub(lo) / 2).Truncate(time.Minute)
				if mid.Equal(lo) {
					break
				}
				if offset(mid) == offset(lo) {
					lo = mid
				} else {
					hi = mid
				}
			}
			name, _ := hi.In(loc).Zone()
			out = append(out, transition{at: hi, from: offset(lo), to: offset(hi), name: name})
		}
		t = next
	}
	return out
}

var dayCodes = []string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}

// VTimezone builds a VTIMEZONE for loc from the rules in force in year: one
// STANDARD and one DAYLIGHT rule as yearly RRULEs (the n-th or last weekday
// of a month), or a single STANDARD for a zone without daylight saving.
func VTimezone(zone string, loc *time.Location, year int) *ical.Node {
	tz := ical.NewNode("VTIMEZONE")
	tz.Set("TZID", "", ical.EscapeText(zone))
	ts := transitions(loc, year)
	if len(ts) == 0 {
		name, off := time.Date(year, 1, 1, 0, 0, 0, 0, loc).Zone()
		std := ical.NewNode("STANDARD")
		std.Set("DTSTART", "", "19700101T000000")
		std.Set("TZOFFSETFROM", "", offsetText(off))
		std.Set("TZOFFSETTO", "", offsetText(off))
		std.Set("TZNAME", "", ical.EscapeText(name))
		tz.AddChild(std)
		return tz
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i].to < ts[j].to }) // STANDARD first
	for _, tr := range ts {
		kind := "STANDARD"
		if tr.to > tr.from {
			kind = "DAYLIGHT"
		}
		// The rule is in the wall time before the change.
		wall := tr.at.Add(time.Duration(tr.from) * time.Second).UTC()
		ord := (wall.Day()-1)/7 + 1
		if wall.AddDate(0, 0, 7).Month() != wall.Month() {
			ord = -1 // the last such weekday: the usual rule
		}
		wd := wall.Weekday()
		c := ical.NewNode(kind)
		c.Set("DTSTART", "", firstMatch(1970, wall.Month(), wd, ord, wall).Format("20060102T150405"))
		c.Set("TZOFFSETFROM", "", offsetText(tr.from))
		c.Set("TZOFFSETTO", "", offsetText(tr.to))
		c.Set("TZNAME", "", ical.EscapeText(tr.name))
		c.Set("RRULE", "", fmt.Sprintf("FREQ=YEARLY;BYMONTH=%d;BYDAY=%d%s", wall.Month(), ord, dayCodes[wd]))
		tz.AddChild(c)
	}
	return tz
}

// firstMatch is the day in year and month that is the ord-th (-1 = last)
// weekday wd, at the clock time of clock.
func firstMatch(year int, month time.Month, wd time.Weekday, ord int, clock time.Time) time.Time {
	at := func(day int) time.Time {
		return time.Date(year, month, day, clock.Hour(), clock.Minute(), 0, 0, time.UTC)
	}
	if ord > 0 {
		first := at(1)
		day := 1 + (int(wd)-int(first.Weekday())+7)%7 + 7*(ord-1)
		return at(day)
	}
	last := at(1).AddDate(0, 1, -1)
	return at(last.Day() - (int(last.Weekday())-int(wd)+7)%7)
}

func offsetText(sec int) string {
	sign := "+"
	if sec < 0 {
		sign, sec = "-", -sec
	}
	s := fmt.Sprintf("%s%02d%02d", sign, sec/3600, sec%3600/60)
	if sec%60 != 0 {
		s += fmt.Sprintf("%02d", sec%60)
	}
	return s
}
