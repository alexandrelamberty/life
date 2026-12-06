package ical

import (
	"fmt"
	"strings"
	"time"

	goical "github.com/emersion/go-ical"
)

// TimeRange is a CALDAV:time-range. A zero Start or End is unbounded.
type TimeRange struct {
	Start, End time.Time
}

func (r TimeRange) startBefore(t time.Time, inclusive bool) bool {
	if r.Start.IsZero() {
		return true
	}
	if inclusive {
		return !r.Start.After(t)
	}
	return r.Start.Before(t)
}

func (r TimeRange) endAfter(t time.Time, inclusive bool) bool {
	if r.End.IsZero() {
		return true
	}
	if inclusive {
		return !r.End.Before(t)
	}
	return r.End.After(t)
}

// TextMatch is a CALDAV:text-match or CARDDAV:text-match.
type TextMatch struct {
	Text      string
	Collation string // "" = the protocol's default
	Negate    bool
	MatchType string // CardDAV only: equals, contains (default), starts-with, ends-with
}

// Collations.
const (
	CollationASCII   = "i;ascii-casemap"
	CollationOctet   = "i;octet"
	CollationUnicode = "i;unicode-casemap"
)

// ErrCollation is returned for an unsupported collation (precondition
// supported-collation).
type ErrCollation string

func (e ErrCollation) Error() string { return fmt.Sprintf("unsupported collation %q", string(e)) }

// Match tests value against the text match. def is the default collation.
func (m TextMatch) Match(value, def string) (bool, error) {
	coll := m.Collation
	if coll == "" {
		coll = def
	}
	var v, t string
	switch coll {
	case CollationOctet:
		v, t = value, m.Text
	case CollationASCII:
		v, t = asciiLower(value), asciiLower(m.Text)
	case CollationUnicode:
		v, t = strings.ToLower(value), strings.ToLower(m.Text)
	default:
		return false, ErrCollation(coll)
	}
	var ok bool
	switch m.MatchType {
	case "", "contains":
		ok = strings.Contains(v, t)
	case "equals":
		ok = v == t
	case "starts-with":
		ok = strings.HasPrefix(v, t)
	case "ends-with":
		ok = strings.HasSuffix(v, t)
	default:
		return false, fmt.Errorf("unsupported match-type %q", m.MatchType)
	}
	return ok != m.Negate, nil
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// CompFilter is a CALDAV:comp-filter.
type CompFilter struct {
	Name         string
	IsNotDefined bool
	TimeRange    *TimeRange
	Props        []PropFilter
	Comps        []CompFilter
}

// PropFilter is a CALDAV:prop-filter.
type PropFilter struct {
	Name         string
	IsNotDefined bool
	TimeRange    *TimeRange
	TextMatch    *TextMatch
	Params       []ParamFilter
}

// ParamFilter is a CALDAV:param-filter.
type ParamFilter struct {
	Name         string
	IsNotDefined bool
	TextMatch    *TextMatch
}

// MatchCalendar evaluates a calendar-query filter (its top comp-filter is
// VCALENDAR) on a calendar object. Floating times are read in loc (the
// collection's calendar-timezone, or UTC).
func (o *Object) MatchCalendar(f CompFilter, loc *time.Location) (bool, error) {
	if o.Calendar == nil {
		return false, nil
	}
	if !strings.EqualFold(f.Name, goical.CompCalendar) {
		return false, nil
	}
	if f.IsNotDefined {
		return false, nil
	}
	return o.matchComp(o.Calendar.Component, f, loc, true)
}

// matchComp tests f against c, whose name already matches f.Name.
func (o *Object) matchComp(c *goical.Component, f CompFilter, loc *time.Location, top bool) (bool, error) {
	if f.TimeRange != nil && !top {
		ok, err := o.compInRange(c, *f.TimeRange, loc)
		if err != nil || !ok {
			return false, err
		}
	}
	for _, pf := range f.Props {
		ok, err := o.matchProp(c, pf, loc)
		if err != nil || !ok {
			return false, err
		}
	}
	for _, cf := range f.Comps {
		var found bool
		for _, child := range c.Children {
			if !strings.EqualFold(child.Name, cf.Name) {
				continue
			}
			if cf.IsNotDefined {
				found = true
				break
			}
			ok, err := o.matchComp(child, cf, loc, false)
			if err != nil {
				return false, err
			}
			if ok {
				found = true
				break
			}
		}
		if found == cf.IsNotDefined {
			return false, nil
		}
	}
	return true, nil
}

func (o *Object) matchProp(c *goical.Component, f PropFilter, loc *time.Location) (bool, error) {
	props := c.Props.Values(strings.ToUpper(f.Name))
	if f.IsNotDefined {
		return len(props) == 0, nil
	}
	if len(props) == 0 {
		return false, nil
	}
	for i := range props {
		ok, err := o.matchOneProp(&props[i], f, loc)
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

func (o *Object) matchOneProp(p *goical.Prop, f PropFilter, loc *time.Location) (bool, error) {
	if f.TimeRange != nil {
		vs, err := o.zones.values(p)
		if err != nil {
			return false, nil
		}
		hit := false
		for _, v := range vs {
			t := v.At(loc)
			if f.TimeRange.startBefore(t, true) && f.TimeRange.endAfter(t, false) {
				hit = true
				break
			}
		}
		if !hit {
			return false, nil
		}
	}
	if f.TextMatch != nil {
		// Multi-valued properties match when one of their values does.
		vals := []string{unescape(p.Value)}
		if listProps[p.Name] {
			vals = splitText(p.Value)
		}
		hit := false
		for _, v := range vals {
			ok, err := f.TextMatch.Match(v, CollationASCII)
			if err != nil {
				return false, err
			}
			if ok {
				hit = true
				break
			}
		}
		if !hit {
			return false, nil
		}
	}
	for _, pf := range f.Params {
		vals := p.Params.Values(strings.ToUpper(pf.Name))
		if pf.IsNotDefined {
			if len(vals) > 0 {
				return false, nil
			}
			continue
		}
		if len(vals) == 0 {
			return false, nil
		}
		if pf.TextMatch != nil {
			hit := false
			for _, v := range vals {
				ok, err := pf.TextMatch.Match(v, CollationASCII)
				if err != nil {
					return false, err
				}
				if ok {
					hit = true
					break
				}
			}
			if !hit {
				return false, nil
			}
		}
	}
	return true, nil
}

// listProps are the TEXT properties that hold comma-separated values.
var listProps = map[string]bool{goical.PropCategories: true, goical.PropResources: true}

// compInRange applies the time-range rules of RFC 4791 §9.9 to a component
// and, for the resource's main components, to every occurrence.
func (o *Object) compInRange(c *goical.Component, r TimeRange, loc *time.Location) (bool, error) {
	if c.Name != string(o.Component) {
		// A nested component (VALARM) or a VTIMEZONE: only alarms have a
		// time-range rule, which needs the parent's occurrences; not
		// supported (decision 0022).
		return false, nil
	}
	hit := false
	o.Instances(loc, r.End, func(in Instance) bool {
		// The filter on c applies to c's own occurrences; matchComp tries
		// every component of the resource.
		if in.Comp == c && InstanceInRange(in, r) {
			hit = true
			return false
		}
		return true
	})
	return hit, nil
}

// InstanceInRange applies RFC 4791 §9.9 to one occurrence.
func InstanceInRange(in Instance, r TimeRange) bool {
	c := in.Comp
	switch c.Name {
	case goical.CompEvent:
		if !in.HasStart {
			return false
		}
		switch {
		case in.EndKind != EndNone && in.End.After(in.Start):
			return r.startBefore(in.End, false) && r.endAfter(in.Start, false)
		case in.EndKind != EndNone:
			// DTEND = DTSTART or DURATION zero.
			return r.startBefore(in.Start, true) && r.endAfter(in.Start, false)
		case in.AllDay:
			return r.startBefore(in.Start.Add(24*time.Hour), false) && r.endAfter(in.Start, false)
		default:
			return r.startBefore(in.Start, true) && r.endAfter(in.Start, false)
		}
	case goical.CompToDo:
		return todoInRange(in, r)
	case goical.CompJournal:
		if !in.HasStart {
			return false
		}
		if in.AllDay {
			return r.startBefore(in.Start.Add(24*time.Hour), false) && r.endAfter(in.Start, false)
		}
		return r.startBefore(in.Start, true) && r.endAfter(in.Start, false)
	}
	return false
}

func todoInRange(in Instance, r TimeRange) bool {
	c := in.Comp
	switch {
	case in.HasStart && in.EndKind == EndDuration:
		// The table of §9.9 reads DURATION; the end is DTSTART+DURATION.
		return r.startBefore(in.End, true) && (r.endAfter(in.Start, false) || r.endAfter(in.End, true))
	case in.HasStart && in.HasDue:
		return (r.startBefore(in.Due, false) || r.startBefore(in.Start, true)) &&
			(r.endAfter(in.Start, false) || r.endAfter(in.Due, true))
	case in.HasStart:
		return r.startBefore(in.Start, true) && r.endAfter(in.Start, false)
	case in.HasDue:
		return r.startBefore(in.Due, false) && r.endAfter(in.Due, true)
	}
	completed, hasCompleted := absProp(c, goical.PropCompleted)
	created, hasCreated := absProp(c, goical.PropCreated)
	switch {
	case hasCompleted && hasCreated:
		return (r.startBefore(created, true) || r.startBefore(completed, true)) &&
			(r.endAfter(created, true) || r.endAfter(completed, true))
	case hasCompleted:
		return r.startBefore(completed, true) && r.endAfter(completed, true)
	case hasCreated:
		return r.endAfter(created, false)
	}
	return true
}

// absProp reads a UTC DATE-TIME property such as COMPLETED or CREATED.
func absProp(c *goical.Component, name string) (time.Time, bool) {
	p := c.Props.Get(name)
	if p == nil {
		return time.Time{}, false
	}
	v, err := parseValue(strings.TrimSpace(p.Value), strings.ToUpper(p.Params.Get(goical.ParamValue)), utcZone{})
	if err != nil {
		return time.Time{}, false
	}
	return v.UTC(), true
}
