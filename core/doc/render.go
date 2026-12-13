// Package doc renders and parses Life Markdown (section 10): YAML frontmatter
// between `---` lines, then the Markdown body. Rendering is deterministic: the
// same item always gives the same bytes.
package doc

import (
	"bytes"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"life/core/model"
)

// Common field names, in frontmatter order (section 5).
const (
	KeyID         = "id"
	KeyType       = "type"
	KeyTitle      = "title"
	KeyCollection = "collection"
	KeyTags       = "tags"
	KeyLinks      = "links"
	KeyPinned     = "pinned"
	KeyArchived   = "archived"
	KeyCreated    = "created"
	KeyUpdated    = "updated"
	KeyRev        = "rev"
)

// ReadOnlyKeys are the fields an edit cannot change (section 10, step 6).
var ReadOnlyKeys = []string{KeyID, KeyType, KeyCreated, KeyUpdated, KeyRev}

// reserved lists every key with a fixed meaning; anything else is extra.
var reserved = map[string]bool{
	KeyID: true, KeyType: true, KeyTitle: true, KeyCollection: true, KeyTags: true, KeyLinks: true,
	KeyPinned: true, KeyArchived: true, KeyCreated: true, KeyUpdated: true, KeyRev: true,
}

// TimeLayout is how created/updated appear in documents: local or UTC time
// with offset and milliseconds (decision 0007).
const TimeLayout = "2006-01-02T15:04:05.000Z07:00"

// maxFlowLine is the longest `key: [a, b]` line written in flow style
// (decision 0012).
const maxFlowLine = 80

// Options control rendering.
type Options struct {
	// Location for created/updated. nil means time.Local. Exports use UTC.
	Location *time.Location
}

func (o Options) loc() *time.Location {
	if o.Location == nil {
		return time.Local
	}
	return o.Location
}

// Render returns the Life Markdown form of it. collection is the slug of the
// item's notebook (the item stores only its ID).
func Render(it *model.Item, collection string, opt Options) ([]byte, error) {
	m := &yaml.Node{Kind: yaml.MappingNode}
	add := func(k string, v *yaml.Node) {
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}, v)
	}
	add(KeyID, strNode(it.ID))
	add(KeyType, strNode(string(it.Type)))
	add(KeyTitle, strNode(it.Title))
	add(KeyCollection, strNode(collection))
	add(KeyTags, strSeq(it.Tags))
	links := make([]string, len(it.Links))
	for i, l := range it.Links {
		links[i] = l.String()
	}
	add(KeyLinks, strSeq(links))
	add(KeyPinned, boolNode(it.Pinned))
	add(KeyArchived, boolNode(it.Archived))

	if it.Meta == nil {
		return nil, fmt.Errorf("doc: item %s has no meta", it.ID)
	}
	for _, f := range model.MetaFields(it.Meta) {
		switch v := f.Value().(type) {
		case nil:
			if f.Kind == model.FieldList {
				add(f.Name, strSeq(nil)) // [] as tags and links
				break
			}
			add(f.Name, nullNode())
		case int:
			add(f.Name, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(v)})
		case string:
			add(f.Name, strNode(v))
		case []any: // a list field (decision 0065)
			add(f.Name, strSeq(f.List()))
		}
	}

	for _, k := range sortedKeys(it.Extra) {
		if reserved[k] {
			return nil, fmt.Errorf("doc: extra key %q is reserved", k)
		}
		if _, ok := model.MetaFieldByName(it.Meta, k); ok {
			return nil, fmt.Errorf("doc: extra key %q is a %s field", k, it.Type)
		}
		v, err := valueNode(it.Extra[k])
		if err != nil {
			return nil, fmt.Errorf("doc: extra key %q: %w", k, err)
		}
		add(k, v)
	}

	add(KeyCreated, timeNode(it.Created, opt.loc()))
	add(KeyUpdated, timeNode(it.Updated, opt.loc()))
	add(KeyRev, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatInt(it.Rev, 10)})

	if err := chooseListStyles(m); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString("---\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(m); err != nil {
		return nil, fmt.Errorf("doc: encode frontmatter: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	buf.WriteString("---\n")
	if it.Body != "" {
		buf.WriteString(it.Body)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

func boolNode(b bool) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(b)}
}

func strSeq(ss []string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.SequenceNode}
	for _, s := range ss {
		n.Content = append(n.Content, strNode(s))
	}
	return n
}

func timeNode(t model.Timestamp, loc *time.Location) *yaml.Node {
	if t.IsZero() {
		return nullNode()
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!timestamp", Value: t.In(loc).Format(TimeLayout)}
}

// chooseListStyles sets flow style on every top-level sequence of scalars
// whose `key: [a, b]` line fits in maxFlowLine characters. Nested sequences
// and sequences holding collections stay in block style.
func chooseListStyles(m *yaml.Node) error {
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if v.Kind != yaml.SequenceNode || !allScalars(v) {
			continue
		}
		if len(v.Content) == 0 {
			v.Style = yaml.FlowStyle
			continue
		}
		v.Style = yaml.FlowStyle
		one := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{k, v}}
		b, err := yaml.Marshal(one)
		if err != nil {
			return fmt.Errorf("doc: encode %s: %w", k.Value, err)
		}
		if l := bytes.TrimRight(b, "\n"); utf8.RuneCount(l) > maxFlowLine || bytes.ContainsRune(l, '\n') {
			v.Style = 0
		}
	}
	return nil
}

func allScalars(n *yaml.Node) bool {
	for _, c := range n.Content {
		if c.Kind != yaml.ScalarNode {
			return false
		}
	}
	return true
}
