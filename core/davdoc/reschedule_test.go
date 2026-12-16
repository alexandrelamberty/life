package davdoc

import (
	"testing"
	"time"
)

func TestReschedule(t *testing.T) {
	summary := "x"
	// 09:00 UTC is 10:00 in Brussels.
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	date := func(y, m, d int) *When { return &When{Year: y, Month: m, Day: d} }
	at := func(y, m, d, h, min int, zone string) *When {
		return &When{Year: y, Month: m, Day: d, Hour: h, Minute: min, HasTime: true, Zone: zone}
	}
	cases := []struct {
		name               string
		start, due         *When
		wantStart, wantDue *When
	}{
		{"no due: the day as a date", nil, nil, nil, date(2026, 12, 16)},
		{"date due: the day", nil, date(2026, 11, 8), nil, date(2026, 12, 16)},
		{"timed due keeps its time and zone", nil, at(2026, 11, 8, 19, 30, "Europe/Brussels"), nil, at(2026, 12, 16, 19, 30, "Europe/Brussels")},
		{"earlier start stays", date(2026, 11, 1), date(2026, 11, 8), date(2026, 11, 1), date(2026, 12, 16)},
		{"later start moves to the due", date(2026, 12, 20), date(2026, 12, 22), date(2026, 12, 16), date(2026, 12, 16)},
		{"later timed start moves to the due", at(2026, 12, 20, 8, 0, ""), at(2026, 12, 22, 17, 0, ""), at(2026, 12, 16, 17, 0, ""), at(2026, 12, 16, 17, 0, "")},
		{"same day, start before the due time, stays", at(2026, 12, 16, 8, 0, ""), at(2026, 12, 18, 17, 0, ""), at(2026, 12, 16, 8, 0, ""), at(2026, 12, 16, 17, 0, "")},
		{"same day, start after the due time, moves", at(2026, 12, 16, 18, 0, ""), at(2026, 12, 18, 17, 0, ""), at(2026, 12, 16, 17, 0, ""), at(2026, 12, 16, 17, 0, "")},
		{"timed start, date due: the start's date moves, its time stays", at(2026, 12, 20, 8, 0, "UTC"), date(2026, 12, 22), at(2026, 12, 16, 8, 0, "UTC"), date(2026, 12, 16)},
		{"timed start, date due, same day: stays", at(2026, 12, 16, 8, 0, "UTC"), date(2026, 12, 22), at(2026, 12, 16, 8, 0, "UTC"), date(2026, 12, 16)},
		{"start, no due: start moves back", date(2026, 12, 20), nil, date(2026, 12, 16), date(2026, 12, 16)},
		{"a due time already past: the day without a time", nil, at(2026, 12, 12, 8, 0, ""), nil, date(2026, 12, 16)},
		{"a due time past in its own zone", nil, at(2026, 12, 12, 9, 0, "Europe/Brussels"), nil, date(2026, 12, 16)},
		{"a due time later in its own zone stays", nil, at(2026, 12, 12, 11, 0, "Europe/Brussels"), nil, at(2026, 12, 16, 11, 0, "Europe/Brussels")},
		{"a timed start with a past due time: start's date moves", at(2026, 12, 20, 8, 0, ""), at(2026, 12, 22, 8, 0, ""), at(2026, 12, 16, 8, 0, ""), date(2026, 12, 16)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := Fields{Start: c.start, Due: c.due}
			before := f
			var oldStart, oldDue When
			if c.start != nil {
				oldStart = *c.start
			}
			if c.due != nil {
				oldDue = *c.due
			}
			got := Reschedule(f, 2026, 12, 16, now)
			if !sameWhen(got.Due, c.wantDue) {
				t.Errorf("due = %v, want %v", got.Due, c.wantDue)
			}
			if !sameWhen(got.Start, c.wantStart) {
				t.Errorf("start = %v, want %v", got.Start, c.wantStart)
			}
			if before.Start != nil && *before.Start != oldStart || before.Due != nil && *before.Due != oldDue {
				t.Error("Reschedule changed its argument")
			}
			if err := Validate(Task, Fields{Summary: &summary, Start: got.Start, Due: got.Due}); err != nil {
				t.Errorf("result does not validate: %v", err)
			}
		})
	}
}

func sameWhen(a, b *When) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
