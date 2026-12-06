package ical

import (
	"strings"

	"github.com/emersion/go-vcard"
)

// CardFilter is a CARDDAV:filter (RFC 6352 §10.5).
type CardFilter struct {
	AllOf bool // test="allof"; default anyof
	Props []CardPropFilter
}

// CardPropFilter is a CARDDAV:prop-filter.
type CardPropFilter struct {
	Name         string
	AllOf        bool // test="allof"; default anyof
	IsNotDefined bool
	TextMatches  []TextMatch
	Params       []ParamFilter
}

// MatchCard evaluates an addressbook-query filter on a contact. An empty
// filter matches every contact.
func (o *Object) MatchCard(f CardFilter) (bool, error) {
	if o.Card == nil {
		return false, nil
	}
	if len(f.Props) == 0 {
		return true, nil
	}
	for _, pf := range f.Props {
		ok, err := o.matchCardProp(pf)
		if err != nil {
			return false, err
		}
		if ok && !f.AllOf {
			return true, nil
		}
		if !ok && f.AllOf {
			return false, nil
		}
	}
	return f.AllOf, nil
}

func (o *Object) matchCardProp(f CardPropFilter) (bool, error) {
	fields := o.Card[strings.ToUpper(f.Name)]
	if f.IsNotDefined {
		return len(fields) == 0, nil
	}
	if len(fields) == 0 {
		return false, nil
	}
	if len(f.TextMatches) == 0 && len(f.Params) == 0 {
		return true, nil
	}
	for _, field := range fields {
		ok, err := matchField(field, f)
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// matchField tests the text matches and parameter filters of f on one
// field, combined by f's test.
func matchField(field *vcard.Field, f CardPropFilter) (bool, error) {
	var results []bool
	for _, tm := range f.TextMatches {
		ok, err := tm.Match(field.Value, CollationUnicode)
		if err != nil {
			return false, err
		}
		results = append(results, ok)
	}
	for _, pf := range f.Params {
		vals := field.Params[strings.ToUpper(pf.Name)]
		var ok bool
		switch {
		case pf.IsNotDefined:
			ok = len(vals) == 0
		case pf.TextMatch == nil:
			ok = len(vals) > 0
		default:
			for _, v := range vals {
				m, err := pf.TextMatch.Match(v, CollationUnicode)
				if err != nil {
					return false, err
				}
				if m {
					ok = true
					break
				}
			}
		}
		results = append(results, ok)
	}
	for _, ok := range results {
		if ok && !f.AllOf {
			return true, nil
		}
		if !ok && f.AllOf {
			return false, nil
		}
	}
	return f.AllOf, nil
}
