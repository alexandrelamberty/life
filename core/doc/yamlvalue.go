package doc

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// Values in `extra` are kept as JSON-compatible values, because the items
// table stores them as JSON: nil, bool, string, json.Number, []any and
// map[string]any. Numbers keep their text so 3.0 stays 3.0, and YAML
// timestamps stay strings, so a value is written back as the user typed it.

// nodeValue converts a YAML node to a JSON-compatible value.
func nodeValue(n *yaml.Node) (any, error) {
	switch n.Kind {
	case yaml.AliasNode:
		return nodeValue(n.Alias)
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return nil, nil
		}
		return nodeValue(n.Content[0])
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			v, err := nodeValue(c)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case yaml.MappingNode:
		out := make(map[string]any, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode {
				return nil, fmt.Errorf("line %d: mapping keys must be scalars", k.Line)
			}
			if _, dup := out[k.Value]; dup {
				return nil, fmt.Errorf("line %d: duplicate key %q", k.Line, k.Value)
			}
			v, err := nodeValue(n.Content[i+1])
			if err != nil {
				return nil, err
			}
			out[k.Value] = v
		}
		return out, nil
	case yaml.ScalarNode:
		return scalarValue(n)
	}
	return nil, fmt.Errorf("line %d: unsupported YAML node", n.Line)
}

func scalarValue(n *yaml.Node) (any, error) {
	switch n.ShortTag() {
	case "!!null":
		return nil, nil
	case "!!bool":
		var b bool
		if err := n.Decode(&b); err != nil {
			return nil, fmt.Errorf("line %d: %v", n.Line, err)
		}
		return b, nil
	case "!!int":
		var i int64
		if err := n.Decode(&i); err != nil {
			return n.Value, nil // too large: keep the text
		}
		return json.Number(strconv.FormatInt(i, 10)), nil
	case "!!float":
		if json.Valid([]byte(n.Value)) {
			return json.Number(n.Value), nil
		}
		var f float64
		if err := n.Decode(&f); err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
			return n.Value, nil // .inf, .nan: no JSON form, keep the text
		}
		return json.Number(strconv.FormatFloat(f, 'g', -1, 64)), nil
	default: // !!str, !!timestamp, !!binary, custom tags: keep the text
		return n.Value, nil
	}
}

// Strings that YAML reads as a timestamp when written plain are written
// plain, not quoted, so `when: 2026-12-01` survives a round trip unchanged.
var maybeTimestamp = regexp.MustCompile(`^\d{4}-\d`)

// Strings with control characters (newline, tab, ...) are always written
// double-quoted with escapes: the YAML encoder's block styles cannot hold
// every such string (a line starting with a tab does not read back).
func strNode(s string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
	switch {
	case strings.ContainsFunc(s, unicode.IsControl):
		n.Style = yaml.DoubleQuotedStyle
	case maybeTimestamp.MatchString(s) && resolvesTo(s, "!!timestamp"):
		n.Tag = "!!timestamp"
	}
	return n
}

// resolvesTo reports whether s, written as a plain scalar, has the given tag.
func resolvesTo(s, tag string) bool {
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(s), &n); err != nil || len(n.Content) != 1 {
		return false
	}
	c := n.Content[0]
	return c.Kind == yaml.ScalarNode && c.Style == 0 && c.Value == s && c.ShortTag() == tag
}

func nullNode() *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"} }

// valueNode converts a JSON-compatible value to a YAML node. Maps are written
// with sorted keys so rendering is deterministic.
func valueNode(v any) (*yaml.Node, error) {
	switch x := v.(type) {
	case nil:
		return nullNode(), nil
	case bool:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(x)}, nil
	case string:
		return strNode(x), nil
	case json.Number:
		tag := "!!float"
		if _, err := x.Int64(); err == nil {
			tag = "!!int"
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: x.String()}, nil
	case int:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(x)}, nil
	case int64:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatInt(x, 10)}, nil
	case float64:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: strconv.FormatFloat(x, 'g', -1, 64)}, nil
	case []any:
		n := &yaml.Node{Kind: yaml.SequenceNode}
		for _, e := range x {
			c, err := valueNode(e)
			if err != nil {
				return nil, err
			}
			n.Content = append(n.Content, c)
		}
		return n, nil
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		n := &yaml.Node{Kind: yaml.MappingNode}
		for _, k := range keys {
			c, err := valueNode(x[k])
			if err != nil {
				return nil, err
			}
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}, c)
		}
		return n, nil
	}
	return nil, fmt.Errorf("unsupported value of type %T", v)
}

// NormalizeValue converts a value decoded from JSON with UseNumber, or built
// in Go, to the form nodeValue produces, so that comparisons and renders do
// not depend on where a value came from.
func NormalizeValue(v any) (any, error) {
	n, err := valueNode(v)
	if err != nil {
		return nil, err
	}
	return nodeValue(n)
}

// ParseValue reads a single YAML value typed on a command line (`life set
// key=value`) into the same form as an extra key in a document: `3` is a
// number, `true` a bool, `[a, b]` a list, anything else text.
func ParseValue(s string) (any, error) {
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(s), &n); err != nil {
		return s, nil // not YAML: plain text
	}
	if len(n.Content) == 0 {
		return nil, nil
	}
	return nodeValue(n.Content[0])
}
