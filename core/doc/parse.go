package doc

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"life/core/model"
)

// ErrEmpty is returned for a document with no content: saving an empty
// buffer aborts an edit (section 10, step 5).
var ErrEmpty = errors.New("doc: empty document")

// Parsed is the result of parsing a Life Markdown document. Item.CollectionID
// is not set: Collection holds the notebook slug, which the caller resolves.
type Parsed struct {
	Item       model.Item
	Collection string
	Keys       map[string]bool // frontmatter keys present in the source
}

// ErrorPrefix starts each line of the error block put at the top of a buffer
// that failed to parse (section 10, step 5). Parse skips such lines.
const ErrorPrefix = "# life: "

// Parse reads a Life Markdown document. defaultType is used when the
// frontmatter has no `type` key ("" makes the key required). Parse checks
// syntax and value kinds (a bool is a bool, a link is a ref); the caller runs
// Item.Validate after resolving the collection.
func Parse(src []byte, defaultType model.ItemType) (*Parsed, error) {
	text := normalize(src)
	text = stripErrorBlock(text)
	if strings.TrimSpace(text) == "" {
		return nil, ErrEmpty
	}
	front, body, frontLine, err := split(text)
	if err != nil {
		return nil, err
	}

	var root yaml.Node
	if err := yaml.Unmarshal([]byte(front), &root); err != nil {
		return nil, syntaxError(err, frontLine)
	}
	m := &yaml.Node{Kind: yaml.MappingNode}
	if len(root.Content) > 0 {
		m = root.Content[0]
	}
	if m.Kind == yaml.ScalarNode && m.ShortTag() == "!!null" {
		m = &yaml.Node{Kind: yaml.MappingNode}
	}
	if m.Kind != yaml.MappingNode {
		return nil, invalid("frontmatter", frontLine+m.Line-1, "want key: value pairs")
	}

	p := &Parsed{Keys: map[string]bool{}}
	it := &p.Item
	it.Body = body
	it.SchemaVer = model.SchemaVersion
	it.Extra = map[string]any{}
	it.Tags = []string{}
	it.Links = []model.Ref{}
	line := func(n *yaml.Node) int { return frontLine + n.Line - 1 }

	// Keys, values and duplicates first; the type decides which keys are meta.
	type kv struct{ k, v *yaml.Node }
	var pairs []kv
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if k.Kind != yaml.ScalarNode {
			return nil, invalid("frontmatter", line(k), "keys must be plain names")
		}
		if p.Keys[k.Value] {
			return nil, invalid(k.Value, line(k), "duplicate key")
		}
		p.Keys[k.Value] = true
		if v.Kind == yaml.AliasNode {
			v = v.Alias
		}
		pairs = append(pairs, kv{k, v})
	}

	it.Type = defaultType
	for _, e := range pairs {
		if e.k.Value == KeyType {
			s, err := scalarString(e.v, KeyType, line(e.v))
			if err != nil {
				return nil, err
			}
			if s == "" && defaultType != "" {
				break
			}
			t, err := model.ParseItemType(s)
			if err != nil {
				return nil, invalid(KeyType, line(e.v), "unknown item type %q", s)
			}
			it.Type = t
		}
	}
	if it.Type == "" {
		return nil, invalid(KeyType, frontLine, "missing")
	}
	meta, err := model.NewMeta(it.Type)
	if err != nil {
		return nil, err
	}
	// Fields absent from the document are unset, not defaulted: the template
	// (for new items) is where defaults come from.
	for _, f := range model.MetaFields(meta) {
		f.Set("")
	}
	it.Meta = meta

	for _, e := range pairs {
		k, v, ln := e.k.Value, e.v, line(e.v)
		var err error
		switch k {
		case KeyType:
		case KeyID:
			it.ID, err = scalarString(v, k, ln)
		case KeyTitle:
			it.Title, err = scalarString(v, k, ln)
		case KeyCollection:
			p.Collection, err = scalarString(v, k, ln)
		case KeyTags:
			var tags []string
			tags, err = stringList(v, k, ln, line)
			it.Tags = model.NormalizeTags(tags)
		case KeyLinks:
			var refs []string
			refs, err = stringList(v, k, ln, line)
			for _, r := range refs {
				ref, perr := model.ParseRef(strings.TrimSpace(r))
				if perr != nil {
					return nil, invalid(k, ln, "%s", message(perr))
				}
				it.Links = append(it.Links, ref)
			}
		case KeyPinned:
			it.Pinned, err = boolValue(v, k, ln)
		case KeyArchived:
			it.Archived, err = boolValue(v, k, ln)
		case KeyCreated:
			it.Created, err = timeValue(v, k, ln)
		case KeyUpdated:
			it.Updated, err = timeValue(v, k, ln)
		case KeyRev:
			it.Rev, err = intValue(v, k, ln)
		default:
			if f, ok := model.MetaFieldByName(meta, k); ok {
				if f.Kind == model.FieldList {
					var vals []string
					if vals, err = stringList(v, k, ln, line); err == nil {
						err = f.SetList(vals)
					}
					break
				}
				err = setMeta(f, v, ln)
				break
			}
			if model.LegacyKey(it.Type, k) {
				break // a field of an older schema, such as an article's read_status (decision 0127)
			}
			var val any
			if val, err = nodeValue(v); err != nil {
				err = invalid(k, ln, "%v", err)
			}
			it.Extra[k] = val
		}
		if err != nil {
			return nil, err
		}
	}
	if w, ok := meta.(model.WebMeta); ok && w.Web().Status == "" {
		w.Web().Status = model.WebDraft // as DecodeMeta reads it
	}
	it.Links = dedupeRefs(it.Links)
	return p, nil
}

// normalize removes a byte-order mark and converts CRLF and CR to LF.
func normalize(src []byte) string {
	src = bytes.TrimPrefix(src, []byte("\xef\xbb\xbf"))
	s := strings.ReplaceAll(string(src), "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// stripErrorBlock removes leading "# life: " lines and the blank line after
// them.
func stripErrorBlock(s string) string {
	stripped := false
	for strings.HasPrefix(s, strings.TrimSpace(ErrorPrefix)) {
		_, rest, _ := strings.Cut(s, "\n")
		s, stripped = rest, true
	}
	if stripped {
		s = strings.TrimLeft(s, "\n")
	}
	return s
}

// split separates frontmatter and body. frontLine is the line number of the
// first frontmatter line in the original text (after the error block). The
// body loses trailing newlines (decision 0012).
func split(s string) (front, body string, frontLine int, err error) {
	first, rest, _ := strings.Cut(s, "\n")
	if strings.TrimRight(first, " \t") != "---" {
		return "", "", 0, invalid("frontmatter", 1, "the document must start with a --- line")
	}
	lines := strings.SplitAfter(rest, "\n")
	for i, l := range lines {
		if t := strings.TrimRight(l, " \t\n"); t == "---" || t == "..." {
			front = strings.Join(lines[:i], "")
			body = strings.Join(lines[i+1:], "")
			return front, strings.TrimRight(body, "\n"), 2, nil
		}
	}
	return "", "", 0, invalid("frontmatter", 1, "no closing --- line")
}

var yamlLine = regexp.MustCompile(`line (\d+)`)

func syntaxError(err error, frontLine int) error {
	msg := strings.TrimPrefix(err.Error(), "yaml: ")
	msg = yamlLine.ReplaceAllStringFunc(msg, func(m string) string {
		n, _ := strconv.Atoi(strings.TrimPrefix(m, "line "))
		return "line " + strconv.Itoa(n+frontLine-1)
	})
	return &model.ValidationError{Field: "frontmatter", Msg: msg}
}

func invalid(field string, line int, format string, args ...any) error {
	return &model.ValidationError{Field: field, Msg: fmt.Sprintf("line %d: ", line) + fmt.Sprintf(format, args...)}
}

// scalarString returns the text of a scalar; null gives "".
func scalarString(n *yaml.Node, k string, ln int) (string, error) {
	if n.Kind != yaml.ScalarNode {
		return "", invalid(k, ln, "want a single value")
	}
	if n.ShortTag() == "!!null" {
		return "", nil
	}
	return n.Value, nil
}

// stringList accepts a sequence of scalars, a single scalar or null.
func stringList(n *yaml.Node, k string, ln int, line func(*yaml.Node) int) ([]string, error) {
	switch n.Kind {
	case yaml.ScalarNode:
		if n.ShortTag() == "!!null" || n.Value == "" {
			return nil, nil
		}
		return []string{n.Value}, nil
	case yaml.SequenceNode:
		out := make([]string, 0, len(n.Content))
		for _, c := range n.Content {
			if c.Kind == yaml.AliasNode {
				c = c.Alias
			}
			if c.Kind != yaml.ScalarNode || c.ShortTag() == "!!null" {
				return nil, invalid(k, line(c), "want a list of plain values")
			}
			out = append(out, c.Value)
		}
		return out, nil
	}
	return nil, invalid(k, ln, "want a list, e.g. [a, b]")
}

func boolValue(n *yaml.Node, k string, ln int) (bool, error) {
	if n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null" {
		return false, nil
	}
	if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!bool" {
		return false, invalid(k, ln, "want true or false")
	}
	var b bool
	if err := n.Decode(&b); err != nil {
		return false, invalid(k, ln, "want true or false")
	}
	return b, nil
}

func intValue(n *yaml.Node, k string, ln int) (int64, error) {
	if n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null" {
		return 0, nil
	}
	var i int64
	if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!int" || n.Decode(&i) != nil {
		return 0, invalid(k, ln, "want a whole number")
	}
	return i, nil
}

func timeValue(n *yaml.Node, k string, ln int) (model.Timestamp, error) {
	s, err := scalarString(n, k, ln)
	if err != nil || s == "" {
		return model.Timestamp{}, err
	}
	t, perr := time.Parse(time.RFC3339Nano, s)
	if perr != nil {
		return model.Timestamp{}, invalid(k, ln, "%q: want a time like 2026-11-23T19:20:00.000+01:00", s)
	}
	return model.Timestamp{Time: t.UTC().Truncate(time.Millisecond)}, nil
}

func setMeta(f model.MetaField, n *yaml.Node, ln int) error {
	if n.Kind != yaml.ScalarNode {
		return invalid(f.Name, ln, "want a single value")
	}
	if n.ShortTag() == "!!null" {
		return f.Set("")
	}
	if f.Kind == model.FieldInt && n.ShortTag() != "!!int" {
		return invalid(f.Name, ln, "want a whole number")
	}
	if err := f.Set(n.Value); err != nil {
		return invalid(f.Name, ln, "%s", message(err))
	}
	return nil
}

func dedupeRefs(refs []model.Ref) []model.Ref {
	out := make([]model.Ref, 0, len(refs))
	seen := map[model.Ref]bool{}
	for _, r := range refs {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// message returns a ValidationError's text without its field name.
func message(err error) string {
	var ve *model.ValidationError
	if errors.As(err, &ve) {
		return ve.Msg
	}
	return err.Error()
}

// Frontmatter reads the frontmatter mapping and the body of a Life Markdown
// document, for other document forms (core/davdoc). line converts a node's
// line to the line in src. An empty document is ErrEmpty.
func Frontmatter(src []byte) (m *yaml.Node, body string, line func(*yaml.Node) int, err error) {
	text := stripErrorBlock(normalize(src))
	if strings.TrimSpace(text) == "" {
		return nil, "", nil, ErrEmpty
	}
	front, body, frontLine, err := split(text)
	if err != nil {
		return nil, "", nil, err
	}
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(front), &root); err != nil {
		return nil, "", nil, syntaxError(err, frontLine)
	}
	m = &yaml.Node{Kind: yaml.MappingNode}
	if len(root.Content) > 0 {
		m = root.Content[0]
	}
	if m.Kind == yaml.ScalarNode && m.ShortTag() == "!!null" {
		m = &yaml.Node{Kind: yaml.MappingNode}
	}
	if m.Kind != yaml.MappingNode {
		return nil, "", nil, invalid("frontmatter", frontLine+m.Line-1, "want key: value pairs")
	}
	return m, body, func(n *yaml.Node) int { return frontLine + n.Line - 1 }, nil
}

// StringNode is the YAML node Render uses for a string: plain when it reads
// back as the same string, a timestamp-looking date kept plain, control
// characters double-quoted.
func StringNode(s string) *yaml.Node { return strNode(s) }

// FlowShortLists sets flow style on the top-level lists of scalars that fit
// on one line (decision 0012).
func FlowShortLists(m *yaml.Node) error { return chooseListStyles(m) }
