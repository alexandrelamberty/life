package when

import (
	"testing"
	"time"
)

var brussels, _ = time.LoadLocation("Europe/Brussels")

// Wednesday 2026-12-02 15:04 in Brussels.
var p = Parser{Now: time.Date(2026, 12, 2, 15, 4, 30, 0, brussels), Loc: brussels, WeekStart: time.Monday, DateFormat: "02.01.2006"}

func TestParse(t *testing.T) {
	day := func(m time.Month, d int) Value { return Value{Time: time.Date(2026, m, d, 0, 0, 0, 0, brussels)} }
	at := func(m time.Month, d, h, min int) Value {
		return Value{Time: time.Date(2026, m, d, h, min, 0, 0, brussels), HasTime: true}
	}
	tests := []struct {
		in   string
		want Value
	}{
		{"today", day(12, 2)},
		{"Tomorrow", day(12, 3)},
		{"yesterday", day(12, 1)},
		{"now", at(12, 2, 15, 4)},
		{"wed", day(12, 2)}, // today counts
		{"fri", day(12, 4)},
		{"monday", day(12, 7)},
		{"next fri", day(12, 11)},
		{"this fri", day(12, 4)},
		{"next week", day(12, 7)},
		{"this week", day(11, 30)},
		{"+3d", day(12, 5)},
		{"-1d", day(12, 1)},
		{"+2w", day(12, 16)},
		{"2026-12-24", day(12, 24)},
		{"24.12.2026", day(12, 24)},
		{"2026-12-24 14:00", at(12, 24, 14, 0)},
		{"2026-12-24T14:00", at(12, 24, 14, 0)},
		{"tomorrow 9:00", at(12, 3, 9, 0)},
		{"tomorrow at 9am", at(12, 3, 9, 0)},
		{"fri 2:30pm", at(12, 4, 14, 30)},
		{"fri 12am", at(12, 4, 0, 0)},
		{"fri 12pm", at(12, 4, 12, 0)},
		{"fri noon", at(12, 4, 12, 0)},
		{"18:45", at(12, 2, 18, 45)},
		{"7pm", at(12, 2, 19, 0)},
		{"2026-12-24T14:00:00Z", Value{Time: time.Date(2026, 12, 24, 15, 0, 0, 0, brussels), HasTime: true}},
	}
	for _, tt := range tests {
		got, err := p.Parse(tt.in)
		if err != nil {
			t.Errorf("%q: %v", tt.in, err)
			continue
		}
		if !got.Time.Equal(tt.want.Time) || got.HasTime != tt.want.HasTime {
			t.Errorf("%q = %v (time %v), want %v (time %v)", tt.in, got.Time, got.HasTime, tt.want.Time, tt.want.HasTime)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, in := range []string{"", "soon", "fri 25:00", "fri 9", "2026-13-01", "tomorrow at", "+d", "12:5", "13pm", "2026-12-24 14:00 extra"} {
		if v, err := p.Parse(in); err == nil {
			t.Errorf("%q: no error (%v)", in, v.Time)
		}
	}
}

// A day name in another week start still means the next such day.
func TestWeekStartSunday(t *testing.T) {
	q := p
	q.WeekStart = time.Sunday
	if v, _ := q.Parse("this week"); v.Time.Day() != 29 {
		t.Errorf("this week = %v, want Sun 29 Nov", v.Time)
	}
}

func TestParseDuration(t *testing.T) {
	tests := []struct {
		in   string
		want Duration
	}{
		{"1h", Duration{Time: time.Hour}},
		{"90m", Duration{Time: 90 * time.Minute}},
		{"1h30m", Duration{Time: 90 * time.Minute}},
		{"2d", Duration{Days: 2}},
		{"1w", Duration{Days: 7}},
		{"1w2d", Duration{Days: 9}},
		{"1d12h", Duration{Days: 1, Time: 12 * time.Hour}},
	}
	for _, tt := range tests {
		got, err := ParseDuration(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("%q = %+v, %v; want %+v", tt.in, got, err, tt.want)
		}
	}
	for _, in := range []string{"", "0h", "-1h", "xd", "1y", "d"} {
		if d, err := ParseDuration(in); err == nil {
			t.Errorf("%q: no error (%+v)", in, d)
		}
	}
}

// Days span calendar days, also across a DST change.
func TestDurationAddAcrossDST(t *testing.T) {
	start := time.Date(2026, 3, 28, 10, 0, 0, 0, brussels)
	if got := (Duration{Days: 1}).Add(start); got.Hour() != 10 || got.Day() != 29 {
		t.Errorf("1d after %v = %v", start, got)
	}
}
