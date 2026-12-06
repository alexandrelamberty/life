package dav

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"
)

// XML namespaces.
const (
	nsDAV     = "DAV:"
	nsCalDAV  = "urn:ietf:params:xml:ns:caldav"
	nsCardDAV = "urn:ietf:params:xml:ns:carddav"
	nsCS      = "http://calendarserver.org/ns/"
	nsApple   = "http://apple.com/ns/ical/"
)

// prefixes used in responses. Every response declares all of them on its
// root element.
var prefixes = map[string]string{nsDAV: "d", nsCalDAV: "c", nsCardDAV: "card", nsCS: "cs", nsApple: "ical"}

func nsDecl() string {
	ns := make([]string, 0, len(prefixes))
	for n := range prefixes {
		ns = append(ns, n)
	}
	sort.Strings(ns)
	var b strings.Builder
	for _, n := range ns {
		fmt.Fprintf(&b, ` xmlns:%s="%s"`, prefixes[n], n)
	}
	return b.String()
}

// name is a qualified XML name, written "{ns}local" as a map key.
type name = xml.Name

func key(n name) string { return "{" + n.Space + "}" + n.Local }

func parseKey(k string) (name, bool) {
	if !strings.HasPrefix(k, "{") {
		return name{}, false
	}
	ns, local, ok := strings.Cut(k[1:], "}")
	if !ok || local == "" {
		return name{}, false
	}
	return name{Space: ns, Local: local}, true
}

// node is a parsed request element.
type node struct {
	Name     name
	Attr     []xml.Attr
	Children []*node
	Text     string // character data directly inside, trimmed
}

func (n *node) attr(local string) string {
	for _, a := range n.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func (n *node) child(space, local string) *node {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Name.Space == space && c.Name.Local == local {
			return c
		}
	}
	return nil
}

func (n *node) all(space, local string) []*node {
	var out []*node
	for _, c := range n.Children {
		if c.Name.Space == space && c.Name.Local == local {
			out = append(out, c)
		}
	}
	return out
}

// maxXMLDepth bounds request nesting.
const maxXMLDepth = 64

// parseXML reads a request body into a tree. An empty body is nil.
func parseXML(r io.Reader) (*node, error) {
	dec := xml.NewDecoder(r)
	var stack []*node
	var root *node
	var text []*strings.Builder
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) >= maxXMLDepth {
				return nil, fmt.Errorf("XML nested too deeply")
			}
			n := &node{Name: t.Name, Attr: t.Attr}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.Children = append(p.Children, n)
			} else if root == nil {
				root = n
			} else {
				return nil, fmt.Errorf("more than one root element")
			}
			stack = append(stack, n)
			text = append(text, &strings.Builder{})
		case xml.EndElement:
			n := stack[len(stack)-1]
			n.Text = strings.TrimSpace(text[len(text)-1].String())
			stack, text = stack[:len(stack)-1], text[:len(text)-1]
		case xml.CharData:
			if len(text) > 0 {
				text[len(text)-1].Write(t)
			}
		}
	}
	if len(stack) > 0 {
		return nil, fmt.Errorf("unterminated XML")
	}
	return root, nil
}

// fragment renders the content of n (its children, or its text) as a
// self-contained XML fragment: every element declares its namespace. It is
// how dead properties are stored (collections.props).
func (n *node) fragment() string {
	if len(n.Children) == 0 {
		return escape(n.Text)
	}
	var b strings.Builder
	for _, c := range n.Children {
		c.render(&b)
	}
	return b.String()
}

func (n *node) render(b *strings.Builder) {
	fmt.Fprintf(b, `<%s xmlns="%s"`, n.Name.Local, escape(n.Name.Space))
	for _, a := range n.Attr {
		if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" || a.Name.Space != "" {
			continue
		}
		fmt.Fprintf(b, ` %s="%s"`, a.Name.Local, escape(a.Value))
	}
	if len(n.Children) == 0 && n.Text == "" {
		b.WriteString("/>")
		return
	}
	b.WriteString(">")
	if len(n.Children) == 0 {
		b.WriteString(escape(n.Text))
	}
	for _, c := range n.Children {
		c.render(b)
	}
	fmt.Fprintf(b, "</%s>", n.Name.Local)
}

func escape(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// tag returns the prefixed name of n for responses. Names in a namespace
// without a prefix get an inline declaration.
func open(n name) (start, end string) {
	if p, ok := prefixes[n.Space]; ok {
		return "<" + p + ":" + n.Local, "</" + p + ":" + n.Local + ">"
	}
	return fmt.Sprintf(`<x:%s xmlns:x="%s"`, n.Local, escape(n.Space)), "</x:" + n.Local + ">"
}

// elem writes <n>inner</n>; inner is XML already.
func elem(b *strings.Builder, n name, inner string) {
	s, e := open(n)
	if inner == "" {
		b.WriteString(s + "/>")
		return
	}
	b.WriteString(s + ">" + inner + e)
}

// el is elem for the fixed namespaces, returning the string.
func el(space, local, inner string) string {
	var b strings.Builder
	elem(&b, name{Space: space, Local: local}, inner)
	return b.String()
}
