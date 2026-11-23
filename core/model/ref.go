package model

import (
	"fmt"
	"strings"
)

// Ref is a link target: either an item ID or a DAV object.
//
// Text form:
//
//	<ULID>                              item
//	dav:calendars/<slug>/<uid>          event, task or journal
//	dav:addressbooks/<slug>/<uid>       contact
//
// The collection kind is part of the ref because slugs are unique per kind,
// not globally (see docs/decisions/0004-slug-unique-per-kind.md).
type Ref struct {
	ItemID string         // set for item refs
	Kind   CollectionKind // KindCalendar or KindAddressbook for DAV refs
	Slug   string
	UID    string
}

const davPrefix = "dav:"

var davKindSegments = map[string]CollectionKind{
	"calendars":    KindCalendar,
	"addressbooks": KindAddressbook,
}

// IsDav reports whether r points at a DAV object.
func (r Ref) IsDav() bool { return r.ItemID == "" }

// ParseRef parses the text form of a Ref.
func ParseRef(s string) (Ref, error) {
	if rest, ok := strings.CutPrefix(s, davPrefix); ok {
		seg, rest, ok1 := strings.Cut(rest, "/")
		slug, uid, ok2 := strings.Cut(rest, "/")
		kind, known := davKindSegments[seg]
		if !ok1 || !ok2 || !known {
			return Ref{}, invalid("ref", "%q: want dav:calendars/<slug>/<uid> or dav:addressbooks/<slug>/<uid>", s)
		}
		if err := ValidateSlug(slug); err != nil {
			return Ref{}, invalid("ref", "%q: %v", s, err)
		}
		if uid == "" {
			return Ref{}, invalid("ref", "%q: empty uid", s)
		}
		return Ref{Kind: kind, Slug: slug, UID: uid}, nil
	}
	if !IsID(s) {
		return Ref{}, invalid("ref", "%q is neither an item ID nor a dav: ref", s)
	}
	return Ref{ItemID: s}, nil
}

func (r Ref) String() string {
	if !r.IsDav() {
		return r.ItemID
	}
	return fmt.Sprintf("%s%ss/%s/%s", davPrefix, r.Kind, r.Slug, r.UID)
}

func (r Ref) MarshalText() ([]byte, error) { return []byte(r.String()), nil }

func (r *Ref) UnmarshalText(b []byte) error {
	v, err := ParseRef(string(b))
	if err != nil {
		return err
	}
	*r = v
	return nil
}
