package davdoc

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"life/core/ical"
	"life/core/model"
)

// Options control writing.
type Options struct {
	Now  time.Time // for DTSTAMP, LAST-MODIFIED, COMPLETED, REV; zero = time.Now()
	Zone string    // IANA name for times typed without a zone in new properties; "" = UTC
	// CardVersion is the vCard version of new contacts: "4.0" (default) or
	// "3.0" when the address book holds 3.0 cards (section 5).
	CardVersion string
}

func (o Options) now() time.Time {
	if o.Now.IsZero() {
		return time.Now()
	}
	return o.Now
}

func (o Options) zone() string {
	if o.Zone == "" {
		return "UTC"
	}
	return o.Zone
}

func invalid(field, format string, args ...any) error {
	return &model.ValidationError{Field: field, Msg: fmt.Sprintf(format, args...)}
}

// Moods are the moods of a journal entry, worst to best (decision 0101).
var Moods = []string{"rough", "meh", "okay", "good", "great"}

// Statuses allowed per kind (RFC 5545 §3.8.1.11).
var statuses = map[Kind][]string{
	Event:   {"TENTATIVE", "CONFIRMED", "CANCELLED"},
	Task:    {"NEEDS-ACTION", "COMPLETED", "IN-PROCESS", "CANCELLED"},
	Journal: {"DRAFT", "FINAL", "CANCELLED"},
}

// normalize fills the zone of times typed without one: the zone the field
// had, else opt.Zone. It also applies all_day to an event's times.
func normalize(kind Kind, old Fields, f *Fields, opt Options) {
	fill := func(w, prev *When) *When {
		if w == nil || !w.HasTime || w.Zone != "" {
			return w
		}
		c := *w
		if prev != nil && prev.HasTime {
			c.Zone = prev.Zone // may stay "" for a floating time
		} else {
			c.Zone = opt.zone()
		}
		return &c
	}
	f.Start, f.End, f.Due, f.Date = fill(f.Start, old.Start), fill(f.End, old.End), fill(f.Due, old.Due), fill(f.Date, old.Date)
	if f.End != nil && f.End.HasTime && f.End.Zone == "" && f.Start != nil && old.End == nil {
		f.End.Zone = f.Start.Zone
	}
	// A start moved without touching the end moves the end too, so the
	// event keeps its length.
	if kind == Event && !eqWhen(old.Start, f.Start) && eqWhen(old.End, f.End) && old.Start != nil && f.Start != nil &&
		f.End != nil && old.Start.HasTime == f.Start.HasTime {
		f.End = shifted(f.End, old.Start, f.Start)
	}
	if kind == Event && f.AllDay {
		for _, w := range []**When{&f.Start, &f.End} {
			if *w != nil && (*w).HasTime {
				d := When{Year: (*w).Year, Month: (*w).Month, Day: (*w).Day}
				*w = &d
			}
		}
	}
}

// Validate checks the fields of an object of the given kind.
func Validate(kind Kind, f Fields) error {
	switch kind {
	case Event:
		if f.Start == nil {
			return invalid("start", "an event needs a start")
		}
		if !f.AllDay && !f.Start.HasTime {
			return invalid("all_day", "all_day is false but start has no time; give a time (2026-12-01 14:00) or set all_day: true")
		}
		if f.End != nil {
			if f.End.HasTime != f.Start.HasTime {
				return invalid("end", "start and end must both be dates or both have a time")
			}
			if endBefore(*f.End, *f.Start) {
				return invalid("end", "%s is before the start %s", f.End, f.Start)
			}
		}
		if f.RRule != nil && *f.RRule != "" {
			if err := ical.CheckRule(*f.RRule); err != nil {
				return invalid("rrule", "%v", err)
			}
		}
	case Task:
		if f.Priority != nil && (*f.Priority < 0 || *f.Priority > 9) {
			return invalid("priority", "%d: want 1 (highest) to 9 (lowest), or null", *f.Priority)
		}
		if f.Percent != nil && (*f.Percent < 0 || *f.Percent > 100) {
			return invalid("percent", "%d: want 0 to 100", *f.Percent)
		}
		if f.Start != nil && f.Due != nil && f.Start.HasTime == f.Due.HasTime && endBefore(*f.Due, *f.Start) {
			return invalid("due", "%s is before the start %s", f.Due, f.Start)
		}
	case Journal:
		if f.Date == nil {
			return invalid("date", "a journal entry needs a date")
		}
		if f.Mood != nil && *f.Mood != "" && !slices.Contains(Moods, *f.Mood) {
			return invalid("mood", "%q: want one of %s", *f.Mood, strings.Join(Moods, ", "))
		}
	case Contact:
		if f.Summary == nil || strings.TrimSpace(*f.Summary) == "" {
			return invalid("name", "a contact needs a name")
		}
		if f.Birthday != nil && f.Birthday.HasTime {
			return invalid("birthday", "a birthday is a date")
		}
	default:
		return fmt.Errorf("davdoc: unknown kind %q", kind)
	}
	if f.Status != nil && *f.Status != "" && kind != Contact && !slices.Contains(statuses[kind], *f.Status) {
		return invalid("status", "%q: want one of %s", *f.Status, strings.ToLower(strings.Join(statuses[kind], ", ")))
	}
	return nil
}

// endBefore compares two times of the same zone kind by wall clock, or by
// instant when both zones load.
func endBefore(end, start When) bool {
	if end.Zone != start.Zone {
		el, err1 := loadZone(end.Zone)
		sl, err2 := loadZone(start.Zone)
		if err1 == nil && err2 == nil && end.Zone != "" && start.Zone != "" {
			e := time.Date(end.Year, time.Month(end.Month), end.Day, end.Hour, end.Minute, end.Second, 0, el)
			s := time.Date(start.Year, time.Month(start.Month), start.Day, start.Hour, start.Minute, start.Second, 0, sl)
			return e.Before(s)
		}
	}
	return end.Wall().Before(start.Wall())
}

// Apply writes the fields that differ between old (the fields the user was
// shown) and f onto raw, and returns the new object. Every other line keeps
// its bytes; when nothing differs, raw comes back unchanged.
func Apply(raw string, kind Kind, old, f Fields, opt Options) (string, error) {
	normalize(kind, old, &f, opt)
	if err := Validate(kind, f); err != nil {
		return "", err
	}
	d, err := ical.ParseLines(raw)
	if err != nil {
		return "", err
	}
	n, err := main(d)
	if err != nil {
		return "", err
	}
	w := &writer{d: d, n: n, opt: opt, kind: kind}
	if kind == Contact {
		err = w.contact(old, f)
	} else {
		err = w.calendar(old, f)
	}
	if err != nil {
		return "", err
	}
	if !w.changed {
		return raw, nil
	}
	w.stamp()
	return d.String(), nil
}

type writer struct {
	d             *ical.Doc
	n             *ical.Node
	opt           Options
	kind          Kind
	changed       bool
	scheduleTouch bool // a change that clients track with SEQUENCE
}

func eqStr(a, b *string) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) ||
		(a == nil && b != nil && *b == "") || (b == nil && a != nil && *a == "")
}

func eqWhen(a, b *When) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

func eqInt(a, b *int) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

func (w *writer) setText(key string, old, v *string) {
	if eqStr(old, v) {
		return
	}
	w.changed = true
	if v == nil || *v == "" {
		w.n.Remove(key)
		return
	}
	w.n.Set(key, "", ical.EscapeText(*v))
}

func (w *writer) setRaw(key string, old, v *string) {
	if eqStr(old, v) {
		return
	}
	w.changed = true
	if v == nil || *v == "" {
		w.n.Remove(key)
		return
	}
	w.n.Set(key, "", *v)
}

func (w *writer) setInt(key string, old, v *int) {
	if eqInt(old, v) {
		return
	}
	w.changed = true
	if v == nil {
		w.n.Remove(key)
		return
	}
	w.n.Set(key, "", strconv.Itoa(*v))
}

// timeLine builds a DATE or DATE-TIME property and makes sure its zone is
// defined in the object.
func (w *writer) timeLine(key string, t When) (ical.Line, error) {
	if !t.HasTime {
		return ical.NewLine(key, ";VALUE=DATE", fmt.Sprintf("%04d%02d%02d", t.Year, t.Month, t.Day)), nil
	}
	v := t.Wall().Format("20060102T150405")
	switch t.Zone {
	case "":
		return ical.NewLine(key, "", v), nil
	case "UTC":
		return ical.NewLine(key, "", v+"Z"), nil
	}
	if err := ensureZone(w.d, t.Zone, w.opt.now()); err != nil {
		return ical.Line{}, err
	}
	return ical.NewLine(key, ";TZID="+ical.QuoteParam(t.Zone), v), nil
}

func (w *writer) setWhen(key string, old, v *When) error {
	if eqWhen(old, v) {
		return nil
	}
	w.changed, w.scheduleTouch = true, true
	if v == nil {
		w.n.Remove(key)
		return nil
	}
	l, err := w.timeLine(key, *v)
	if err != nil {
		return err
	}
	w.n.SetProps(key, []ical.Line{l})
	return nil
}

func (w *writer) setCategories(old, cats []string) {
	if slices.Equal(old, cats) {
		return
	}
	w.changed = true
	if len(cats) == 0 {
		w.n.Remove("CATEGORIES")
		return
	}
	w.n.SetProps("CATEGORIES", []ical.Line{ical.NewLine("CATEGORIES", "", ical.EscapeList(cats))})
}

func (w *writer) calendar(old, f Fields) error {
	w.setText("SUMMARY", old.Summary, f.Summary)
	w.setText("DESCRIPTION", &old.Body, &f.Body)
	switch w.kind {
	case Event:
		if err := w.eventTimes(old, f); err != nil {
			return err
		}
		w.setText("LOCATION", old.Location, f.Location)
		if !eqStr(old.RRule, f.RRule) {
			w.scheduleTouch = true
		}
		w.setRaw("RRULE", old.RRule, f.RRule)
		w.setStatus(old.Status, f.Status)
		w.setCategories(old.Categories, f.Categories)
		w.setParent(old.Parent, f.Parent)
	case Task:
		if err := w.setWhen("DUE", old.Due, f.Due); err != nil {
			return err
		}
		if err := w.setWhen("DTSTART", old.Start, f.Start); err != nil {
			return err
		}
		w.setInt("PRIORITY", old.Priority, f.Priority)
		percent := f.Percent
		if !eqStr(old.Status, f.Status) && f.Status != nil && *f.Status == "COMPLETED" && eqInt(old.Percent, f.Percent) {
			hundred := 100
			percent = &hundred
		}
		w.setInt("PERCENT-COMPLETE", old.Percent, percent)
		w.taskStatus(old.Status, f.Status)
		w.setCategories(old.Categories, f.Categories)
		w.setParent(old.Parent, f.Parent)
	case Journal:
		if err := w.setWhen("DTSTART", old.Date, f.Date); err != nil {
			return err
		}
		w.setRaw("X-LIFE-MOOD", old.Mood, f.Mood)
		w.setCategories(old.Categories, f.Categories)
	}
	return nil
}

// shifted moves w as far as the start moved: by instants when the times
// have zones (an end in the start's zone follows it into its new zone), by
// wall clock for dates and floating times.
func shifted(w, oldStart, newStart *When) *When {
	if w == nil || oldStart == nil || newStart == nil {
		return w
	}
	if w.HasTime && oldStart.HasTime && newStart.HasTime {
		e, ok1 := instant(*w)
		os, ok2 := instant(*oldStart)
		ns, ok3 := instant(*newStart)
		if ok1 && ok2 && ok3 {
			zone := w.Zone
			if w.Zone == oldStart.Zone {
				zone = newStart.Zone
			}
			m := FromTime(ns.Add(e.Sub(os)), true, zone)
			return &m
		}
	}
	t := w.Wall().Add(newStart.Wall().Sub(oldStart.Wall()))
	m := *w
	m.Year, m.Month, m.Day, m.Hour, m.Minute, m.Second = t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second()
	return &m
}

// instant is the moment a time names: floating times count as UTC (only
// differences between them matter here).
func instant(w When) (time.Time, bool) {
	loc := time.UTC
	if w.Zone != "" {
		l, err := loadZone(w.Zone)
		if err != nil {
			return time.Time{}, false
		}
		loc = l
	}
	return time.Date(w.Year, time.Month(w.Month), w.Day, w.Hour, w.Minute, w.Second, 0, loc), true
}

// eventTimes writes start and end. A DURATION is kept while the end only
// moves with the start; editing the end replaces it with DTEND.
func (w *writer) eventTimes(old, f Fields) error {
	if err := w.setWhen("DTSTART", old.Start, f.Start); err != nil {
		return err
	}
	if w.n.Prop("DURATION") != nil && eqWhen(shifted(old.End, old.Start, f.Start), f.End) &&
		old.Start != nil && f.Start != nil && old.Start.HasTime == f.Start.HasTime {
		return nil
	}
	if eqWhen(old.End, f.End) {
		return nil
	}
	w.changed, w.scheduleTouch = true, true
	w.n.Remove("DURATION")
	if f.End == nil {
		w.n.Remove("DTEND")
		return nil
	}
	e := *f.End
	if !e.HasTime {
		t := e.Wall().AddDate(0, 0, 1) // DTEND of an all-day event is exclusive
		e = When{Year: t.Year(), Month: int(t.Month()), Day: t.Day()}
	}
	l, err := w.timeLine("DTEND", e)
	if err != nil {
		return err
	}
	w.n.SetProps("DTEND", []ical.Line{l})
	return nil
}

func (w *writer) setStatus(old, v *string) {
	if !eqStr(old, v) {
		w.scheduleTouch = true
	}
	w.setRaw("STATUS", old, v)
}

// taskStatus writes STATUS; completing a task records when, reopening it
// removes that.
func (w *writer) taskStatus(old, v *string) {
	if eqStr(old, v) {
		return
	}
	w.setStatus(old, v)
	if v != nil && *v == "COMPLETED" {
		w.n.Set("COMPLETED", "", w.opt.now().UTC().Format("20060102T150405Z"))
	} else {
		w.n.Remove("COMPLETED")
	}
}

func (w *writer) setParent(old, v *string) {
	if eqStr(old, v) {
		return
	}
	w.changed = true
	var lines []ical.Line
	replaced := false
	for _, l := range w.n.Props("RELATED-TO") {
		if !isParent(l) {
			lines = append(lines, *l)
			continue
		}
		if !replaced && v != nil && *v != "" {
			lines = append(lines, ical.NewLine("RELATED-TO", "", ical.EscapeText(*v)))
			replaced = true
		}
	}
	if !replaced && v != nil && *v != "" {
		lines = append(lines, ical.NewLine("RELATED-TO", "", ical.EscapeText(*v)))
	}
	w.n.SetProps("RELATED-TO", lines)
}

// stamp records that the object changed: DTSTAMP and LAST-MODIFIED (or REV
// for a contact) are now, and SEQUENCE grows when times, recurrence or status
// changed.
func (w *writer) stamp() {
	now := w.opt.now().UTC()
	if w.kind == Contact {
		if w.n.Prop("REV") != nil {
			if w.version() == "3.0" {
				w.n.Set("REV", "", now.Format("2006-01-02T15:04:05Z"))
			} else {
				w.n.Set("REV", "", now.Format("20060102T150405Z"))
			}
		}
		return
	}
	stamp := now.Format("20060102T150405Z")
	w.n.Set("DTSTAMP", "", stamp)
	w.n.Set("LAST-MODIFIED", "", stamp)
	if w.scheduleTouch {
		if p := w.n.Prop("SEQUENCE"); p != nil {
			seq, _ := strconv.Atoi(strings.TrimSpace(p.Value))
			w.n.Set("SEQUENCE", "", strconv.Itoa(seq+1))
		}
	}
}

func (w *writer) version() string { return strings.TrimSpace(valueOf(w.n, "VERSION")) }

func (w *writer) contact(old, f Fields) error {
	w.setText("FN", old.Summary, f.Summary)
	if !eqStr(old.Given, f.Given) || !eqStr(old.Family, f.Family) {
		w.changed = true
		parts := make([]string, 5)
		if p := w.n.Prop("N"); p != nil {
			copy(parts, splitStructured(p.Value))
		}
		parts[0], parts[1] = deref(f.Family), deref(f.Given)
		w.n.Set("N", "", structured(parts))
	}
	if !eqStr(old.Org, f.Org) {
		w.changed = true
		var parts []string
		if p := w.n.Prop("ORG"); p != nil {
			parts = splitStructured(p.Value)
		}
		if len(parts) == 0 {
			parts = []string{""}
		}
		parts[0] = deref(f.Org)
		if strings.Join(parts, "") == "" {
			w.n.Remove("ORG")
		} else {
			w.n.Set("ORG", "", structured(parts))
		}
	}
	w.setText("TITLE", old.Title, f.Title)
	w.list("EMAIL", old.Emails, f.Emails, func(l *ical.Line) string { return l.Text() },
		func(v string) ical.Line { return ical.NewLine("EMAIL", "", ical.EscapeText(v)) })
	w.list("TEL", old.Phones, f.Phones, telValue, func(v string) ical.Line {
		if w.version() == "3.0" {
			return ical.NewLine("TEL", "", ical.EscapeText(v))
		}
		return ical.NewLine("TEL", ";VALUE=TEXT", ical.EscapeText(v))
	})
	w.setLabels("EMAIL", f.EmailLabels, func(l *ical.Line) string { return l.Text() })
	w.setLabels("TEL", f.PhoneLabels, telValue)
	w.list("URL", old.URLs, f.URLs, func(l *ical.Line) string { return l.Text() },
		func(v string) ical.Line { return ical.NewLine("URL", "", ical.EscapeText(v)) })
	w.addresses(old.Addresses, f.Addresses)
	if !eqWhen(old.Birthday, f.Birthday) {
		w.changed = true
		if f.Birthday == nil {
			w.n.Remove("BDAY")
		} else {
			w.n.Set("BDAY", "", w.bday(*f.Birthday))
		}
	}
	w.setCategories(old.Categories, f.Categories)
	w.setText("NOTE", &old.Body, &f.Body)
	if w.version() == "3.0" && w.n.Prop("N") == nil {
		w.n.Set("N", "", ";;;;") // required in vCard 3.0
		w.changed = true
	}
	return nil
}

func (w *writer) bday(b When) string {
	if b.Year == 0 {
		return fmt.Sprintf("--%02d%02d", b.Month, b.Day)
	}
	if w.version() == "3.0" {
		return fmt.Sprintf("%04d-%02d-%02d", b.Year, b.Month, b.Day)
	}
	return fmt.Sprintf("%04d%02d%02d", b.Year, b.Month, b.Day)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func structured(parts []string) string {
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = ical.EscapeText(p)
	}
	return strings.Join(out, ";")
}

// list rewrites a repeated property from a list of values: lines whose
// value stays keep their bytes and parameters (TYPE=work), removed ones go
// with the Apple label of their group, new ones are added after the last
// line of that property.
func (w *writer) list(name string, old, vals []string, value func(*ical.Line) string, build func(string) ical.Line) {
	if slices.Equal(old, vals) {
		return
	}
	w.changed = true
	want := map[string]int{}
	for _, v := range vals {
		want[v]++
	}
	kept := map[string]int{}
	var removedGroups []string
	entries := w.n.Entries[:0:0]
	last := -1
	for _, e := range w.n.Entries {
		if e.Prop != nil && e.Prop.Name == name {
			v := value(e.Prop)
			if kept[v] < want[v] {
				kept[v]++
				entries = append(entries, e)
				last = len(entries) - 1
				continue
			}
			if e.Prop.Group != "" {
				removedGroups = append(removedGroups, strings.ToUpper(e.Prop.Group))
			}
			continue
		}
		entries = append(entries, e)
	}
	// Drop the labels of removed grouped lines (item1.X-ABLabel).
	if len(removedGroups) > 0 {
		filtered := entries[:0:0]
		last = -1
		for _, e := range entries {
			if e.Prop != nil && e.Prop.Group != "" && slices.Contains(removedGroups, strings.ToUpper(e.Prop.Group)) &&
				strings.HasPrefix(e.Prop.Name, "X-") {
				continue
			}
			filtered = append(filtered, e)
			if e.Prop != nil && e.Prop.Name == name {
				last = len(filtered) - 1
			}
		}
		entries = filtered
	}
	var added []ical.Entry
	for _, v := range vals {
		if kept[v] > 0 {
			kept[v]--
			continue
		}
		l := build(v)
		added = append(added, ical.Entry{Prop: &l})
	}
	pos := last + 1
	if last < 0 {
		pos = propEnd(entries)
	}
	w.n.Entries = slices.Insert(entries, pos, added...)
}

// propEnd is the index after the last property line (before END and
// subcomponents).
func propEnd(entries []ical.Entry) int {
	pos := len(entries)
	for i, e := range entries {
		if e.Node != nil {
			return i
		}
	}
	return pos
}

func (w *writer) addresses(old, vals []Address) {
	if slices.Equal(old, vals) {
		return
	}
	key := func(a Address) string {
		return strings.Join([]string{a.Type, a.Pobox, a.Extended, a.Street, a.Locality, a.Region, a.Code, a.Country}, "\x00")
	}
	strs := make([]string, len(vals))
	byKey := map[string]Address{}
	for i, a := range vals {
		strs[i] = key(a)
		byKey[strs[i]] = a
	}
	oldStrs := make([]string, len(old))
	for i, a := range old {
		oldStrs[i] = key(a)
	}
	w.list("ADR", oldStrs, strs, func(l *ical.Line) string { return key(addressOf(l)) }, func(k string) ical.Line {
		a := byKey[k]
		params := ""
		if a.Type != "" {
			params = ";TYPE=" + ical.QuoteParam(a.Type)
		}
		return ical.NewLine("ADR", params, structured([]string{a.Pobox, a.Extended, a.Street, a.Locality, a.Region, a.Code, a.Country}))
	})
}

// New builds a new object of the given kind from fields, and returns its
// raw text and UID. Calendar objects get a UUID; contacts a urn:uuid UID.
func New(kind Kind, f Fields, opt Options) (raw, uid string, err error) {
	id := uuid.NewString()
	stamp := opt.now().UTC().Format("20060102T150405Z")
	var lines []string
	switch kind {
	case Contact:
		version := opt.CardVersion
		if version == "" {
			version = "4.0"
		}
		uid = "urn:uuid:" + id
		if version == "3.0" {
			uid = id
		}
		lines = []string{"BEGIN:VCARD", "VERSION:" + version, "PRODID:-//Life Suite//life//EN", "UID:" + uid,
			"REV:" + stamp, "END:VCARD"}
	case Event, Task, Journal:
		uid = id
		comp := string(kind.Component())
		lines = []string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Life Suite//life//EN", "BEGIN:" + comp,
			"UID:" + uid, "DTSTAMP:" + stamp, "CREATED:" + stamp, "END:" + comp, "END:VCALENDAR"}
	default:
		return "", "", fmt.Errorf("davdoc: unknown kind %q", kind)
	}
	skeleton := strings.Join(lines, "\r\n") + "\r\n"
	_, old, _, err := Extract(skeleton)
	if err != nil {
		return "", "", err
	}
	raw, err = Apply(skeleton, kind, old, f, opt)
	return raw, uid, err
}

// Href is the resource name for a new object with that UID.
func Href(kind Kind, uid string) string {
	name := strings.TrimPrefix(uid, "urn:uuid:")
	if kind == Contact {
		return name + ".vcf"
	}
	return name + ".ics"
}
