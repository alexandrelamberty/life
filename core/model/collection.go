package model

import (
	"regexp"
	"strings"
	"unicode"
)

// CollectionKind is the kind of a collection. Slugs are unique per kind.
type CollectionKind string

const (
	KindCalendar    CollectionKind = "calendar"
	KindAddressbook CollectionKind = "addressbook"
	KindNotebook    CollectionKind = "notebook"
)

func (k CollectionKind) Valid() bool {
	switch k {
	case KindCalendar, KindAddressbook, KindNotebook:
		return true
	}
	return false
}

// Collection is a calendar, address book or notebook.
type Collection struct {
	ID          string            `json:"id"`
	Kind        CollectionKind    `json:"kind"`
	Slug        string            `json:"slug"`
	DisplayName string            `json:"display_name"`
	Description string            `json:"description,omitempty"`
	Color       string            `json:"color,omitempty"`
	Components  []Component       `json:"components,omitempty"` // calendars only
	Props       map[string]string `json:"props,omitempty"`      // other DAV properties, verbatim
	Created     Timestamp         `json:"created"`
	Updated     Timestamp         `json:"updated"`
	Rev         int64             `json:"rev"`
	Deleted     bool              `json:"deleted,omitempty"`
}

// colorRe accepts #RRGGBB and #RRGGBBAA: DAV clients (DAVx5, Apple) send
// the alpha form, and get back what they set (decision 0022).
var colorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}([0-9A-Fa-f]{2})?$`)

// ValidateSlug checks that s can be used as a single URL path segment.
func ValidateSlug(s string) error {
	switch {
	case s == "":
		return invalid("slug", "empty")
	case s == "." || s == "..":
		return invalid("slug", "%q is reserved", s)
	case len(s) > 255:
		return invalid("slug", "longer than 255 bytes")
	case strings.ContainsRune(s, '/'):
		return invalid("slug", "%q contains '/'", s)
	case strings.ContainsFunc(s, unicode.IsControl):
		return invalid("slug", "%q contains a control character", s)
	}
	return nil
}

// Validate checks the collection's own fields.
func (c *Collection) Validate() error {
	if !IsID(c.ID) {
		return invalid("id", "%q is not a ULID", c.ID)
	}
	if !c.Kind.Valid() {
		return invalid("kind", "unknown kind %q", c.Kind)
	}
	if err := ValidateSlug(c.Slug); err != nil {
		return err
	}
	if strings.TrimSpace(c.DisplayName) == "" {
		return invalid("display_name", "empty")
	}
	if c.Color != "" && !colorRe.MatchString(c.Color) {
		return invalid("color", "%q: want #RRGGBB or #RRGGBBAA", c.Color)
	}
	if c.Kind != KindCalendar {
		if len(c.Components) > 0 {
			return invalid("components", "only calendars declare components")
		}
		return nil
	}
	if len(c.Components) == 0 {
		return invalid("components", "a calendar needs at least one of VEVENT, VTODO, VJOURNAL")
	}
	seen := map[Component]bool{}
	for _, comp := range c.Components {
		if !comp.Calendar() {
			return invalid("components", "%q is not a calendar component", comp)
		}
		if seen[comp] {
			return invalid("components", "duplicate %q", comp)
		}
		seen[comp] = true
	}
	return nil
}
