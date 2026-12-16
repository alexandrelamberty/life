// Package remind works out the reminders of the local copy (decision 0091):
// an event's or a task's alarms (VALARM), a task's due time when it has no
// alarm, a memo's due date, and each morning the open tasks and memos past
// due. The apps turn them into notifications; life reminders lists them.
//
// The functions of this file are pure: they read parsed objects and return
// the reminders whose time falls in [from, to). Service (service.go) reads
// the database and remembers what was sent.
package remind

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	goical "github.com/emersion/go-ical"

	"life/core/ical"
	"life/core/model"
)

// Kind is what a reminder is about.
type Kind string

const (
	Event   Kind = "event"
	Task    Kind = "task"
	Memo    Kind = "memo"
	Overdue Kind = "overdue" // the morning's count of what is past due
)

// Reminder is one reminder.
type Reminder struct {
	// Key names the reminder for good: the same alarm of the same
	// occurrence always has the same key, so it is sent once.
	Key   string    `json:"key"`
	Kind  Kind      `json:"kind"`
	At    time.Time `json:"at"`    // when it comes
	Title string    `json:"title"` // the event's or task's summary, the memo's title
	// Untitled says Title is the fallback ("Untitled event"): the event or
	// task has no summary, and the apps word it in their language.
	Untitled bool `json:"untitled,omitempty"`
	// When is the event's start or the due time; zero for Overdue. AllDay
	// says it is a day, not a time.
	When   time.Time `json:"when,omitzero"`
	AllDay bool      `json:"all_day,omitempty"`
	Ref    string    `json:"ref,omitempty"`   // the event, task or memo to open
	Count  int       `json:"count,omitempty"` // Overdue: how many tasks and memos
	// Until is when it no longer matters (an event that ended, the day of
	// an overdue count); zero = it stays.
	Until time.Time `json:"-"`
}

// Options says which reminders there are and when the day's ones come.
type Options struct {
	Events, Tasks, Memos, Overdue bool
	// EventBefore is a reminder before timed events without an alarm; 0 =
	// none. All-day events get it at DayTime on their day.
	EventBefore time.Duration
	DayTime     int            // minutes from midnight: date-only reminders
	Loc         *time.Location // floating times and days; nil = UTC
}

func (o Options) loc() *time.Location {
	if o.Loc == nil {
		return time.UTC
	}
	return o.Loc
}

// dayAt is t's day in loc at minutes from midnight.
func dayAt(t time.Time, minutes int, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, minutes, 0, 0, loc)
}

func in(t, from, to time.Time) bool { return !t.Before(from) && t.Before(to) }

// Lead is how far before its occurrence an alarm may come and still be
// found: occurrences are looked for up to this long after the window.
const Lead = 8 * 24 * time.Hour

// Lag is how far after its occurrence's start an alarm may come.
const Lag = 24 * time.Hour

// alarm is one VALARM that shows something.
type alarm struct {
	n       int       // its place among the component's VALARMs: part of the reminder's key
	abs     time.Time // an absolute trigger; zero = relative
	days    int
	secs    int64
	related string // "START" or "END"
}

// alarms reads the VALARMs of c that display or sound (not EMAIL); a
// trigger that cannot be read is skipped.
func alarms(c *goical.Component) []alarm {
	var out []alarm
	n := -1
	for _, ch := range c.Children {
		if ch.Name != goical.CompAlarm {
			continue
		}
		n++
		if p := ch.Props.Get(goical.PropAction); p != nil {
			if a := strings.ToUpper(p.Value); a != "DISPLAY" && a != "AUDIO" {
				continue
			}
		}
		p := ch.Props.Get(goical.PropTrigger)
		if p == nil {
			continue
		}
		v := strings.TrimSpace(p.Value)
		if strings.EqualFold(p.Params.Get(goical.ParamValue), "DATE-TIME") {
			t, err := time.Parse("20060102T150405Z", v)
			if err != nil {
				continue
			}
			out = append(out, alarm{n: n, abs: t})
			continue
		}
		days, secs, err := ical.ParseDurationValue(v)
		if err != nil {
			continue
		}
		rel := strings.ToUpper(p.Params.Get(goical.ParamRelated))
		if rel != "END" {
			rel = "START"
		}
		out = append(out, alarm{n: n, days: days, secs: secs, related: rel})
	}
	return out
}

// at places a relative alarm at its start or end; ok is false when the
// alarm's reference is missing.
func (a alarm) at(start, end time.Time, hasStart, hasEnd bool, loc *time.Location) (time.Time, bool) {
	if !a.abs.IsZero() {
		return a.abs, true
	}
	ref, ok := start, hasStart
	if a.related == "END" {
		ref, ok = end, hasEnd
	}
	if !ok {
		return time.Time{}, false
	}
	// Days are calendar days in the local zone (RFC 5545 §3.3.6).
	return ref.In(loc).AddDate(0, 0, a.days).Add(time.Duration(a.secs) * time.Second), true
}

func summary(c *goical.Component, fallback string) string {
	if p := c.Props.Get(goical.PropSummary); p != nil {
		if s := strings.TrimSpace(ical.NewLine(goical.PropSummary, "", p.Value).Text()); s != "" {
			return s
		}
	}
	return fallback
}

func status(c *goical.Component) string {
	if p := c.Props.Get(goical.PropStatus); p != nil {
		return strings.ToUpper(strings.TrimSpace(p.Value))
	}
	return ""
}

// unix is the key part of an occurrence: its time in seconds.
func unix(t time.Time) string { return strconv.FormatInt(t.Unix(), 10) }

// EventReminders returns the reminders of event object o (ID id) in
// [from, to): each occurrence's alarms, or the default reminder when it has
// none. Cancelled occurrences have none.
func EventReminders(o *ical.Object, id string, from, to time.Time, opt Options) []Reminder {
	if !opt.Events {
		return nil
	}
	loc := opt.loc()
	var out []Reminder
	o.Instances(loc, to.Add(Lead), func(inst ical.Instance) bool {
		if !inst.HasStart || inst.Start.Before(from.Add(-Lag)) || !inst.Start.Before(to.Add(Lead)) {
			return true
		}
		if status(inst.Comp) == "CANCELLED" {
			return true
		}
		end := inst.End
		if inst.EndKind == ical.EndNone {
			end = inst.Start
			if inst.AllDay {
				end = inst.Start.AddDate(0, 0, 1)
			}
		}
		r := Reminder{Kind: Event, Title: summary(inst.Comp, ""), When: inst.Start, AllDay: inst.AllDay,
			Ref: id, Until: end}
		if r.Title == "" {
			r.Title, r.Untitled = "Untitled event", true
		}
		base := "event:" + id + ":" + unix(inst.Start) + ":"
		list := alarms(inst.Comp)
		if len(list) == 0 {
			if opt.EventBefore <= 0 {
				return true
			}
			at := inst.Start.Add(-opt.EventBefore)
			if inst.AllDay {
				at = dayAt(inst.Start, opt.DayTime, loc)
			}
			if in(at, from, to) {
				r.Key, r.At = base+"default", at
				out = append(out, r)
			}
			return true
		}
		var seen []time.Time
		for _, a := range list {
			at, ok := a.at(inst.Start, end, true, true, loc)
			if !ok || !in(at, from, to) || slices.ContainsFunc(seen, at.Equal) {
				continue
			}
			seen = append(seen, at)
			r.Key, r.At = base+strconv.Itoa(a.n), at
			out = append(out, r)
		}
		return true
	})
	return out
}

// done reports whether a task component is completed or cancelled.
func done(c *goical.Component) bool {
	s := status(c)
	return s == "COMPLETED" || s == "CANCELLED" || c.Props.Get(goical.PropCompleted) != nil
}

// TaskReminders returns the reminders of task object o in [from, to): its
// alarms (relative to DTSTART, or to DUE with RELATED=END), else its due
// time, a due day at DayTime. Done tasks have none.
func TaskReminders(o *ical.Object, id string, from, to time.Time, opt Options) []Reminder {
	if !opt.Tasks {
		return nil
	}
	loc := opt.loc()
	var out []Reminder
	o.Instances(loc, to.Add(Lead), func(inst ical.Instance) bool {
		if done(inst.Comp) {
			return true
		}
		ref := inst.Due
		if !inst.HasDue {
			ref = inst.Start
		}
		if !inst.HasDue && !inst.HasStart {
			ref = time.Time{}
		}
		if !ref.IsZero() && (ref.Before(from.Add(-Lead)) || !ref.Before(to.Add(Lead))) {
			return true
		}
		r := Reminder{Kind: Task, Title: summary(inst.Comp, ""), Ref: id}
		if r.Title == "" {
			r.Title, r.Untitled = "Untitled task", true
		}
		if inst.HasDue {
			r.When, r.AllDay = inst.Due, inst.DueDate
		}
		base := "task:" + id + ":" + unix(ref) + ":"
		list := alarms(inst.Comp)
		if len(list) == 0 {
			if !inst.HasDue {
				return true
			}
			at := inst.Due
			if inst.DueDate {
				at = dayAt(inst.Due, opt.DayTime, loc)
			}
			if in(at, from, to) {
				r.Key, r.At = base+"due", at
				out = append(out, r)
			}
			return true
		}
		var seen []time.Time
		for _, a := range list {
			at, ok := a.at(inst.Start, inst.Due, inst.HasStart, inst.HasDue, loc)
			if !ok || !in(at, from, to) || slices.ContainsFunc(seen, at.Equal) {
				continue
			}
			seen = append(seen, at)
			r.Key, r.At = base+strconv.Itoa(a.n), at
			out = append(out, r)
		}
		return true
	})
	return out
}

// memoDue returns a memo's due day at midnight in loc.
func memoDue(it *model.Item, loc *time.Location) (time.Time, bool) {
	m, ok := it.Meta.(*model.MemoMeta)
	if !ok || m.Due == "" {
		return time.Time{}, false
	}
	d, err := time.ParseInLocation(model.DateLayout, string(m.Due), loc)
	return d, err == nil
}

// MemoReminder returns the reminder of a memo's due date, at DayTime on
// that day, when it falls in [from, to).
func MemoReminder(it *model.Item, from, to time.Time, opt Options) (Reminder, bool) {
	if !opt.Memos || it.Type != model.TypeMemo || it.Archived || it.Deleted {
		return Reminder{}, false
	}
	day, ok := memoDue(it, opt.loc())
	if !ok {
		return Reminder{}, false
	}
	at := dayAt(day, opt.DayTime, opt.loc())
	if !in(at, from, to) {
		return Reminder{}, false
	}
	return Reminder{Key: "memo:" + it.ID + ":" + day.Format(model.DateLayout), Kind: Memo, At: at,
		Title: it.DisplayTitle(), When: day, AllDay: true, Ref: it.ID}, true
}

// OverdueReminders returns, for each day whose DayTime falls in [from, to),
// a reminder counting what was past due at the start of that day. due holds
// the due times of open tasks and memos (a day at its midnight in the local
// zone); the caller leaves out done tasks and archived memos.
func OverdueReminders(due []time.Time, from, to time.Time, opt Options) []Reminder {
	if !opt.Overdue {
		return nil
	}
	loc := opt.loc()
	var out []Reminder
	for day := dayAt(from, 0, loc); day.Before(to); day = day.AddDate(0, 0, 1) {
		at := dayAt(day, opt.DayTime, loc)
		if !in(at, from, to) {
			continue
		}
		n := 0
		for _, d := range due {
			if d.Before(day) {
				n++
			}
		}
		if n == 0 {
			continue
		}
		out = append(out, Reminder{Key: "overdue:" + day.Format(model.DateLayout), Kind: Overdue, At: at,
			Title: Plural(n, "thing past due", "things past due"), Count: n, Until: day.AddDate(0, 0, 1)})
	}
	return out
}

// Plural is "1 thing" or "3 things".
func Plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Sort orders reminders by time, then key.
func Sort(rs []Reminder) {
	slices.SortStableFunc(rs, func(a, b Reminder) int {
		if c := a.At.Compare(b.At); c != 0 {
			return c
		}
		return strings.Compare(a.Key, b.Key)
	})
}
