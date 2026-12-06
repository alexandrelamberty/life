package merge

import (
	"slices"
	"strconv"
	"strings"

	"life/core/ical"
)

// DavResult is the outcome of merging a DAV object.
type DavResult struct {
	// Raw is the merged object. It is the remote text with only the changed
	// properties and components rewritten (section 9).
	Raw string
	// Conflicts names the properties (and components) both sides changed
	// differently, as "VEVENT SUMMARY" or "VCARD EMAIL". Remote won each;
	// the whole local raw must be recorded (section 9).
	Conflicts []string
}

// Conflict reports whether something of the local version was lost.
func (r DavResult) Conflict() bool { return len(r.Conflicts) > 0 }

// Dav merges a local and a remote version of an iCalendar or vCard object
// that both started from base (section 9). base is "" when the client has no
// base: every difference then is a conflict that remote wins, except that
// components and repeated properties present on one side only are kept.
//
// Rules:
//   - Components are matched by name and UID + RECURRENCE-ID (events, tasks,
//     journals), TZID (time zones), UID or content (alarms, others).
//   - Properties merge one by one, by name (with its vCard group). A
//     repeated property (ATTENDEE, CATEGORIES, EXDATE, EMAIL, TEL, ADR, …)
//     merges as a set of lines; attendees are matched by address.
//   - DTSTAMP, LAST-MODIFIED, PRODID and REV never conflict (remote wins);
//     SEQUENCE takes the larger value.
//
// When a side cannot be parsed, or the result is not a valid object with the
// remote UID, the remote text wins as a whole and the local one is a
// conflict. Dav is pure and deterministic.
func Dav(base, local, remote string) DavResult {
	switch {
	case local == remote:
		return DavResult{Raw: remote}
	case base != "" && base == local:
		return DavResult{Raw: remote}
	case base != "" && base == remote:
		return DavResult{Raw: local}
	}
	whole := DavResult{Raw: remote, Conflicts: []string{"object"}}
	r, err := ical.ParseLines(remote)
	if err != nil {
		return whole
	}
	l, err := ical.ParseLines(local)
	if err != nil || l.Root.Name != r.Root.Name {
		return whole
	}
	var b *ical.Node
	if base != "" {
		if bd, err := ical.ParseLines(base); err == nil && bd.Root.Name == r.Root.Name {
			b = bd.Root
		}
	}
	m := &davMerger{}
	out := r.Clone()
	m.node(b, l.Root, out.Root, b != nil)
	raw := out.String()
	if !validLike(raw, remote) {
		return whole
	}
	return DavResult{Raw: raw, Conflicts: m.conflicts}
}

// validLike reports whether raw is a valid object with the same UID and
// component as remote.
func validLike(raw, remote string) bool {
	ro, err := ical.Parse([]byte(remote), "merge")
	if err != nil {
		// The remote is the server's state; if it does not parse here, the
		// merge must not make it worse.
		return true
	}
	o, err := ical.Parse([]byte(raw), "merge")
	return err == nil && o.UID == ro.UID && o.Component == ro.Component
}

type davMerger struct {
	conflicts []string
}

func (m *davMerger) conflict() bool { return len(m.conflicts) > 0 }

func (m *davMerger) add(what string) {
	if !slices.Contains(m.conflicts, what) {
		m.conflicts = append(m.conflicts, what)
	}
}

// node merges l into out, a copy of the remote node; b is the base node, nil
// when there is none or the component is new on both sides.
func (m *davMerger) node(b, l, out *ical.Node, hasBase bool) {
	m.props(b, l, out, hasBase)
	m.children(b, l, out, hasBase)
}

// props merges the property lines key by key.
func (m *davMerger) props(b, l, out *ical.Node, hasBase bool) {
	var keys []string
	seen := map[string]bool{}
	for _, n := range []*ical.Node{out, l, b} {
		if n == nil {
			continue
		}
		for _, p := range n.Props("") {
			if k := p.Key(); !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	for _, k := range keys {
		lb, ll, lr := propsOf(b, k), propsOf(l, k), propsOf(out, k)
		name := k[strings.LastIndexByte(k, '.')+1:]
		if repeated[name] {
			m.set(out, k, lb, ll, lr, hasBase)
			continue
		}
		cb, cl, cr := contents(lb), contents(ll), contents(lr)
		switch {
		case cl == cr:
		case hasBase && cb == cr:
			out.SetProps(k, values(ll))
		case hasBase && cb == cl:
		case name == "SEQUENCE" || name == "X-MOZ-GENERATION":
			if number(ll) > number(lr) {
				out.SetProps(k, values(ll))
			}
		case metadata[name]:
		default:
			m.add(out.Name + " " + k)
		}
	}
}

// set merges a repeated property as a set of lines, each matched by its
// identity: base + additions − removals of both sides. A line both sides
// changed differently (an attendee's status) keeps the remote version.
func (m *davMerger) set(out *ical.Node, key string, lb, ll, lr []*ical.Line, hasBase bool) {
	bm, lm, rm := identities(lb), identities(ll), identities(lr)
	var ids []string
	seen := map[string]bool{}
	for _, side := range [][]*ical.Line{lr, ll} {
		for _, id := range identityList(side) {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	var lines []ical.Line
	for _, id := range ids {
		cb, cl, cr := contentOf(bm[id]), contentOf(lm[id]), contentOf(rm[id])
		pick := rm[id]
		switch {
		case cl == cr:
		case hasBase && cb == cr:
			pick = lm[id]
		case hasBase && cb == cl:
		case !hasBase && (cl == "" || cr == ""):
			// Without a base, a line on one side only is kept.
			if pick == nil {
				pick = lm[id]
			}
		default:
			m.add(out.Name + " " + key)
		}
		if pick != nil {
			lines = append(lines, *pick)
		}
	}
	out.SetProps(key, lines)
}

// children merges subcomponents matched by childKey.
func (m *davMerger) children(b, l, out *ical.Node, hasBase bool) {
	bk, lk, rk := childMap(b), childMap(l), childMap(out)
	// Remote order first, then components only local has.
	for _, k := range childKeys(out) {
		rc, lc := rk[k], lk[k]
		bc := bk[k]
		switch {
		case lc != nil:
			if rc.Content() == lc.Content() {
				continue
			}
			if !strings.Contains(k, "~") {
				// Matched by identity, not content: merge inside.
				m.node(bc, lc, rc, hasBase && bc != nil)
				continue
			}
		case hasBase && bc != nil:
			// Deleted locally: gone unless remote changed it meanwhile.
			if bc.Content() == rc.Content() {
				out.RemoveChild(rc)
			} else {
				m.add(out.Name + " " + rc.Name)
			}
		}
	}
	for _, k := range childKeys(l) {
		if rk[k] != nil {
			continue
		}
		lc, bc := lk[k], bk[k]
		if hasBase && bc != nil {
			// Deleted remotely: stays deleted; a local change to it is lost.
			if bc.Content() != lc.Content() {
				m.add(out.Name + " " + lc.Name)
			}
			continue
		}
		insertChild(out, lc.Clone())
	}
}

// insertChild adds c: time zones before the first other component, so they
// come before their first use; other components at the end.
func insertChild(n, c *ical.Node) {
	if c.Name != "VTIMEZONE" {
		n.AddChild(c)
		return
	}
	for i, e := range n.Entries {
		if e.Node != nil && e.Node.Name != "VTIMEZONE" {
			n.Entries = slices.Insert(n.Entries, i, ical.Entry{Node: c})
			return
		}
	}
	n.AddChild(c)
}

// childKey identifies a subcomponent across versions. Keys containing "~"
// match by content.
func childKey(c *ical.Node) string {
	val := func(name string) string {
		if p := c.Prop(name); p != nil {
			return strings.TrimSpace(p.Value)
		}
		return ""
	}
	switch c.Name {
	case "VEVENT", "VTODO", "VJOURNAL":
		return c.Name + "|" + val("UID") + "|" + recurrenceKey(c.Prop("RECURRENCE-ID"))
	case "VTIMEZONE":
		return c.Name + "|" + val("TZID")
	case "VALARM":
		if uid := val("UID"); uid != "" {
			return c.Name + "|" + uid
		}
	}
	return c.Name + "~" + c.Content()
}

// recurrenceKey normalises a RECURRENCE-ID to compare overrides: its value
// with the TZID, ignoring other parameters.
func recurrenceKey(p *ical.Line) string {
	if p == nil {
		return ""
	}
	tz, _ := p.Param("TZID")
	return tz + "|" + strings.TrimSpace(p.Value)
}

func childKeys(n *ical.Node) []string {
	if n == nil {
		return nil
	}
	var keys []string
	count := map[string]int{}
	for _, c := range n.Children("") {
		k := childKey(c)
		count[k]++
		if count[k] > 1 {
			k += "#" + strconv.Itoa(count[k])
		}
		keys = append(keys, k)
	}
	return keys
}

func childMap(n *ical.Node) map[string]*ical.Node {
	out := map[string]*ical.Node{}
	if n == nil {
		return out
	}
	cs := n.Children("")
	for i, k := range childKeys(n) {
		out[k] = cs[i]
	}
	return out
}

// repeated are the properties that may appear several times and merge as
// sets (RFC 5545, RFC 6350).
var repeated = map[string]bool{
	"ATTACH": true, "ATTENDEE": true, "CATEGORIES": true, "COMMENT": true, "CONTACT": true,
	"EXDATE": true, "RDATE": true, "RELATED-TO": true, "RESOURCES": true, "REQUEST-STATUS": true,
	"IMAGE": true, "CONFERENCE": true,
	"EMAIL": true, "TEL": true, "ADR": true, "URL": true, "IMPP": true, "NICKNAME": true,
	"MEMBER": true, "RELATED": true, "X-SOCIALPROFILE": true, "LANG": true,
}

// metadata changes with every save and is never worth a conflict.
var metadata = map[string]bool{
	"DTSTAMP": true, "LAST-MODIFIED": true, "PRODID": true, "REV": true,
}

func propsOf(n *ical.Node, key string) []*ical.Line {
	if n == nil {
		return nil
	}
	return n.Props(key)
}

func contents(ls []*ical.Line) string {
	cs := make([]string, len(ls))
	for i, l := range ls {
		cs[i] = l.Content()
	}
	return strings.Join(cs, "\n")
}

func contentOf(l *ical.Line) string {
	if l == nil {
		return ""
	}
	return l.Content()
}

func values(ls []*ical.Line) []ical.Line {
	out := make([]ical.Line, len(ls))
	for i, l := range ls {
		out[i] = *l
	}
	return out
}

func number(ls []*ical.Line) int {
	if len(ls) == 0 {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(ls[0].Value))
	return n
}

// identity matches a repeated line across versions: attendees by address,
// other lines by their whole content.
func identity(l *ical.Line) string {
	if l.Name == "ATTENDEE" {
		return "ATTENDEE|" + strings.ToLower(strings.TrimSpace(l.Value))
	}
	return l.Content()
}

func identityList(ls []*ical.Line) []string {
	ids := make([]string, 0, len(ls))
	count := map[string]int{}
	for _, l := range ls {
		id := identity(l)
		count[id]++
		if count[id] > 1 {
			id += "#" + strconv.Itoa(count[id])
		}
		ids = append(ids, id)
	}
	return ids
}

func identities(ls []*ical.Line) map[string]*ical.Line {
	out := map[string]*ical.Line{}
	for i, id := range identityList(ls) {
		out[id] = ls[i]
	}
	return out
}
