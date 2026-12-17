package davdoc

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"life/core/doc"
	"life/core/model"
)

// Meta identifies the object a document shows. It is read-only in the
// editor, except Collection (moving to another calendar or address book).
type Meta struct {
	ID         string
	Kind       Kind
	Collection string // slug
	UID        string
	Updated    model.Timestamp
	Rev        int64
}

// Keys of the document.
const (
	KeyID          = "id"
	KeyKind        = "kind"
	KeyCalendar    = "calendar"
	KeyAddressbook = "addressbook"
	KeyUID         = "uid"
	KeyUpdated     = "updated"
	KeyRev         = "rev"
)

// ReadOnlyKeys are restored when the user changes them (section 10, step 6).
var ReadOnlyKeys = []string{KeyID, KeyKind, KeyUID, KeyUpdated, KeyRev}

// FieldKeys lists the fields of each kind in document order (section 10).
var FieldKeys = map[Kind][]string{
	Event:   {"summary", "start", "end", "all_day", "location", "rrule", "categories", "status", "task"},
	Task:    {"summary", "due", "start", "status", "priority", "percent", "categories", "parent"},
	Journal: {"summary", "date", "mood", "categories"},
	Contact: {"name", "given", "family", "org", "title", "emails", "phones", "urls", "addresses", "birthday", "categories"},
}

// CollectionKey is "calendar", or "addressbook" for contacts.
func (k Kind) CollectionKey() string {
	if k == Contact {
		return KeyAddressbook
	}
	return KeyCalendar
}

func key(k string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k} }

func null() *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"} }

func str(s *string) *yaml.Node {
	if s == nil {
		return null()
	}
	return doc.StringNode(*s)
}

func whenNode(w *When) *yaml.Node {
	if w == nil {
		return null()
	}
	return doc.StringNode(w.String())
}

func intNode(v *int) *yaml.Node {
	if v == nil {
		return null()
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(*v)}
}

func seq(ss []string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.SequenceNode}
	for _, s := range ss {
		n.Content = append(n.Content, doc.StringNode(s))
	}
	return n
}

func lower(s *string) *string {
	if s == nil {
		return nil
	}
	l := strings.ToLower(*s)
	return &l
}

// value returns the YAML node of one field.
func value(f *Fields, k string) *yaml.Node {
	switch k {
	case "summary", "name":
		return str(f.Summary)
	case "start":
		return whenNode(f.Start)
	case "end":
		return whenNode(f.End)
	case "due":
		return whenNode(f.Due)
	case "date":
		return whenNode(f.Date)
	case "birthday":
		return whenNode(f.Birthday)
	case "all_day":
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(f.AllDay)}
	case "location":
		return str(f.Location)
	case "rrule":
		return str(f.RRule)
	case "status":
		return str(lower(f.Status))
	case "priority":
		return intNode(f.Priority)
	case "percent":
		return intNode(f.Percent)
	case "categories":
		return seq(f.Categories)
	case "parent", "task": // an event's task: the one it blocks time for (decision 0103)
		return str(f.Parent)
	case "mood":
		return str(f.Mood)
	case "given":
		return str(f.Given)
	case "family":
		return str(f.Family)
	case "org":
		return str(f.Org)
	case "title":
		return str(f.Title)
	case "emails":
		return seq(f.Emails)
	case "phones":
		return seq(f.Phones)
	case "urls":
		return seq(f.URLs)
	case "addresses":
		n := &yaml.Node{Kind: yaml.SequenceNode}
		for _, a := range f.Addresses {
			m := &yaml.Node{Kind: yaml.MappingNode}
			for _, kv := range addressPairs(a) {
				m.Content = append(m.Content, key(kv[0]), doc.StringNode(kv[1]))
			}
			n.Content = append(n.Content, m)
		}
		return n
	}
	panic("davdoc: unknown field " + k)
}

func addressPairs(a Address) [][2]string {
	var out [][2]string
	for _, kv := range [][2]string{{"type", a.Type}, {"street", a.Street}, {"locality", a.Locality},
		{"region", a.Region}, {"code", a.Code}, {"country", a.Country}, {"pobox", a.Pobox}, {"extended", a.Extended}} {
		if kv[1] != "" {
			out = append(out, kv)
		}
	}
	return out
}

// Render returns the Life Markdown form of an object. loc shows `updated`
// (nil = local time); the object's own times are shown as written.
func Render(m Meta, f Fields, loc *time.Location) ([]byte, error) {
	if loc == nil {
		loc = time.Local
	}
	keys, ok := FieldKeys[m.Kind]
	if !ok {
		return nil, fmt.Errorf("davdoc: unknown kind %q", m.Kind)
	}
	root := &yaml.Node{Kind: yaml.MappingNode}
	add := func(k string, v *yaml.Node) { root.Content = append(root.Content, key(k), v) }
	add(KeyID, doc.StringNode(m.ID))
	add(KeyKind, doc.StringNode(string(m.Kind)))
	add(m.Kind.CollectionKey(), doc.StringNode(m.Collection))
	add(KeyUID, doc.StringNode(m.UID))
	for _, k := range keys {
		add(k, value(&f, k))
	}
	if m.Updated.IsZero() {
		add(KeyUpdated, null())
	} else {
		add(KeyUpdated, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!timestamp", Value: m.Updated.In(loc).Format(doc.TimeLayout)})
	}
	add(KeyRev, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatInt(m.Rev, 10)})
	if err := doc.FlowShortLists(root); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString("---\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, fmt.Errorf("davdoc: encode frontmatter: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	buf.WriteString("---\n")
	if f.Body != "" {
		buf.WriteString(f.Body)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

// Parse reads a document. Keys belong to the kind given by `kind` (or
// defaultKind when it is missing); an unknown key is an error, since a DAV
// object has no place to keep it.
func Parse(src []byte, defaultKind Kind) (Meta, Fields, error) {
	var m Meta
	var f Fields
	root, body, line, err := doc.Frontmatter(src)
	if err != nil {
		return m, f, err
	}
	f.Body = body
	bad := func(n *yaml.Node, k, format string, args ...any) error {
		return &model.ValidationError{Field: k, Msg: fmt.Sprintf("line %d: ", line(n)) + fmt.Sprintf(format, args...)}
	}
	vals := map[string]*yaml.Node{}
	var order []string
	for i := 0; i+1 < len(root.Content); i += 2 {
		k := root.Content[i].Value
		if _, dup := vals[k]; dup {
			return m, f, bad(root.Content[i], k, "%q appears twice", k)
		}
		vals[k] = root.Content[i+1]
		order = append(order, k)
	}
	m.Kind = defaultKind
	if n, ok := vals[KeyKind]; ok {
		m.Kind = Kind(strings.ToLower(n.Value))
	}
	keys, ok := FieldKeys[m.Kind]
	if !ok {
		return m, f, &model.ValidationError{Field: KeyKind, Msg: fmt.Sprintf("%q: want event, task, journal or contact", m.Kind)}
	}
	known := append([]string{KeyID, KeyKind, m.Kind.CollectionKey(), KeyUID, KeyUpdated, KeyRev}, keys...)
	for _, k := range order {
		if !slices.Contains(known, k) {
			return m, f, bad(vals[k], k, "unknown field %q; a %s has: %s", k, m.Kind, strings.Join(keys, ", "))
		}
	}
	scalar := func(k string) (*string, error) {
		n, ok := vals[k]
		if !ok || n.ShortTag() == "!!null" {
			return nil, nil
		}
		if n.Kind != yaml.ScalarNode {
			return nil, bad(n, k, "want a single value")
		}
		v := n.Value
		if strings.TrimSpace(v) == "" {
			return nil, nil
		}
		return &v, nil
	}
	list := func(k string) ([]string, error) {
		n, ok := vals[k]
		if !ok || n.ShortTag() == "!!null" {
			return nil, nil
		}
		if n.Kind == yaml.ScalarNode {
			if n.Value == "" {
				return nil, nil
			}
			return []string{n.Value}, nil
		}
		if n.Kind != yaml.SequenceNode {
			return nil, bad(n, k, "want a list")
		}
		var out []string
		for _, c := range n.Content {
			if c.Kind != yaml.ScalarNode {
				return nil, bad(c, k, "want a list of values")
			}
			if s := strings.TrimSpace(c.Value); s != "" {
				out = append(out, s)
			}
		}
		return out, nil
	}
	when := func(k string) (*When, error) {
		s, err := scalar(k)
		if s == nil || err != nil {
			return nil, err
		}
		w, err := ParseWhen(*s)
		if err != nil {
			return nil, bad(vals[k], k, "%v", err)
		}
		return &w, nil
	}
	integer := func(k string) (*int, error) {
		s, err := scalar(k)
		if s == nil || err != nil {
			return nil, err
		}
		v, err := strconv.Atoi(*s)
		if err != nil {
			return nil, bad(vals[k], k, "%q is not a number", *s)
		}
		return &v, nil
	}

	if s, err := scalar(KeyID); err != nil {
		return m, f, err
	} else if s != nil {
		m.ID = *s
	}
	if s, err := scalar(m.Kind.CollectionKey()); err != nil {
		return m, f, err
	} else if s != nil {
		m.Collection = *s
	}
	if s, err := scalar(KeyUID); err != nil {
		return m, f, err
	} else if s != nil {
		m.UID = *s
	}
	if s, err := scalar(KeyRev); err != nil {
		return m, f, err
	} else if s != nil {
		m.Rev, _ = strconv.ParseInt(*s, 10, 64)
	}
	// updated is read-only: a value that does not parse stays zero, which
	// the edit flow reports as changed and puts back.
	if s, err := scalar(KeyUpdated); err == nil && s != nil {
		if t, perr := time.Parse(time.RFC3339Nano, *s); perr == nil {
			m.Updated = model.Timestamp{Time: t.UTC().Truncate(time.Millisecond)}
		}
	}

	for _, k := range keys {
		var err error
		switch k {
		case "summary", "name":
			f.Summary, err = scalar(k)
		case "start":
			f.Start, err = when(k)
		case "end":
			f.End, err = when(k)
		case "due":
			f.Due, err = when(k)
		case "date":
			f.Date, err = when(k)
		case "birthday":
			f.Birthday, err = when(k)
		case "all_day":
			var s *string
			if s, err = scalar(k); err == nil && s != nil {
				switch strings.ToLower(*s) {
				case "true", "yes", "on":
					f.AllDay = true
				case "false", "no", "off":
				default:
					err = bad(vals[k], k, "%q: want true or false", *s)
				}
			}
		case "location":
			f.Location, err = scalar(k)
		case "rrule":
			f.RRule, err = scalar(k)
			if f.RRule != nil {
				r := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(*f.RRule), "RRULE:"))
				f.RRule = &r
			}
		case "status":
			f.Status, err = scalar(k)
			f.Status = upper(f.Status)
		case "priority":
			f.Priority, err = integer(k)
		case "percent":
			f.Percent, err = integer(k)
		case "categories":
			f.Categories, err = list(k)
		case "parent", "task":
			f.Parent, err = scalar(k)
		case "mood":
			f.Mood, err = scalar(k)
			if f.Mood != nil {
				m := strings.ToLower(strings.TrimSpace(*f.Mood))
				f.Mood = &m
				if m == "" {
					f.Mood = nil
				}
			}
		case "given":
			f.Given, err = scalar(k)
		case "family":
			f.Family, err = scalar(k)
		case "org":
			f.Org, err = scalar(k)
		case "title":
			f.Title, err = scalar(k)
		case "emails":
			f.Emails, err = list(k)
		case "phones":
			f.Phones, err = list(k)
		case "urls":
			f.URLs, err = list(k)
		case "addresses":
			f.Addresses, err = addresses(vals[k], bad)
		}
		if err != nil {
			return m, f, err
		}
	}
	// An event whose start is a date is all-day, whatever all_day says; a
	// start with a time and all_day: true becomes a date (in Apply).
	if m.Kind == Event && f.Start != nil && !f.Start.HasTime {
		f.AllDay = true
	}
	return m, f, nil
}

func addresses(n *yaml.Node, bad func(*yaml.Node, string, string, ...any) error) ([]Address, error) {
	if n == nil || n.ShortTag() == "!!null" {
		return nil, nil
	}
	if n.Kind != yaml.SequenceNode {
		return nil, bad(n, "addresses", "want a list of addresses (street:, locality:, code:, country:, type:)")
	}
	var out []Address
	for _, c := range n.Content {
		if c.Kind != yaml.MappingNode {
			return nil, bad(c, "addresses", "want street:, locality:, region:, code:, country:, type: for each address")
		}
		var a Address
		for i := 0; i+1 < len(c.Content); i += 2 {
			k, v := c.Content[i].Value, c.Content[i+1].Value
			if c.Content[i+1].ShortTag() == "!!null" {
				v = ""
			}
			switch k {
			case "type":
				a.Type = strings.ToLower(v)
			case "street":
				a.Street = v
			case "locality", "city":
				a.Locality = v
			case "region":
				a.Region = v
			case "code", "postcode", "zip":
				a.Code = v
			case "country":
				a.Country = v
			case "pobox":
				a.Pobox = v
			case "extended":
				a.Extended = v
			default:
				return nil, bad(c.Content[i], "addresses", "unknown address field %q", k)
			}
		}
		if a != (Address{Type: a.Type}) {
			out = append(out, a)
		}
	}
	return out, nil
}

// Values returns the fields of kind as plain values for JSON, keyed and
// formatted as in the document: strings, numbers, booleans, nil, lists of
// strings, and addresses as maps.
func Values(kind Kind, f Fields) map[string]any {
	out := map[string]any{}
	for _, k := range FieldKeys[kind] {
		out[k] = plain(value(&f, k))
	}
	return out
}

func plain(n *yaml.Node) any {
	switch n.Kind {
	case yaml.SequenceNode:
		if len(n.Content) > 0 && n.Content[0].Kind == yaml.MappingNode {
			list := []map[string]string{}
			for _, m := range n.Content {
				entry := map[string]string{}
				for i := 0; i+1 < len(m.Content); i += 2 {
					entry[m.Content[i].Value] = m.Content[i+1].Value
				}
				list = append(list, entry)
			}
			return list
		}
		list := []string{}
		for _, c := range n.Content {
			list = append(list, c.Value)
		}
		return list
	case yaml.ScalarNode:
		switch n.ShortTag() {
		case "!!null":
			return nil
		case "!!int":
			v, _ := strconv.Atoi(n.Value)
			return v
		case "!!bool":
			return n.Value == "true"
		}
		return n.Value
	}
	return nil
}
