// Package ical reads iCalendar and vCard objects without ever writing them:
// the raw text stays the source of truth (D2). It validates an object
// against the CalDAV/CardDAV write rules, extracts the index columns of
// dav_objects, expands recurrences and evaluates calendar-query and
// addressbook-query filters (spec sections 5, 6, 7).
package ical

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	goical "github.com/emersion/go-ical"
	"github.com/emersion/go-vcard"

	"life/core/model"
)

// Code names the reason an object is refused. The DAV server maps each code
// to its precondition (section 7, write rules).
type Code string

const (
	CodeInvalid   Code = "invalid"   // not parseable or not a valid object
	CodeUID       Code = "uid"       // no UID, or more than one UID
	CodeComponent Code = "component" // no storable component, or mixed components
)

// Error is a refused object.
type Error struct {
	Code Code
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func errorf(code Code, format string, args ...any) error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// IsCode reports whether err is an *Error with the given code.
func IsCode(err error, code Code) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

// Object is a parsed DAV object: one calendar object resource (a UID with its
// overrides) or one vCard.
type Object struct {
	Component model.Component
	UID       string

	// Calendar objects.
	Calendar  *goical.Calendar
	Master    *goical.Component   // nil when the resource holds only overrides
	Overrides []*goical.Component // components with a RECURRENCE-ID
	zones     *resolver

	// Contacts.
	Card    vcard.Card
	Version string // VERSION of the vCard: "3.0" or "4.0"
}

// Components returns the master (if any) followed by the overrides.
func (o *Object) Components() []*goical.Component {
	var cs []*goical.Component
	if o.Master != nil {
		cs = append(cs, o.Master)
	}
	return append(cs, o.Overrides...)
}

// first is the component the index reads text fields from: the master, or
// the first override.
func (o *Object) first() *goical.Component {
	if o.Master != nil {
		return o.Master
	}
	return o.Overrides[0]
}

// Parse reads raw as one iCalendar object resource or one vCard. hrefUID is
// used as the UID of a vCard 3.0 without one (UID is optional there); pass
// "" to require a UID.
func Parse(raw []byte, hrefUID string) (*Object, error) {
	switch firstBegin(raw) {
	case "VCALENDAR":
		return parseCalendar(raw)
	case "VCARD":
		return parseCard(raw, hrefUID)
	case "":
		return nil, errorf(CodeInvalid, "no BEGIN line")
	default:
		return nil, errorf(CodeInvalid, "unsupported object %q: want VCALENDAR or VCARD", firstBegin(raw))
	}
}

// firstBegin returns the value of the first non-empty line if it is a BEGIN
// line, upper-cased. A UTF-8 byte order mark is skipped.
func firstBegin(raw []byte) string {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 0, 4096), model.MaxDavObjectSize+1)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(name, "BEGIN") {
			return ""
		}
		return strings.ToUpper(strings.TrimSpace(value))
	}
	return ""
}

func parseCalendar(raw []byte) (o *Object, err error) {
	defer func() {
		// The decoder panics on some malformed input; a bad object must never
		// take the server down.
		if r := recover(); r != nil {
			o, err = nil, errorf(CodeInvalid, "malformed iCalendar: %v", r)
		}
	}()
	cal, err := goical.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))).Decode()
	if err != nil {
		return nil, errorf(CodeInvalid, "malformed iCalendar: %v", err)
	}
	o = &Object{Calendar: cal}
	seenRID := map[string]bool{}
	for _, c := range cal.Children {
		switch c.Name {
		case goical.CompTimezone:
			continue
		case goical.CompEvent, goical.CompToDo, goical.CompJournal:
		default:
			if strings.HasPrefix(c.Name, "X-") {
				continue
			}
			return nil, errorf(CodeComponent, "component %s cannot be stored; want VEVENT, VTODO or VJOURNAL", c.Name)
		}
		comp := model.Component(c.Name)
		if o.Component == "" {
			o.Component = comp
		} else if o.Component != comp {
			return nil, errorf(CodeComponent, "a resource holds one kind of component; found %s and %s", o.Component, comp)
		}
		uid := propValue(c, goical.PropUID)
		if uid == "" {
			return nil, errorf(CodeUID, "%s without UID", c.Name)
		}
		if o.UID == "" {
			o.UID = uid
		} else if o.UID != uid {
			return nil, errorf(CodeUID, "a resource holds one UID; found %q and %q", o.UID, uid)
		}
		rid := c.Props.Get(goical.PropRecurrenceID)
		if rid == nil {
			if o.Master != nil {
				return nil, errorf(CodeUID, "UID %q has two components without RECURRENCE-ID", uid)
			}
			o.Master = c
			continue
		}
		key := strings.TrimSpace(rid.Value)
		if seenRID[key] {
			return nil, errorf(CodeInvalid, "RECURRENCE-ID %s appears twice", key)
		}
		seenRID[key] = true
		o.Overrides = append(o.Overrides, c)
	}
	if o.Component == "" {
		return nil, errorf(CodeComponent, "no VEVENT, VTODO or VJOURNAL")
	}
	o.zones = newResolver(cal)
	for _, c := range o.Components() {
		if err := o.checkValues(c); err != nil {
			return nil, err
		}
	}
	return o, nil
}

// checkValues parses every value the index and recurrence code rely on, so
// that a stored object never fails later.
func (o *Object) checkValues(c *goical.Component) error {
	for _, name := range []string{goical.PropDateTimeStart, goical.PropDateTimeEnd, goical.PropDue,
		goical.PropRecurrenceID, goical.PropCompleted, goical.PropCreated} {
		if p := c.Props.Get(name); p != nil {
			if _, err := o.zones.value(p); err != nil {
				return errorf(CodeInvalid, "%s %s: %v", c.Name, name, err)
			}
		}
	}
	for _, name := range []string{goical.PropExceptionDates, goical.PropRecurrenceDates} {
		for i := range c.Props[name] {
			if _, err := o.zones.values(&c.Props[name][i]); err != nil {
				return errorf(CodeInvalid, "%s %s: %v", c.Name, name, err)
			}
		}
	}
	if p := c.Props.Get(goical.PropDuration); p != nil {
		if _, err := parseDuration(p.Value); err != nil {
			return errorf(CodeInvalid, "%s DURATION: %v", c.Name, err)
		}
	}
	if p := c.Props.Get(goical.PropRecurrenceRule); p != nil {
		if _, err := parseRule(p.Value); err != nil {
			return errorf(CodeInvalid, "%s RRULE: %v", c.Name, err)
		}
		if c.Props.Get(goical.PropDateTimeStart) == nil {
			return errorf(CodeInvalid, "%s has RRULE but no DTSTART", c.Name)
		}
	}
	return nil
}

func parseCard(raw []byte, hrefUID string) (*Object, error) {
	dec := vcard.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))))
	card, err := dec.Decode()
	if err != nil {
		return nil, errorf(CodeInvalid, "malformed vCard: %v", err)
	}
	if _, err := dec.Decode(); err != io.EOF {
		return nil, errorf(CodeComponent, "a resource holds one vCard")
	}
	o := &Object{Component: model.CompCard, Card: card, Version: card.Value(vcard.FieldVersion)}
	switch o.Version {
	case "3.0", "4.0":
	case "":
		return nil, errorf(CodeInvalid, "vCard without VERSION")
	default:
		return nil, errorf(CodeInvalid, "unsupported vCard version %q: want 3.0 or 4.0", o.Version)
	}
	o.UID = strings.TrimSpace(card.Value(vcard.FieldUID))
	if o.UID == "" {
		o.UID = hrefUID
	}
	if o.UID == "" {
		return nil, errorf(CodeUID, "vCard without UID")
	}
	return o, nil
}

func propValue(c *goical.Component, name string) string {
	if p := c.Props.Get(name); p != nil {
		return strings.TrimSpace(p.Value)
	}
	return ""
}

// text returns a TEXT property with escapes removed, or "". An unescaped
// comma, common in the wild, is kept as part of the text.
func text(c *goical.Component, name string) string {
	p := c.Props.Get(name)
	if p == nil {
		return ""
	}
	return unescape(p.Value)
}

// unescape removes TEXT escapes (RFC 5545 §3.3.11).
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i == len(s)-1 {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n', 'N':
			b.WriteByte('\n')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// splitText splits a multi-valued TEXT property at unescaped commas and
// unescapes each value.
func splitText(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case ',':
			out = append(out, unescape(s[start:i]))
			start = i + 1
		}
	}
	return append(out, unescape(s[start:]))
}
