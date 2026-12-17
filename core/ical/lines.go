package ical

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// This file is the only place that writes iCalendar or vCard text. It edits
// an object at the level of content lines: untouched lines keep their
// original bytes, folds and line endings included, and only lines that are
// added or changed are encoded (spec section 9, "re-serialise only changed
// properties"; D2).

// Line is one content line (a property, or a BEGIN/END line).
type Line struct {
	// Raw is the original text of the line, with its folds and line ending.
	// It is empty for a line built in memory; such a line is encoded when
	// the document is written.
	Raw string
	// Group is the vCard group prefix ("item1" in "item1.EMAIL"), as written.
	Group string
	// Name is the property name, upper-cased.
	Name string
	// written is the name as written, when it differs from Name.
	written string
	// Params is the parameter text between the name and the colon, as
	// written, starting with ';' when not empty.
	Params string
	// Value is the value as written (still escaped).
	Value string
}

// NewLine builds a line in memory. params is the parameter text, starting
// with ';' when not empty; value must already be escaped (EscapeText).
func NewLine(name, params, value string) Line {
	return Line{Name: strings.ToUpper(name), Params: params, Value: value}
}

// Key identifies the property for merging: the name with its vCard group.
func (l Line) Key() string {
	if l.Group == "" {
		return l.Name
	}
	return strings.ToUpper(l.Group) + "." + l.Name
}

// Content is the unfolded line without its line ending, with the name
// upper-cased: two lines with equal Content mean the same.
func (l Line) Content() string { return l.content(l.Name) }

func (l Line) content(name string) string {
	s := name + l.Params + ":" + l.Value
	if l.Group != "" {
		s = l.Group + "." + s
	}
	return s
}

// Param returns the first value of a parameter (case-insensitive name),
// without quotes, and whether it is present.
func (l Line) Param(name string) (string, bool) {
	for _, p := range splitParams(l.Params) {
		k, v, _ := strings.Cut(p, "=")
		if strings.EqualFold(k, name) {
			v, _, _ = cutUnquoted(v, ',')
			return strings.Trim(v, `"`), true
		}
	}
	return "", false
}

// ParamValues returns every value of a parameter (case-insensitive name),
// without quotes, across repeated parameters and comma lists:
// TYPE=home;TYPE=pref and TYPE="home,pref" both give [home pref].
func (l Line) ParamValues(name string) []string {
	var out []string
	for _, p := range splitParams(l.Params) {
		k, v, _ := strings.Cut(p, "=")
		if !strings.EqualFold(k, name) {
			continue
		}
		for v != "" {
			one, rest, ok := cutUnquoted(v, ',')
			for _, w := range strings.Split(strings.Trim(one, `"`), ",") {
				if w = strings.TrimSpace(w); w != "" {
					out = append(out, w)
				}
			}
			if !ok {
				break
			}
			v = rest
		}
	}
	return out
}

// WithoutParams returns the parameter text without the named parameters
// (case-insensitive), the others kept as written.
func (l Line) WithoutParams(names ...string) string {
	var b strings.Builder
	for _, p := range splitParams(l.Params) {
		k, _, _ := strings.Cut(p, "=")
		drop := false
		for _, n := range names {
			drop = drop || strings.EqualFold(k, n)
		}
		if !drop && p != "" {
			b.WriteString(";" + p)
		}
	}
	return b.String()
}

// Text returns the value unescaped as TEXT (RFC 5545 §3.3.11).
func (l Line) Text() string { return unescape(l.Value) }

// encode writes the line folded at 75 octets with the given line ending,
// keeping the case of the name as written.
func (l Line) encode(eol string) string {
	s := l.Content()
	if l.written != "" {
		s = l.content(l.written)
	}
	var b strings.Builder
	limit := 75
	for len(s) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		b.WriteString(s[:cut])
		b.WriteString(eol)
		b.WriteByte(' ')
		s = s[cut:]
		limit = 74 // the leading space counts
	}
	b.WriteString(s)
	b.WriteString(eol)
	return b.String()
}

// text returns the line's bytes: Raw, or the encoding of a new line.
func (l Line) text(eol string) string {
	if l.Raw != "" {
		return l.Raw
	}
	return l.encode(eol)
}

// Entry is one element of a component: a property line or a subcomponent.
type Entry struct {
	Prop *Line
	Node *Node
}

// Node is a component: BEGIN line, entries in their original order, END line.
type Node struct {
	Name    string // upper-cased, e.g. VEVENT
	Begin   Line
	End     Line
	Entries []Entry
}

// Doc is an object as content lines.
type Doc struct {
	Root   *Node
	prefix string // bytes before BEGIN (byte order mark, blank lines)
	suffix string // bytes after the final END
	eol    string // line ending for new lines: the object's own
}

// ParseLines reads raw as content lines. It checks only the line structure
// (BEGIN/END nesting); Parse checks the object itself.
func ParseLines(raw string) (*Doc, error) {
	d := &Doc{eol: "\r\n"}
	if i := strings.IndexByte(raw, '\n'); i >= 0 && (i == 0 || raw[i-1] != '\r') {
		d.eol = "\n"
	}
	var stack []*Node
	rest := raw
	if r, ok := strings.CutPrefix(raw, "\ufeff"); ok {
		d.prefix, rest = "\ufeff", r // a byte order mark
	}
	started := false
	for rest != "" {
		end := logicalEnd(rest)
		chunk := rest[:end]
		rest = rest[end:]
		content := unfold(chunk)
		if strings.TrimSpace(content) == "" {
			switch {
			case !started:
				d.prefix += chunk
			case len(stack) == 0:
				d.suffix += chunk
			default:
				l := Line{Raw: chunk}
				stack[len(stack)-1].Entries = append(stack[len(stack)-1].Entries, Entry{Prop: &l})
			}
			continue
		}
		l, err := parseLine(chunk, content)
		if err != nil {
			return nil, err
		}
		if started && len(stack) == 0 {
			return nil, errorf(CodeInvalid, "content after the final END line")
		}
		switch l.Name {
		case "BEGIN":
			n := &Node{Name: strings.ToUpper(strings.TrimSpace(l.Value)), Begin: l}
			if len(stack) == 0 {
				d.Root = n
			} else {
				p := stack[len(stack)-1]
				p.Entries = append(p.Entries, Entry{Node: n})
			}
			stack = append(stack, n)
			started = true
		case "END":
			if len(stack) == 0 || !strings.EqualFold(strings.TrimSpace(l.Value), stack[len(stack)-1].Name) {
				return nil, errorf(CodeInvalid, "unexpected END:%s", l.Value)
			}
			stack[len(stack)-1].End = l
			stack = stack[:len(stack)-1]
		default:
			if len(stack) == 0 {
				return nil, errorf(CodeInvalid, "property %s outside a component", l.Name)
			}
			p := stack[len(stack)-1]
			p.Entries = append(p.Entries, Entry{Prop: &l})
		}
	}
	if d.Root == nil {
		return nil, errorf(CodeInvalid, "no BEGIN line")
	}
	if len(stack) != 0 {
		return nil, errorf(CodeInvalid, "missing END:%s", stack[len(stack)-1].Name)
	}
	return d, nil
}

// logicalEnd returns the length of the first logical line of s: the
// physical line with its ending, plus continuation lines.
func logicalEnd(s string) int {
	i := 0
	for {
		nl := strings.IndexByte(s[i:], '\n')
		if nl < 0 {
			return len(s)
		}
		i += nl + 1
		if i >= len(s) || (s[i] != ' ' && s[i] != '\t') {
			return i
		}
	}
}

// unfold joins continuation lines and drops the line ending.
func unfold(chunk string) string {
	var b strings.Builder
	for i, part := range strings.Split(chunk, "\n") {
		part = strings.TrimSuffix(part, "\r")
		if i > 0 {
			if part == "" {
				continue
			}
			part = part[1:]
		}
		b.WriteString(part)
	}
	return b.String()
}

// parseLine splits an unfolded line into group, name, parameters and value.
func parseLine(raw, content string) (Line, error) {
	nameEnd := strings.IndexAny(content, ";:")
	if nameEnd <= 0 {
		return Line{}, errorf(CodeInvalid, "malformed content line %q", short(content))
	}
	l := Line{Raw: raw}
	name := content[:nameEnd]
	if g, n, ok := strings.Cut(name, "."); ok {
		l.Group, name = g, n
	}
	l.Name = strings.ToUpper(name)
	if l.Name != name {
		l.written = name
	}
	rest := content[nameEnd:]
	params, value, ok := cutUnquoted(rest, ':')
	if !ok {
		return Line{}, errorf(CodeInvalid, "content line without a value: %q", short(content))
	}
	l.Params, l.Value = params, value
	return l, nil
}

func short(s string) string {
	if len(s) > 40 {
		return s[:40] + "…"
	}
	return s
}

// cutUnquoted cuts s at the first sep outside double quotes.
func cutUnquoted(s string, sep byte) (before, after string, ok bool) {
	quoted := false
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '"':
			quoted = !quoted
		case s[i] == sep && !quoted:
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// splitParams splits ";A=1;B=2" into "A=1", "B=2".
func splitParams(s string) []string {
	var out []string
	s = strings.TrimPrefix(s, ";")
	for s != "" {
		p, rest, ok := cutUnquoted(s, ';')
		out = append(out, p)
		if !ok {
			break
		}
		s = rest
	}
	return out
}

// String writes the document: original bytes for every untouched line.
func (d *Doc) String() string {
	var b strings.Builder
	b.WriteString(d.prefix)
	d.Root.write(&b, d.eol)
	b.WriteString(d.suffix)
	return b.String()
}

// EOL is the line ending the document uses for new lines.
func (d *Doc) EOL() string { return d.eol }

func (n *Node) write(b *strings.Builder, eol string) {
	b.WriteString(n.Begin.text(eol))
	for _, e := range n.Entries {
		if e.Node != nil {
			e.Node.write(b, eol)
		} else {
			b.WriteString(e.Prop.text(eol))
		}
	}
	end := n.End
	if end.Raw == "" && end.Name == "" {
		end = NewLine("END", "", n.Name)
	}
	b.WriteString(end.text(eol))
}

// NewNode builds an empty component.
func NewNode(name string) *Node {
	name = strings.ToUpper(name)
	return &Node{Name: name, Begin: NewLine("BEGIN", "", name), End: NewLine("END", "", name)}
}

// Clone copies the node deeply. Raw texts are kept.
func (n *Node) Clone() *Node {
	c := *n
	c.Entries = make([]Entry, len(n.Entries))
	for i, e := range n.Entries {
		if e.Node != nil {
			c.Entries[i] = Entry{Node: e.Node.Clone()}
		} else {
			l := *e.Prop
			c.Entries[i] = Entry{Prop: &l}
		}
	}
	return &c
}

// Clone copies the document deeply.
func (d *Doc) Clone() *Doc {
	c := *d
	c.Root = d.Root.Clone()
	return &c
}

// Children returns the subcomponents with the given name ("" = all).
func (n *Node) Children(name string) []*Node {
	var out []*Node
	for _, e := range n.Entries {
		if e.Node != nil && (name == "" || e.Node.Name == name) {
			out = append(out, e.Node)
		}
	}
	return out
}

// Props returns the property lines with the given key (see Line.Key), in
// order. An empty key returns every property line except blank ones.
func (n *Node) Props(key string) []*Line {
	var out []*Line
	for _, e := range n.Entries {
		if e.Prop == nil || e.Prop.Name == "" {
			continue
		}
		if key == "" || e.Prop.Key() == key {
			out = append(out, e.Prop)
		}
	}
	return out
}

// Prop returns the first property line with the given key, or nil.
func (n *Node) Prop(key string) *Line {
	if ps := n.Props(key); len(ps) > 0 {
		return ps[0]
	}
	return nil
}

// SetProps replaces every line with the given key by lines, at the place of
// the first old line; without old lines, the new ones go after the last
// property (before the first subcomponent). Lines whose Content equals an
// old line's keep that old line's bytes, so setting a property to what it
// already is changes nothing. An empty lines removes the property.
func (n *Node) SetProps(key string, lines []Line) {
	old := n.Props(key)
	if sameContents(old, lines) {
		return
	}
	byContent := map[string][]string{}
	for _, l := range old {
		byContent[l.Content()] = append(byContent[l.Content()], l.Raw)
	}
	news := make([]Entry, 0, len(lines))
	for _, l := range lines {
		l := l
		if raws := byContent[l.Content()]; len(raws) > 0 {
			l.Raw, byContent[l.Content()] = raws[0], raws[1:]
		} else {
			l.Raw = ""
		}
		news = append(news, Entry{Prop: &l})
	}
	pos := -1
	kept := n.Entries[:0:0]
	for _, e := range n.Entries {
		if e.Prop != nil && e.Prop.Name != "" && e.Prop.Key() == key {
			if pos < 0 {
				pos = len(kept)
			}
			continue
		}
		kept = append(kept, e)
	}
	if pos < 0 {
		pos = len(kept)
		for i, e := range kept {
			if e.Node != nil {
				pos = i
				break
			}
		}
	}
	n.Entries = append(kept[:pos:pos], append(news, kept[pos:]...)...)
}

func sameContents(old []*Line, lines []Line) bool {
	if len(old) != len(lines) {
		return false
	}
	for i := range old {
		if old[i].Content() != lines[i].Content() {
			return false
		}
	}
	return true
}

// Set replaces a single-valued property; an empty value with no params
// removes it.
func (n *Node) Set(key, params, value string) {
	if value == "" && params == "" {
		n.SetProps(key, nil)
		return
	}
	l := NewLine(key, params, value)
	if g, name, ok := strings.Cut(key, "."); ok {
		l.Group, l.Name = g, name
	}
	n.SetProps(key, []Line{l})
}

// Remove deletes every line with the given key.
func (n *Node) Remove(key string) { n.SetProps(key, nil) }

// RemoveChild deletes a subcomponent.
func (n *Node) RemoveChild(c *Node) {
	for i, e := range n.Entries {
		if e.Node == c {
			n.Entries = append(n.Entries[:i:i], n.Entries[i+1:]...)
			return
		}
	}
}

// AddChild appends a subcomponent.
func (n *Node) AddChild(c *Node) { n.Entries = append(n.Entries, Entry{Node: c}) }

// ReplaceChild puts c in the place of old.
func (n *Node) ReplaceChild(old, c *Node) {
	for i, e := range n.Entries {
		if e.Node == old {
			n.Entries[i] = Entry{Node: c}
			return
		}
	}
}

// Text writes the node alone (used to compare components).
func (n *Node) Text(eol string) string {
	var b strings.Builder
	n.write(&b, eol)
	return b.String()
}

// Content is the node's unfolded text, independent of folding and line
// endings: two components with equal Content mean the same.
func (n *Node) Content() string {
	var b strings.Builder
	b.WriteString(n.Name)
	for _, e := range n.Entries {
		b.WriteByte('\n')
		if e.Node != nil {
			b.WriteString(e.Node.Content())
		} else if e.Prop.Name != "" {
			b.WriteString(e.Prop.Content())
		}
	}
	return b.String()
}

// EscapeText escapes a TEXT value (RFC 5545 §3.3.11, RFC 6350 §3.4).
func EscapeText(s string) string {
	r := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`)
	return r.Replace(s)
}

// EscapeList escapes the items of a comma-separated TEXT list.
func EscapeList(items []string) string {
	out := make([]string, len(items))
	for i, s := range items {
		out[i] = EscapeText(s)
	}
	return strings.Join(out, ",")
}

// SplitList splits a comma-separated TEXT list value and unescapes each item.
func SplitList(value string) []string { return splitText(value) }

// QuoteParam quotes a parameter value when it holds ':', ';' or ','.
func QuoteParam(v string) string {
	if strings.ContainsAny(v, ":;,") {
		return `"` + strings.ReplaceAll(v, `"`, "'") + `"`
	}
	return v
}

// String helps debugging.
func (l Line) String() string { return fmt.Sprintf("%q", l.Content()) }

// ParseDurationValue reads a DURATION value (RFC 5545 §3.3.6): whole days
// (calendar days) and the exact rest in seconds.
func ParseDurationValue(s string) (days int, secs int64, err error) {
	d, err := parseDuration(s)
	return d.Days, d.Secs, err
}

// CheckRule reports whether an RRULE value can be expanded.
func CheckRule(s string) error {
	_, err := parseRule(s)
	return err
}
