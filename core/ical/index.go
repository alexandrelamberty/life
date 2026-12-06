package ical

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
	"time"

	goical "github.com/emersion/go-ical"
	"github.com/emersion/go-vcard"

	"life/core/model"
)

// ETag returns the entity tag of a raw object: its SHA-256, quoted (section 7,
// write rule 5).
func ETag(raw []byte) string {
	sum := sha256.Sum256(raw)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

// floatMargin widens the bounds of floating times and dates, which are read
// in the query's time zone: every UTC offset in use lies within ±14 hours.
const floatMargin = 14 * time.Hour

// maxIndexInstances bounds the occurrences counted to find the end of a
// finite rule. A longer rule is indexed as infinite, which only makes the
// coarse filter less selective.
const maxIndexInstances = 50_000

// Index fills the identity and index fields of d from the object: UID,
// Component and the columns that section 6 re-extracts on every write.
//
// DTStart and DTEnd are the bounds of the object's time span as RFC 4791
// §9.9 reads it, for the coarse SQL filter of section 7: nil means unbounded
// on that side. For a recurring object they bound the first occurrence (and
// any override) and RRuleUntil bounds the last occurrence; nil means the
// rule never ends. Floating times and dates are widened by 14 hours.
func (o *Object) Index(d *model.DavObject) {
	d.UID = o.UID
	d.Component = o.Component
	d.Summary, d.DTStart, d.DTEnd, d.AllDay = nil, nil, nil, nil
	d.HasRRule, d.RRuleUntil = false, nil
	d.Due, d.Status, d.Priority, d.Completed = nil, nil, nil, nil
	d.Categories, d.Emails, d.Phones = nil, nil, nil
	if o.Component == model.CompCard {
		o.indexCard(d)
		return
	}
	c := o.first()
	if s := text(c, goical.PropSummary); s != "" {
		d.Summary = &s
	}
	b := o.base(c)
	if b.hasStart {
		allDay := b.start.Date
		d.AllDay = &allDay
	}
	if b.hasDue {
		d.Due = ts(b.due.UTC())
	}
	if s := strings.ToUpper(propValue(c, goical.PropStatus)); s != "" {
		d.Status = &s
	}
	if p := propValue(c, goical.PropPriority); p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			d.Priority = &n
		}
	}
	if t, ok := absProp(c, goical.PropCompleted); ok {
		d.Completed = ts(t)
	}
	d.Categories = categories(c)
	o.indexSpan(d)
}

func (o *Object) indexSpan(d *model.DavObject) {
	floating := false
	for _, c := range o.Components() {
		b := o.base(c)
		if b.hasStart && b.start.Floating() || b.hasDue && b.due.Floating() {
			floating = true
		}
	}
	var lo, hi, until time.Time
	var loSet, hiSet, loInf, hiInf bool
	extend := func(s span) {
		switch {
		case s.loInf:
			loInf = true
		case !loSet || s.lo.Before(lo):
			lo, loSet = s.lo, true
		}
		switch {
		case s.hiInf:
			hiInf = true
		case !hiSet || s.hi.After(hi):
			hi, hiSet = s.hi, true
		}
	}
	recurs := o.Recurs()
	d.HasRRule = recurs
	untilInf := recurs && o.ruleInfinite()
	firstOfMaster := true
	count := 0
	// Master occurrences arrive in start order, so the first is the earliest.
	complete := o.Instances(time.UTC, time.Time{}, func(in Instance) bool {
		s := spanOf(in)
		if !recurs || in.Comp != o.Master {
			extend(s)
			return true
		}
		if firstOfMaster {
			extend(s)
			firstOfMaster = false
		}
		if untilInf {
			return false
		}
		count++
		if s.hiInf {
			untilInf = true
			return false
		}
		if until.IsZero() || s.hi.After(until) {
			until = s.hi
		}
		return count < maxIndexInstances
	})
	if recurs && (!complete || count >= maxIndexInstances) {
		untilInf = true
	}
	widen := time.Duration(0)
	if floating {
		widen = floatMargin
	}
	if loSet && !loInf {
		d.DTStart = ts(lo.Add(-widen))
	}
	if hiSet && !hiInf {
		d.DTEnd = ts(hi.Add(widen))
	}
	if recurs && !untilInf && !until.IsZero() {
		d.RRuleUntil = ts(until.Add(widen))
	}
}

// ruleInfinite reports whether the master's RRULE has neither COUNT nor
// UNTIL.
func (o *Object) ruleInfinite() bool {
	p := o.Master.Props.Get(goical.PropRecurrenceRule)
	if p == nil {
		return false
	}
	opt, err := parseRule(p.Value)
	return err == nil && opt.Count == 0 && opt.Until.IsZero()
}

// span is the interval an occurrence can match a time range in.
type span struct {
	lo, hi       time.Time
	loInf, hiInf bool
}

func spanOf(in Instance) span {
	c := in.Comp
	switch c.Name {
	case goical.CompEvent, goical.CompJournal:
		if !in.HasStart {
			return span{loInf: true, hiInf: true}
		}
		s := span{lo: in.Start, hi: in.Start}
		if in.EndKind != EndNone && in.End.After(in.Start) {
			s.hi = in.End
		} else if in.AllDay {
			s.hi = in.Start.Add(24 * time.Hour)
		}
		return s
	case goical.CompToDo:
		var ts []time.Time
		switch {
		case in.HasStart:
			ts = append(ts, in.Start)
			if in.EndKind != EndNone {
				ts = append(ts, in.End)
			}
			if in.HasDue {
				ts = append(ts, in.Due)
			}
		case in.HasDue:
			ts = append(ts, in.Due)
		default:
			completed, hasCompleted := absProp(c, goical.PropCompleted)
			created, hasCreated := absProp(c, goical.PropCreated)
			if hasCompleted {
				ts = append(ts, completed)
			}
			if hasCreated {
				ts = append(ts, created)
			}
			if hasCreated && !hasCompleted {
				return span{lo: created, hiInf: true}
			}
		}
		if len(ts) == 0 {
			return span{loInf: true, hiInf: true}
		}
		sort.Slice(ts, func(i, j int) bool { return ts[i].Before(ts[j]) })
		return span{lo: ts[0], hi: ts[len(ts)-1]}
	}
	return span{loInf: true, hiInf: true}
}

func categories(c *goical.Component) []string {
	var out []string
	seen := map[string]bool{}
	for i := range c.Props[goical.PropCategories] {
		for _, v := range splitText(c.Props[goical.PropCategories][i].Value) {
			v = strings.TrimSpace(v)
			if v != "" && !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	return out
}

func (o *Object) indexCard(d *model.DavObject) {
	fn := strings.TrimSpace(o.Card.PreferredValue(vcard.FieldFormattedName))
	if fn == "" {
		if n := o.Card.Name(); n != nil {
			fn = strings.TrimSpace(strings.Join(strings.Fields(n.GivenName+" "+n.FamilyName), " "))
		}
	}
	if fn == "" {
		fn = strings.TrimSpace(o.Card.PreferredValue(vcard.FieldOrganization))
	}
	if fn != "" {
		d.Summary = &fn
	}
	for _, f := range o.Card[vcard.FieldEmail] {
		if v := strings.TrimPrefix(strings.TrimSpace(f.Value), "mailto:"); v != "" {
			d.Emails = append(d.Emails, v)
		}
	}
	for _, f := range o.Card[vcard.FieldTelephone] {
		if v := strings.TrimPrefix(strings.TrimSpace(f.Value), "tel:"); v != "" {
			d.Phones = append(d.Phones, v)
		}
	}
	seen := map[string]bool{}
	for _, f := range o.Card[vcard.FieldCategories] {
		for _, v := range strings.Split(f.Value, ",") {
			if v = strings.TrimSpace(v); v != "" && !seen[v] {
				seen[v] = true
				d.Categories = append(d.Categories, v)
			}
		}
	}
}

func ts(t time.Time) *model.Timestamp {
	return &model.Timestamp{Time: t.UTC().Truncate(time.Millisecond)}
}

// Description returns the DESCRIPTION of the master (or first override),
// unescaped: a journal's Markdown body (D9).
func (o *Object) Description() string {
	if o.Calendar == nil {
		return ""
	}
	return text(o.first(), goical.PropDescription)
}
