// Package davdoc edits events, tasks, journal entries and contacts as Life
// Markdown (spec section 10, "DAV objects in the editor"). An object's
// mapped properties become frontmatter fields and its DESCRIPTION (NOTE for
// contacts) the body. Saving changes only the properties whose field
// changed; every other line keeps its bytes (D2, decision 0026).
package davdoc

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"life/core/ical"
	"life/core/model"
)

// Kind is what an object is to the user.
type Kind string

const (
	Event   Kind = "event"
	Task    Kind = "task"
	Journal Kind = "journal"
	Contact Kind = "contact"
)

// KindOf maps a component to its kind.
func KindOf(c model.Component) Kind {
	return map[model.Component]Kind{model.CompEvent: Event, model.CompTodo: Task,
		model.CompJournal: Journal, model.CompCard: Contact}[c]
}

// Component maps a kind to its component.
func (k Kind) Component() model.Component {
	return map[Kind]model.Component{Event: model.CompEvent, Task: model.CompTodo,
		Journal: model.CompJournal, Contact: model.CompCard}[k]
}

// When is a date or a date-time as written in an object: a wall-clock time
// with the name of its zone. Zone is "" for a floating time, "UTC", or a
// TZID (an IANA name, or whatever the object's VTIMEZONE calls itself).
type When struct {
	Year, Month, Day     int
	Hour, Minute, Second int
	HasTime              bool
	Zone                 string
}

// String is the form shown in documents: 2026-12-01, 2026-12-01 14:00,
// 2026-12-01 14:00:30 Europe/Brussels.
func (w When) String() string {
	if w.Year == 0 && !w.HasTime {
		return fmt.Sprintf("--%02d-%02d", w.Month, w.Day) // a birthday without a year
	}
	s := fmt.Sprintf("%04d-%02d-%02d", w.Year, w.Month, w.Day)
	if !w.HasTime {
		return s
	}
	s += fmt.Sprintf(" %02d:%02d", w.Hour, w.Minute)
	if w.Second != 0 {
		s += fmt.Sprintf(":%02d", w.Second)
	}
	if w.Zone != "" {
		s += " " + w.Zone
	}
	return s
}

// Wall returns the wall-clock time (in time.UTC, ignoring the zone).
func (w When) Wall() time.Time {
	return time.Date(w.Year, time.Month(w.Month), w.Day, w.Hour, w.Minute, w.Second, 0, time.UTC)
}

// FromTime converts a time to a When in the given zone name ("" = floating,
// "UTC", or an IANA name; t is converted when the name loads).
func FromTime(t time.Time, hasTime bool, zone string) When {
	if hasTime && zone != "" {
		if loc, err := loadZone(zone); err == nil {
			t = t.In(loc)
		}
	}
	w := When{Year: t.Year(), Month: int(t.Month()), Day: t.Day(), HasTime: hasTime}
	if hasTime {
		w.Hour, w.Minute, w.Second, w.Zone = t.Hour(), t.Minute(), t.Second(), zone
	}
	return w
}

func loadZone(name string) (*time.Location, error) {
	if name == "UTC" {
		return time.UTC, nil
	}
	return time.LoadLocation(name)
}

// ParseWhen reads the document form (see String). A time without a zone
// has Zone "".
func ParseWhen(s string) (When, error) {
	f := strings.Fields(strings.TrimSpace(s))
	bad := func() (When, error) {
		return When{}, fmt.Errorf("%q: want 2026-12-01, or 2026-12-01 14:00 with an optional time zone such as Europe/Brussels or UTC", s)
	}
	if len(f) == 0 || len(f) > 3 {
		return bad()
	}
	if md, ok := strings.CutPrefix(f[0], "--"); ok && len(f) == 1 {
		t, err := time.Parse("01-02", md)
		if err != nil {
			return bad()
		}
		return When{Month: int(t.Month()), Day: t.Day()}, nil
	}
	// 2026-12-01T14:00 is accepted too.
	if d, t, ok := strings.Cut(f[0], "T"); ok && len(f) < 3 {
		f = append([]string{d, t}, f[1:]...)
	}
	d, err := time.Parse("2006-01-02", f[0])
	if err != nil {
		return bad()
	}
	w := When{Year: d.Year(), Month: int(d.Month()), Day: d.Day()}
	if len(f) == 1 {
		return w, nil
	}
	var t time.Time
	if t, err = time.Parse("15:04:05", f[1]); err != nil {
		if t, err = time.Parse("15:04", f[1]); err != nil {
			return bad()
		}
	}
	w.Hour, w.Minute, w.Second, w.HasTime = t.Hour(), t.Minute(), t.Second(), true
	if len(f) == 3 {
		w.Zone = f[2]
		if strings.EqualFold(w.Zone, "Z") || strings.EqualFold(w.Zone, "UTC") {
			w.Zone = "UTC"
		}
	}
	return w, nil
}

// whenOf reads a DATE or DATE-TIME property line.
func whenOf(l *ical.Line) (*When, error) {
	if l == nil {
		return nil, nil
	}
	v := strings.TrimSpace(l.Value)
	if i := strings.IndexByte(v, ','); i >= 0 {
		v = v[:i] // a list (RDATE-like): the first value
	}
	var w When
	switch {
	case len(v) == 8:
		t, err := time.Parse("20060102", v)
		if err != nil {
			return nil, fmt.Errorf("%s: %q is not a date", l.Name, v)
		}
		w = When{Year: t.Year(), Month: int(t.Month()), Day: t.Day()}
	default:
		utc := strings.HasSuffix(v, "Z")
		t, err := time.Parse("20060102T150405", strings.TrimSuffix(v, "Z"))
		if err != nil {
			return nil, fmt.Errorf("%s: %q is not a date-time", l.Name, v)
		}
		w = When{Year: t.Year(), Month: int(t.Month()), Day: t.Day(), Hour: t.Hour(), Minute: t.Minute(),
			Second: t.Second(), HasTime: true}
		if utc {
			w.Zone = "UTC"
		} else if tz, ok := l.Param("TZID"); ok {
			w.Zone = tz
		}
	}
	return &w, nil
}

// Address is a vCard ADR, as a map in the document.
type Address struct {
	Type     string `json:"type,omitempty"` // TYPE parameter: home, work, …
	Street   string `json:"street,omitempty"`
	Locality string `json:"locality,omitempty"`
	Region   string `json:"region,omitempty"`
	Code     string `json:"code,omitempty"`
	Country  string `json:"country,omitempty"`
	// Pobox and Extended are kept but rarely used.
	Pobox    string `json:"pobox,omitempty"`
	Extended string `json:"extended,omitempty"`
}

// Fields are the editable fields of one object. Which ones apply depends on
// the kind (section 10 table); the others stay zero.
type Fields struct {
	Summary    *string // SUMMARY; FN for contacts (shown as "name")
	Start      *When   // DTSTART (events, tasks)
	End        *When   // events: DTEND, inclusive last day when all-day
	Due        *When   // tasks
	Date       *When   // journals: DTSTART
	AllDay     bool    // events: start has no time
	Location   *string
	RRule      *string
	Status     *string // upper case
	Priority   *int    // 1–9; nil = undefined (0)
	Percent    *int    // 0–100
	Categories []string
	// Parent is the UID a RELATED-TO (RELTYPE=PARENT) names: a task's parent
	// (decision 0100), or the task an event blocks time for (key "task",
	// decision 0103).
	Parent *string
	// Mood is a journal entry's mood, one of Moods, in an X-LIFE-MOOD line
	// (decision 0101).
	Mood *string

	Given, Family, Org, Title *string // contacts
	Emails, Phones            []string
	// EmailLabels and PhoneLabels give the type and preference of each
	// e-mail address and phone number, by value (decision 0102). Writing,
	// nil keeps every line's label, and a value not in the map keeps its
	// own; replace the map rather than change it, as copies of Fields
	// share it. The Life Markdown document has no labels.
	EmailLabels, PhoneLabels map[string]Label
	URLs                     []string // URL lines: websites
	Addresses                []Address
	Birthday                 *When

	Body string // DESCRIPTION; NOTE for contacts
}

// Notes are facts about an object the user should know before editing it.
type Notes struct {
	Overrides int    // recurring event exceptions (RECURRENCE-ID components)
	Alarms    int    // VALARMs on the main component
	Version   string // vCard VERSION
}

// main returns the component the fields come from: the event, task or
// journal without RECURRENCE-ID (else the first one), or the vCard.
func main(d *ical.Doc) (*ical.Node, error) {
	if d.Root.Name == "VCARD" {
		return d.Root, nil
	}
	var first *ical.Node
	for _, c := range d.Root.Children("") {
		if c.Name != "VEVENT" && c.Name != "VTODO" && c.Name != "VJOURNAL" {
			continue
		}
		if c.Prop("RECURRENCE-ID") == nil {
			return c, nil
		}
		if first == nil {
			first = c
		}
	}
	if first == nil {
		return nil, fmt.Errorf("no event, task or journal entry in the object")
	}
	return first, nil
}

func text(n *ical.Node, key string) *string {
	if p := n.Prop(key); p != nil {
		s := p.Text()
		return &s
	}
	return nil
}

func intProp(n *ical.Node, key string) *int {
	if p := n.Prop(key); p != nil {
		if v, err := strconv.Atoi(strings.TrimSpace(p.Value)); err == nil {
			return &v
		}
	}
	return nil
}

// categories lists every CATEGORIES value, in order, without duplicates.
func categories(n *ical.Node) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range n.Props("CATEGORIES") {
		for _, c := range ical.SplitList(p.Value) {
			if c = strings.TrimSpace(c); c != "" && !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out
}

// parentLines are the RELATED-TO lines naming a parent (RELTYPE=PARENT is
// the default).
func isParent(l *ical.Line) bool {
	rt, ok := l.Param("RELTYPE")
	return !ok || strings.EqualFold(rt, "PARENT")
}

// parentOf is the UID the first RELATED-TO naming a parent holds, or nil.
func parentOf(n *ical.Node) *string {
	for _, p := range n.Props("RELATED-TO") {
		if isParent(p) {
			v := strings.TrimSpace(p.Value)
			return &v
		}
	}
	return nil
}

// Extract reads the fields of an object.
func Extract(raw string) (Kind, Fields, Notes, error) {
	d, err := ical.ParseLines(raw)
	if err != nil {
		return "", Fields{}, Notes{}, err
	}
	n, err := main(d)
	if err != nil {
		return "", Fields{}, Notes{}, err
	}
	var f Fields
	var notes Notes
	kind := map[string]Kind{"VEVENT": Event, "VTODO": Task, "VJOURNAL": Journal, "VCARD": Contact}[n.Name]
	if kind == Contact {
		f.Summary = text(n, "FN")
		notes.Version = strings.TrimSpace(valueOf(n, "VERSION"))
		if p := n.Prop("N"); p != nil {
			parts := splitStructured(p.Value)
			f.Family, f.Given = nonEmpty(part(parts, 0)), nonEmpty(part(parts, 1))
		}
		if p := n.Prop("ORG"); p != nil {
			f.Org = nonEmpty(part(splitStructured(p.Value), 0))
		}
		f.Title = text(n, "TITLE")
		for _, p := range n.Props("") {
			switch p.Name {
			case "EMAIL":
				f.Emails = append(f.Emails, p.Text())
				f.EmailLabels = addLabel(f.EmailLabels, p.Text(), labelOf(n, p))
			case "TEL":
				f.Phones = append(f.Phones, telValue(p))
				f.PhoneLabels = addLabel(f.PhoneLabels, telValue(p), labelOf(n, p))
			case "URL":
				f.URLs = append(f.URLs, p.Text())
			case "ADR":
				f.Addresses = append(f.Addresses, addressOf(p))
			}
		}
		if p := n.Prop("BDAY"); p != nil {
			if w, err := bdayOf(p.Value); err == nil {
				f.Birthday = &w
			}
		}
		f.Categories = categories(n)
		if b := text(n, "NOTE"); b != nil {
			f.Body = *b
		}
		return kind, f, notes, nil
	}

	f.Summary = text(n, "SUMMARY")
	f.Categories = categories(n)
	if b := text(n, "DESCRIPTION"); b != nil {
		f.Body = *b
	}
	notes.Alarms = len(n.Children("VALARM"))
	for _, c := range d.Root.Children(n.Name) {
		if c.Prop("RECURRENCE-ID") != nil {
			notes.Overrides++
		}
	}
	start, err := whenOf(n.Prop("DTSTART"))
	if err != nil {
		return "", Fields{}, Notes{}, err
	}
	switch kind {
	case Event:
		f.Start, f.AllDay = start, start != nil && !start.HasTime
		f.Location, f.RRule = text(n, "LOCATION"), rawValue(n, "RRULE")
		f.Status = upper(rawValue(n, "STATUS"))
		if f.End, err = eventEnd(n, start); err != nil {
			return "", Fields{}, Notes{}, err
		}
		f.Parent = parentOf(n)
	case Task:
		f.Start = start
		if f.Due, err = whenOf(n.Prop("DUE")); err != nil {
			return "", Fields{}, Notes{}, err
		}
		f.Status = upper(rawValue(n, "STATUS"))
		f.Priority, f.Percent = intProp(n, "PRIORITY"), intProp(n, "PERCENT-COMPLETE")
		if f.Priority != nil && *f.Priority == 0 {
			f.Priority = nil
		}
		f.Parent = parentOf(n)
	case Journal:
		f.Date = start
		f.Mood = lower(rawValue(n, "X-LIFE-MOOD"))
	}
	return kind, f, notes, nil
}

// addLabel records the label of a value's first line.
func addLabel(m map[string]Label, v string, l Label) map[string]Label {
	if m == nil {
		m = map[string]Label{}
	}
	if _, ok := m[v]; !ok {
		m[v] = l
	}
	return m
}

func valueOf(n *ical.Node, key string) string {
	if p := n.Prop(key); p != nil {
		return p.Value
	}
	return ""
}

// rawValue is a property's value as written (not TEXT-unescaped).
func rawValue(n *ical.Node, key string) *string {
	if p := n.Prop(key); p != nil {
		v := strings.TrimSpace(p.Value)
		return &v
	}
	return nil
}

func upper(s *string) *string {
	if s == nil {
		return nil
	}
	u := strings.ToUpper(*s)
	return &u
}

// eventEnd is DTEND, or DTSTART + DURATION. For an all-day event it is the
// last day, inclusive (DTEND is exclusive).
func eventEnd(n *ical.Node, start *When) (*When, error) {
	end, err := whenOf(n.Prop("DTEND"))
	if err != nil {
		return nil, err
	}
	if end == nil && start != nil {
		if p := n.Prop("DURATION"); p != nil {
			days, secs, err := ical.ParseDurationValue(p.Value)
			if err != nil {
				return nil, fmt.Errorf("DURATION: %v", err)
			}
			t := start.Wall().AddDate(0, 0, days).Add(time.Duration(secs) * time.Second)
			e := *start
			e.Year, e.Month, e.Day, e.Hour, e.Minute, e.Second = t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second()
			end = &e
		}
	}
	if end != nil && !end.HasTime {
		t := end.Wall().AddDate(0, 0, -1)
		e := When{Year: t.Year(), Month: int(t.Month()), Day: t.Day()}
		if start != nil && e.Wall().Before(start.Wall()) {
			e = *start
		}
		end = &e
	}
	return end, nil
}

// splitStructured splits a structured value (N, ADR, ORG) at unescaped
// semicolons and unescapes each part.
func splitStructured(v string) []string {
	var out []string
	start := 0
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '\\':
			i++
		case ';':
			out = append(out, unescapeText(v[start:i]))
			start = i + 1
		}
	}
	return append(out, unescapeText(v[start:]))
}

func unescapeText(s string) string { return ical.NewLine("X", "", s).Text() }

func part(ps []string, i int) string {
	if i < len(ps) {
		return ps[i]
	}
	return ""
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// telValue is a phone number without the tel: URI scheme of vCard 4.0.
func telValue(l *ical.Line) string {
	v := l.Text()
	if s, ok := strings.CutPrefix(strings.ToLower(v), "tel:"); ok {
		return v[len(v)-len(s):]
	}
	return v
}

func addressOf(l *ical.Line) Address {
	p := splitStructured(l.Value)
	a := Address{Pobox: part(p, 0), Extended: part(p, 1), Street: part(p, 2), Locality: part(p, 3),
		Region: part(p, 4), Code: part(p, 5), Country: part(p, 6)}
	if t, ok := l.Param("TYPE"); ok {
		a.Type = strings.ToLower(t)
	}
	return a
}

// bdayOf reads a BDAY: 19800517, 1980-05-17 or --0517 (no year: year 0).
func bdayOf(v string) (When, error) {
	v = strings.TrimSpace(v)
	if i := strings.IndexByte(v, 'T'); i >= 0 {
		v = v[:i]
	}
	for _, l := range []string{"20060102", "2006-01-02"} {
		if t, err := time.Parse(l, v); err == nil {
			return When{Year: t.Year(), Month: int(t.Month()), Day: t.Day()}, nil
		}
	}
	if s, ok := strings.CutPrefix(v, "--"); ok {
		s = strings.ReplaceAll(s, "-", "")
		if t, err := time.Parse("0102", s); err == nil {
			return When{Month: int(t.Month()), Day: t.Day()}, nil
		}
	}
	return When{}, fmt.Errorf("BDAY %q is not a date", v)
}
