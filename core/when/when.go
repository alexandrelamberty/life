// Package when reads the dates, times and durations people type on the
// command line (spec section 11): "tomorrow 9:00", "fri", "+3d",
// "2026-12-01 14:00", "1h30m". It is pure: the current time, zone, week start
// and date format are given.
package when

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Parser reads dates relative to Now in Loc.
type Parser struct {
	Now        time.Time
	Loc        *time.Location // nil = time.Local
	WeekStart  time.Weekday   // first day of the week, for "week"
	DateFormat string         // extra date layout accepted, e.g. "02.01.2006"; "" = none
}

// Value is a parsed date, with or without a time of day.
type Value struct {
	Time    time.Time // in the parser's zone; midnight when !HasTime
	HasTime bool
}

// Date returns the day as a date-only value.
func (v Value) Date() Value { return Value{Time: midnight(v.Time)} }

func (p Parser) loc() *time.Location {
	if p.Loc == nil {
		return time.Local
	}
	return p.Loc
}

func (p Parser) today() time.Time { return midnight(p.Now.In(p.loc())) }

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// Error is an input that is not a date.
type Error struct{ Input, Msg string }

func (e *Error) Error() string { return fmt.Sprintf("%q: %s", e.Input, e.Msg) }

const hint = "want a date such as 2026-12-01, today, tomorrow, fri, next mon or +3d, optionally followed by a time such as 9:00 or 2pm"

// Parse reads a date with an optional time of day:
//
//	today, tomorrow, yesterday, now
//	mon … sunday (the next such day, today included), next mon (a week later)
//	+3d, -1d, +2w (days and weeks from today)
//	2026-12-01, 2026-12-01T14:00, 2026-12-01T14:00:00+01:00, or DateFormat
//	followed by a time: 9:00, 09:30, 14:00, 9am, 9:30pm, noon, midnight
//	a time alone means today
func (p Parser) Parse(s string) (Value, error) {
	in := strings.TrimSpace(s)
	if in == "" {
		return Value{}, &Error{s, "empty; " + hint}
	}
	if t, err := time.Parse(time.RFC3339, in); err == nil {
		return Value{Time: t.In(p.loc()), HasTime: true}, nil
	}
	low := strings.ToLower(in)
	if low == "now" {
		return Value{Time: p.Now.In(p.loc()).Truncate(time.Minute), HasTime: true}, nil
	}
	// ISO date and time joined by T.
	if d, tm, ok := strings.Cut(low, "t"); ok && len(d) == 10 && d[4] == '-' {
		low = d + " " + tm
	}
	fields := strings.Fields(low)
	// A time alone: today.
	if len(fields) == 1 {
		if h, m, ok := parseClock(fields[0]); ok {
			return p.at(p.today(), h, m), nil
		}
	}
	day, used, err := p.day(fields, in)
	if err != nil {
		return Value{}, err
	}
	rest := fields[used:]
	switch len(rest) {
	case 0:
		return Value{Time: day}, nil
	case 1:
		if rest[0] == "at" {
			break
		}
		if h, m, ok := parseClock(rest[0]); ok {
			return p.at(day, h, m), nil
		}
	case 2:
		if rest[0] == "at" {
			if h, m, ok := parseClock(rest[1]); ok {
				return p.at(day, h, m), nil
			}
		}
	}
	return Value{}, &Error{s, "cannot read the time " + strings.Join(rest, " ") + "; want 9:00, 14:30, 9am or 2:30pm"}
}

func (p Parser) at(day time.Time, h, m int) Value {
	y, mo, d := day.Date()
	return Value{Time: time.Date(y, mo, d, h, m, 0, 0, p.loc()), HasTime: true}
}

var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "sunday": time.Sunday, "mon": time.Monday, "monday": time.Monday,
	"tue": time.Tuesday, "tues": time.Tuesday, "tuesday": time.Tuesday,
	"wed": time.Wednesday, "wednesday": time.Wednesday, "thu": time.Thursday, "thur": time.Thursday,
	"thurs": time.Thursday, "thursday": time.Thursday, "fri": time.Friday, "friday": time.Friday,
	"sat": time.Saturday, "saturday": time.Saturday,
}

// Weekday reads a day name ("mon", "monday").
func Weekday(s string) (time.Weekday, bool) {
	d, ok := weekdays[strings.ToLower(strings.TrimSpace(s))]
	return d, ok
}

// day reads the date part from the first fields and returns how many it used.
func (p Parser) day(f []string, in string) (time.Time, int, error) {
	today := p.today()
	switch f[0] {
	case "today":
		return today, 1, nil
	case "tomorrow", "tmr":
		return today.AddDate(0, 0, 1), 1, nil
	case "yesterday":
		return today.AddDate(0, 0, -1), 1, nil
	case "next", "this":
		if len(f) > 1 {
			if wd, ok := weekdays[f[1]]; ok {
				d := nextWeekday(today, wd)
				if f[0] == "next" {
					d = d.AddDate(0, 0, 7)
				}
				return d, 2, nil
			}
			if f[1] == "week" {
				d := p.weekStart(today).AddDate(0, 0, 7)
				if f[0] == "this" {
					d = d.AddDate(0, 0, -7)
				}
				return d, 2, nil
			}
		}
	}
	if wd, ok := weekdays[f[0]]; ok {
		return nextWeekday(today, wd), 1, nil
	}
	if n, unit, ok := relative(f[0]); ok {
		if unit == 'w' {
			n *= 7
		}
		return today.AddDate(0, 0, n), 1, nil
	}
	layouts := []string{"2006-01-02"}
	if p.DateFormat != "" {
		layouts = append(layouts, p.DateFormat)
	}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, f[0], p.loc()); err == nil {
			return t, 1, nil
		}
	}
	return time.Time{}, 0, &Error{in, "not a date; " + hint}
}

// nextWeekday is the next day with that weekday, today included.
func nextWeekday(today time.Time, wd time.Weekday) time.Time {
	return today.AddDate(0, 0, (int(wd)-int(today.Weekday())+7)%7)
}

// weekStart is the first day of the week holding day.
func (p Parser) weekStart(day time.Time) time.Time {
	return day.AddDate(0, 0, -((int(day.Weekday()) - int(p.WeekStart) + 7) % 7))
}

// WeekStartDay returns the first day of the week holding Now.
func (p Parser) WeekStartDay() time.Time { return p.weekStart(p.today()) }

// relative reads +3d, -1d, +2w.
func relative(s string) (int, byte, bool) {
	if len(s) < 3 || (s[0] != '+' && s[0] != '-') {
		return 0, 0, false
	}
	unit := s[len(s)-1]
	if unit != 'd' && unit != 'w' {
		return 0, 0, false
	}
	n, err := strconv.Atoi(s[1 : len(s)-1])
	if err != nil || n < 0 {
		return 0, 0, false
	}
	if s[0] == '-' {
		n = -n
	}
	return n, unit, true
}

// parseClock reads 9:00, 09:30, 14:00, 9am, 9:30pm, 12am, noon, midnight.
func parseClock(s string) (h, m int, ok bool) {
	switch s {
	case "noon":
		return 12, 0, true
	case "midnight":
		return 0, 0, true
	}
	suffix := ""
	for _, x := range []string{"am", "pm"} {
		if v, found := strings.CutSuffix(s, x); found {
			s, suffix = v, x
		}
	}
	hs, ms, hasColon := strings.Cut(s, ":")
	if !hasColon && suffix == "" {
		return 0, 0, false // a bare number is not a time
	}
	if hasColon && len(ms) != 2 {
		return 0, 0, false
	}
	h, err := strconv.Atoi(hs)
	if err != nil || len(hs) == 0 || len(hs) > 2 {
		return 0, 0, false
	}
	if hasColon {
		if m, err = strconv.Atoi(ms); err != nil || m > 59 {
			return 0, 0, false
		}
	}
	switch suffix {
	case "am", "pm":
		if h < 1 || h > 12 {
			return 0, 0, false
		}
		h %= 12
		if suffix == "pm" {
			h += 12
		}
	default:
		if h > 23 {
			return 0, 0, false
		}
	}
	return h, m, true
}

// Duration is a length typed by the user: whole days (2d, 1w) are kept as
// days, so they span calendar days across a DST change; the rest is time.
type Duration struct {
	Days int
	Time time.Duration
}

// Add returns t + d: days on the calendar, then the time.
func (d Duration) Add(t time.Time) time.Time { return t.AddDate(0, 0, d.Days).Add(d.Time) }

// IsZero reports a zero length.
func (d Duration) IsZero() bool { return d.Days == 0 && d.Time == 0 }

// ParseDuration reads 1h, 90m, 1h30m, 45s, 2d, 1w, 1d12h.
func ParseDuration(s string) (Duration, error) {
	in := strings.ToLower(strings.TrimSpace(s))
	var d Duration
	if in == "" {
		return d, &Error{s, "empty duration; want 1h, 90m, 1h30m or 2d"}
	}
	rest := in
	for _, unit := range []struct {
		suffix byte
		days   int
	}{{'w', 7}, {'d', 1}} {
		i := strings.IndexByte(rest, unit.suffix)
		if i < 0 {
			continue
		}
		n, err := strconv.Atoi(rest[:i])
		if err != nil || n < 0 {
			return Duration{}, &Error{s, "not a duration; want 1h, 90m, 1h30m or 2d"}
		}
		d.Days += n * unit.days
		rest = rest[i+1:]
	}
	if rest != "" {
		t, err := time.ParseDuration(rest)
		if err != nil || t < 0 {
			return Duration{}, &Error{s, "not a duration; want 1h, 90m, 1h30m or 2d"}
		}
		d.Time = t
	}
	if d.IsZero() {
		return Duration{}, &Error{s, "the duration is zero"}
	}
	return d, nil
}
