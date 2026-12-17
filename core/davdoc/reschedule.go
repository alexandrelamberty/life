package davdoc

import "time"

// Reschedule returns a task's fields with its due date moved to the day
// year-month-day, for Today's "move to today" and "snooze" (decision 0106).
// A due time and its zone stay, unless that time is already past at now:
// then the task is due that day, without a time, so that moving it to
// today does not leave it late. A task without a due date gets the day as
// a date. The start stays too, unless it would then come after the due:
// it moves to the due, keeping its own time of day when only one of them
// has one. f is not changed.
func Reschedule(f Fields, year, month, day int, now time.Time) Fields {
	nf := f
	due := When{Year: year, Month: month, Day: day}
	if f.Due != nil && f.Due.HasTime {
		due = *f.Due
		due.Year, due.Month, due.Day = year, month, day
		if due.instant(now.Location()).Before(now) {
			due = When{Year: year, Month: month, Day: day}
		}
	}
	nf.Due = &due
	if f.Start == nil {
		return nf
	}
	start := *f.Start
	switch {
	case start.HasTime == due.HasTime:
		if endBefore(due, start) {
			start = due
		}
	case dateAfter(start, due):
		start.Year, start.Month, start.Day = due.Year, due.Month, due.Day
	}
	nf.Start = &start
	return nf
}

// dateAfter reports whether a's date is after b's, times left out.
func dateAfter(a, b When) bool {
	if a.Year != b.Year {
		return a.Year > b.Year
	}
	if a.Month != b.Month {
		return a.Month > b.Month
	}
	return a.Day > b.Day
}

// instant is the time a When with a time names: in its zone, or for a
// floating time (or a zone not known here) in loc.
func (w When) instant(loc *time.Location) time.Time {
	if w.Zone != "" {
		if l, err := loadZone(w.Zone); err == nil {
			loc = l
		}
	}
	return time.Date(w.Year, time.Month(w.Month), w.Day, w.Hour, w.Minute, w.Second, 0, loc)
}
