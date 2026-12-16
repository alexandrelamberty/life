package ical

import (
	"sort"
	"time"

	goical "github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"
)

// maxSteps bounds the occurrences generated for one object and one query, so
// that a rule like FREQ=SECONDLY cannot keep a request busy. A query that
// hits the bound sees the occurrences generated so far.
const maxSteps = 200_000

// Instance is one occurrence of a calendar component (or the component
// itself when it does not recur), with times shifted to the occurrence.
type Instance struct {
	Comp *goical.Component
	// Start is DTSTART of the occurrence; HasStart is false without DTSTART.
	Start    time.Time
	HasStart bool
	AllDay   bool // DTSTART is a DATE
	// End is the end per DTEND or DURATION. EndKind says which defined it.
	End     time.Time
	EndKind EndKind
	// Due is DUE of the occurrence (VTODO).
	Due     time.Time
	HasDue  bool
	DueDate bool // DUE is a DATE
	// RecurrenceID is set for occurrences of a recurring component.
	RecurrenceID time.Time
	Recurring    bool
}

// EndKind says how an instance's end was given.
type EndKind int

const (
	EndNone     EndKind = iota // neither DTEND nor DURATION
	EndDTEnd                   // DTEND (or a PERIOD RDATE)
	EndDuration                // DURATION
)

// Recurs reports whether the master component has an RRULE or RDATE.
func (o *Object) Recurs() bool {
	if o.Master == nil {
		return false
	}
	return o.Master.Props.Get(goical.PropRecurrenceRule) != nil || len(o.Master.Props[goical.PropRecurrenceDates]) > 0
}

// base is a component's own times, before any recurrence.
type base struct {
	start    Value
	hasStart bool
	end      Value // DTEND
	hasEnd   bool
	dur      duration
	hasDur   bool
	due      Value
	hasDue   bool
}

func (o *Object) base(c *goical.Component) base {
	var b base
	if p := c.Props.Get(goical.PropDateTimeStart); p != nil {
		b.start, _ = o.zones.value(p)
		b.hasStart = true
	}
	if p := c.Props.Get(goical.PropDateTimeEnd); p != nil {
		b.end, _ = o.zones.value(p)
		b.hasEnd = true
	} else if p := c.Props.Get(goical.PropDuration); p != nil {
		b.dur, _ = parseDuration(p.Value)
		b.hasDur = !b.dur.neg()
	}
	if p := c.Props.Get(goical.PropDue); p != nil {
		b.due, _ = o.zones.value(p)
		b.hasDue = true
	}
	return b
}

// instance places the component's times at a start, in absolute time.
// shift is the occurrence's wall-clock start (equal to b.start.Wall for the
// component itself).
func (b base) instance(c *goical.Component, wall time.Time, loc *time.Location) Instance {
	in := Instance{Comp: c}
	if !b.hasStart {
		if b.hasDue {
			in.Due, in.HasDue, in.DueDate = b.due.At(loc), true, b.due.Date
		}
		return in
	}
	sv := b.start
	sv.Wall = wall
	in.Start, in.HasStart, in.AllDay = sv.At(loc), true, sv.Date
	origStart := b.start.At(loc)
	switch {
	case b.hasEnd:
		// The same exact duration for every occurrence (RFC 5545 §3.8.5.3);
		// for dates, the same number of days.
		if sv.Date && b.end.Date {
			ev := sv
			ev.Wall = wall.AddDate(0, 0, int(b.end.Wall.Sub(b.start.Wall).Hours()/24))
			in.End = ev.At(loc)
		} else {
			in.End = in.Start.Add(b.end.At(loc).Sub(origStart))
		}
		in.EndKind = EndDTEnd
	case b.hasDur:
		ev := sv
		ev.Wall = b.dur.addTo(wall)
		in.End, in.EndKind = ev.At(loc), EndDuration
	}
	if b.hasDue {
		in.Due, in.HasDue, in.DueDate = in.Start.Add(b.due.At(loc).Sub(origStart)), true, b.due.Date
	}
	return in
}

// key identifies an occurrence for RECURRENCE-ID and EXDATE matching: the
// date for DATE values, the absolute time (floating read as UTC) otherwise.
func key(v Value) string {
	if v.Date {
		return v.Wall.Format("20060102")
	}
	return v.UTC().Format(time.RFC3339Nano)
}

// Instances calls fn for the occurrences of the object in start order of the
// master's recurrence set, then for the overrides, until fn returns false.
// Floating times and dates are read in loc (nil = UTC). The master's
// occurrences stop after the first one starting after until (zero = no
// bound, up to maxSteps). It returns false when it stopped at maxSteps.
func (o *Object) Instances(loc *time.Location, until time.Time, fn func(Instance) bool) (complete bool) {
	if loc == nil {
		loc = time.UTC
	}
	for _, c := range o.Overrides {
		b := o.base(c)
		in := b.instance(c, b.start.Wall, loc)
		if p := c.Props.Get(goical.PropRecurrenceID); p != nil {
			if rid, err := o.zones.value(p); err == nil {
				in.RecurrenceID, in.Recurring = rid.At(loc), true
			}
		}
		if !fn(in) {
			return true
		}
	}
	if o.Master == nil {
		return true
	}
	b := o.base(o.Master)
	if !o.Recurs() || !b.hasStart {
		fn(b.instance(o.Master, b.start.Wall, loc))
		return true
	}
	overridden := map[string]bool{}
	for _, c := range o.Overrides {
		if p := c.Props.Get(goical.PropRecurrenceID); p != nil {
			if rid, err := o.zones.value(p); err == nil {
				overridden[key(o.inStartZone(b.start, rid))] = true
				if rid.Date != b.start.Date {
					// A DATE override of a DATE-TIME master, or back: match by day.
					overridden[rid.Wall.Format("20060102")+"d"] = true
				}
			}
		}
	}
	excluded := map[string]bool{}
	for i := range o.Master.Props[goical.PropExceptionDates] {
		ps, _ := o.zones.values(&o.Master.Props[goical.PropExceptionDates][i])
		for _, p := range ps {
			if p.Date && !b.start.Date {
				excluded[p.Wall.Format("20060102")+"d"] = true
				continue
			}
			excluded[key(o.inStartZone(b.start, p.Value))] = true
		}
	}
	type rdate struct {
		wall time.Time
		end  *Value
		dur  *duration
	}
	var rdates []rdate
	for i := range o.Master.Props[goical.PropRecurrenceDates] {
		ps, _ := o.zones.values(&o.Master.Props[goical.PropRecurrenceDates][i])
		for _, p := range ps {
			rdates = append(rdates, rdate{wall: o.inStartZone(b.start, p.Value).Wall, end: p.End, dur: p.EndDur})
		}
	}
	sort.Slice(rdates, func(i, j int) bool { return rdates[i].wall.Before(rdates[j].wall) })

	next := o.ruleIterator(b)
	ruleWall, ruleOK := next()
	steps := 0
	var prev time.Time
	for steps < maxSteps {
		steps++
		var wall time.Time
		var rd *rdate
		switch {
		case ruleOK && (len(rdates) == 0 || !rdates[0].wall.Before(ruleWall)):
			wall = ruleWall
			ruleWall, ruleOK = next()
		case len(rdates) > 0:
			rd = &rdates[0]
			wall = rd.wall
			rdates = rdates[1:]
		default:
			return true
		}
		if steps > 1 && wall.Equal(prev) {
			continue // an RDATE that the rule also produces
		}
		prev = wall
		v := b.start
		v.Wall = wall
		if !until.IsZero() && v.At(loc).After(until) {
			return true
		}
		day := wall.Format("20060102") + "d"
		if excluded[key(v)] || excluded[day] || overridden[key(v)] || overridden[day] {
			continue
		}
		in := b.instance(o.Master, wall, loc)
		in.RecurrenceID, in.Recurring = in.Start, true
		if rd != nil && rd.end != nil {
			in.End, in.EndKind = rd.end.At(loc), EndDTEnd
		} else if rd != nil && rd.dur != nil {
			ev := v
			ev.Wall = rd.dur.addTo(wall)
			in.End, in.EndKind = ev.At(loc), EndDuration
		}
		if !fn(in) {
			return true
		}
	}
	return false
}

// inStartZone re-expresses v in the zone of the master's DTSTART, so that
// EXDATE and RDATE values in UTC or another zone line up with the rule's
// wall-clock occurrences.
func (o *Object) inStartZone(start, v Value) Value {
	if start.Date || v.Date || start.zone == nil || v.zone == nil {
		v.zone = start.zone
		return v
	}
	v.Wall = start.zone.toWall(v.zone.toUTC(v.Wall))
	v.zone = start.zone
	return v
}

// ruleIterator returns the wall-clock occurrences of the master's RRULE, or
// only DTSTART when there is no rule.
func (o *Object) ruleIterator(b base) func() (time.Time, bool) {
	p := o.Master.Props.Get(goical.PropRecurrenceRule)
	if p == nil {
		done := false
		return func() (time.Time, bool) {
			if done {
				return time.Time{}, false
			}
			done = true
			return b.start.Wall, true
		}
	}
	opt, err := parseRule(p.Value)
	if err != nil {
		return func() (time.Time, bool) { return time.Time{}, false }
	}
	opt.Dtstart = b.start.Wall
	if !opt.Until.IsZero() {
		switch {
		case b.start.Date:
			// UNTIL bounds dates by day.
			u := opt.Until
			opt.Until = time.Date(u.Year(), u.Month(), u.Day(), 23, 59, 59, 0, time.UTC)
		case untilIsUTC(p.Value) && b.start.zone != nil:
			opt.Until = b.start.zone.toWall(opt.Until)
		}
	}
	// DTSTART is the first occurrence even when the rule does not produce
	// it (RFC 5545 §3.8.5.3).
	it := ruleIter(*opt)
	w0, ok0 := it()
	state := 0 // 0: nothing returned, 1: w0 pending, 2: iterating
	return func() (time.Time, bool) {
		switch state {
		case 0:
			if !ok0 || !w0.Equal(b.start.Wall) {
				state = 1
				return b.start.Wall, true
			}
			state = 2
			return w0, ok0
		case 1:
			state = 2
			return w0, ok0
		}
		return it()
	}
}

// ruleIter returns the occurrences of a rule, or none when rrule-go refuses
// it or panics on it.
func ruleIter(opt rrule.ROption) (next func() (time.Time, bool)) {
	none := func() (time.Time, bool) { return time.Time{}, false }
	defer func() {
		if recover() != nil {
			next = none
		}
	}()
	r, err := rrule.NewRRule(opt)
	if err != nil {
		return none
	}
	return safeIterator(r.Iterator())
}

// safeIterator ends the iteration where rrule-go panics, which it does on
// some rules that are valid but have no occurrences (BYDAY=10FR in a monthly
// rule). A stored object must never take a request down.
func safeIterator(next func() (time.Time, bool)) func() (time.Time, bool) {
	done := false
	return func() (t time.Time, ok bool) {
		if done {
			return time.Time{}, false
		}
		defer func() {
			if recover() != nil {
				done, t, ok = true, time.Time{}, false
			}
		}()
		t, ok = next()
		if !ok {
			done = true
		}
		return t, ok
	}
}
