package davdoc

import (
	"slices"
	"strconv"
	"strings"

	"life/core/ical"
)

// Contacts in the redesign (decision 0102): each EMAIL and TEL line's type
// and preference, the starred category, and the duplicate finder
// (duplicates.go).

// Label is the type and preference of one EMAIL or TEL line.
type Label struct {
	// Type is the line's kind, lower case: home, work, cell, fax, pager…;
	// "" when the line has none. An Apple label (item1.X-ABLabel) counts
	// when there is no TYPE.
	Type string `json:"type,omitempty"`
	// Pref marks the preferred line: PREF=1 (vCard 4.0) or TYPE=pref (3.0).
	Pref bool `json:"pref,omitempty"`
}

// LabelTypes are the types the app offers for phones and e-mail addresses;
// a card may hold others (pager, textphone…), shown as written.
var LabelTypes = []string{"cell", "home", "work", "fax", "other"}

// minorTypes are TYPE values that qualify a line without naming its kind:
// they are kept when the type changes and never shown as the type.
var minorTypes = []string{"pref", "voice", "internet", "x400", "text", "msg"}

// Starred is the category that stars a contact (decision 0102): favourites
// sync to every CardDAV client as an ordinary category.
const Starred = "starred"

// IsStarred says whether categories hold Starred (any case).
func IsStarred(categories []string) bool {
	return slices.ContainsFunc(categories, func(c string) bool { return strings.EqualFold(c, Starred) })
}

// SetStarred returns categories with Starred added or removed; the other
// categories keep their order. It returns a new slice.
func SetStarred(categories []string, on bool) []string {
	out := slices.DeleteFunc(slices.Clone(categories), func(c string) bool { return strings.EqualFold(c, Starred) })
	if on {
		out = append(out, Starred)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// abLabels maps Apple's built-in labels to vCard types.
var abLabels = map[string]string{"mobile": "cell", "iphone": "cell", "home": "home", "work": "work",
	"main": "work", "homefax": "fax", "workfax": "fax", "other": "other", "pager": "pager"}

// labelOf reads a line's label in its component n (for the Apple label of
// its group).
func labelOf(n *ical.Node, l *ical.Line) Label {
	var lb Label
	for _, v := range l.ParamValues("TYPE") {
		v = strings.ToLower(v)
		switch {
		case v == "pref":
			lb.Pref = true
		case slices.Contains(minorTypes, v):
		case lb.Type == "":
			lb.Type = v
		}
	}
	if p, ok := l.Param("PREF"); ok {
		if v, err := strconv.Atoi(strings.TrimSpace(p)); err != nil || v > 0 {
			lb.Pref = true
		}
	}
	if lb.Type == "" && l.Group != "" {
		for _, p := range n.Props("") {
			if p.Name == "X-ABLABEL" && strings.EqualFold(p.Group, l.Group) {
				name := strings.ToLower(p.Text())
				if s, ok := strings.CutPrefix(name, "_$!<"); ok {
					name = strings.TrimSuffix(s, ">!$_")
				}
				if t, ok := abLabels[strings.ReplaceAll(name, " ", "")]; ok {
					name = t
				}
				lb.Type = name
				break
			}
		}
	}
	return lb
}

// labelParams is the parameter text of a line given label lb: its other
// parameters as written, TYPE with the kind (and the minor types it had),
// and the preference as the card's version writes it.
func labelParams(l *ical.Line, lb Label, version string) string {
	params := l.WithoutParams("TYPE", "PREF")
	var types []string
	if lb.Type != "" {
		types = append(types, lb.Type)
	}
	for _, v := range l.ParamValues("TYPE") {
		if lv := strings.ToLower(v); slices.Contains(minorTypes, lv) && lv != "pref" {
			types = append(types, v)
		}
	}
	if version == "3.0" {
		if lb.Pref {
			types = append(types, "pref")
		}
		for i, t := range types {
			types[i] = strings.ToUpper(t)
		}
	}
	if len(types) > 0 {
		for i, t := range types {
			types[i] = ical.QuoteParam(t)
		}
		params += ";TYPE=" + strings.Join(types, ",")
	}
	if lb.Pref && version != "3.0" {
		params += ";PREF=1"
	}
	return params
}

// setLabels gives the lines of a property the labels asked for, by value
// (value reads a line's value): a line whose label differs gets new
// parameters; lines whose value is not in labels keep theirs. An Apple
// label of a relabelled line's group goes, as it would override the type.
func (w *writer) setLabels(name string, labels map[string]Label, value func(*ical.Line) string) {
	if labels == nil {
		return
	}
	done := map[string]bool{}
	var dropGroups []string
	for _, l := range w.n.Props("") {
		if l.Name != name {
			continue
		}
		v := value(l)
		want, ok := labels[v]
		if !ok || done[v] {
			continue
		}
		done[v] = true
		if labelOf(w.n, l) == want {
			continue
		}
		w.changed = true
		params := labelParams(l, want, w.version())
		*l = ical.Line{Group: l.Group, Name: l.Name, Params: params, Value: l.Value}
		if l.Group != "" {
			dropGroups = append(dropGroups, strings.ToUpper(l.Group))
		}
	}
	if len(dropGroups) == 0 {
		return
	}
	w.n.Entries = slices.DeleteFunc(w.n.Entries, func(e ical.Entry) bool {
		return e.Prop != nil && e.Prop.Name == "X-ABLABEL" && slices.Contains(dropGroups, strings.ToUpper(e.Prop.Group))
	})
}
