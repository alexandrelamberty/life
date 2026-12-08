package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Writing config.toml by key (decision 0040). The desktop app changes one
// setting at a time; the file is the user's, so only the lines of the keys
// that change are touched: comments, order and spacing stay. A key the
// file does not set yet goes where its commented-out example is, else at
// the end of its table, which is created at the end of the file when
// missing. The result must load without new warnings, else nothing is
// written.

// Change sets Key (dotted, as in docs/configuration.md) to Value: a string,
// bool, int, or []string. A nil Value removes the key, so its default
// applies again.
type Change struct {
	Key   string
	Value any
}

// ErrHandEdit: the file's layout leaves no safe place for a key (an inline
// table, or a dotted key that already defines its table).
var ErrHandEdit = errors.New("cannot change this key here; edit config.toml by hand")

// SetKeys applies changes to the config file at path and writes it back
// atomically. A missing file starts from Template.
func SetKeys(path string, changes []Change) error {
	data, err := os.ReadFile(path)
	perm := fs.FileMode(0o600)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		data = []byte(Template)
	case err != nil:
		return err
	default:
		if st, err := os.Stat(path); err == nil {
			perm = st.Mode().Perm()
		}
	}
	out, err := EditKeys(data, changes)
	if err != nil {
		return err
	}
	if bytes.Equal(out, data) {
		if _, serr := os.Stat(path); serr == nil {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// EditKeys returns data with changes applied. data must load (see Load);
// so must the result, without warnings data did not have.
func EditKeys(data []byte, changes []Change) ([]byte, error) {
	before, err := check(data)
	if err != nil {
		return nil, fmt.Errorf("config.toml has an error; fix it first: %w", err)
	}
	doc := splitLines(data)
	for _, ch := range changes {
		path, err := splitKey(ch.Key)
		if err != nil {
			return nil, err
		}
		val := ""
		if ch.Value != nil {
			if val, err = encodeValue(ch.Value); err != nil {
				return nil, fmt.Errorf("%s: %w", ch.Key, err)
			}
		}
		if doc, err = doc.set(path, val, ch.Value == nil); err != nil {
			return nil, fmt.Errorf("%s: %w", ch.Key, err)
		}
	}
	out := doc.bytes()
	after, err := check(out)
	if errors.Is(err, errSyntax) {
		return nil, ErrHandEdit
	}
	if err != nil {
		return nil, err // a value the rules refuse
	}
	for _, w := range after {
		if !contains(before, w) {
			return nil, fmt.Errorf("%s", strings.TrimSuffix(w, " ignored"))
		}
	}
	return out, nil
}

var errSyntax = errors.New("not valid TOML")

// check decodes and validates a config file's content.
func check(data []byte) ([]string, error) {
	c := Default()
	warnings, err := decode(data, &c)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errSyntax, err)
	}
	return warnings, c.Validate()
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

// FileKeys returns the dotted keys data sets, values of tables flattened:
// app.run.languages.node, not app.run.languages.
func FileKeys(data []byte) map[string]bool {
	var m map[string]any
	if toml.Unmarshal(data, &m) != nil {
		return nil
	}
	out := map[string]bool{}
	var walk func(prefix string, m map[string]any)
	walk = func(prefix string, m map[string]any) {
		for k, v := range m {
			if sub, ok := v.(map[string]any); ok {
				walk(prefix+k+".", sub)
				continue
			}
			out[prefix+k] = true
		}
	}
	walk("", m)
	return out
}

// ---- values ----

func encodeValue(v any) (string, error) {
	switch v := v.(type) {
	case string:
		return quote(v), nil
	case bool:
		return strconv.FormatBool(v), nil
	case int:
		return strconv.Itoa(v), nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case []string:
		parts := make([]string, len(v))
		for i, s := range v {
			parts[i] = quote(s)
		}
		return "[" + strings.Join(parts, ", ") + "]", nil
	}
	return "", fmt.Errorf("unsupported value %T", v)
}

// quote writes s as a TOML basic string.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func quoteKey(k string) string {
	if bareKey.MatchString(k) {
		return k
	}
	return quote(k)
}

// splitKey splits a dotted key; a segment may be quoted ("c++").
func splitKey(key string) ([]string, error) {
	path, rest, ok := parseKey(key)
	if !ok || strings.TrimSpace(rest) != "" || len(path) == 0 {
		return nil, fmt.Errorf("bad key %q", key)
	}
	return path, nil
}

// parseKey reads a dotted key at the start of s (after spaces) and returns
// its segments and what follows.
func parseKey(s string) ([]string, string, bool) {
	var path []string
	for {
		s = strings.TrimLeft(s, " \t")
		if s == "" {
			return nil, "", false
		}
		var seg string
		switch s[0] {
		case '"':
			end := closeQuote(s, '"')
			if end < 0 {
				return nil, "", false
			}
			u, err := strconv.Unquote(s[:end+1])
			if err != nil {
				return nil, "", false
			}
			seg, s = u, s[end+1:]
		case '\'':
			end := strings.IndexByte(s[1:], '\'')
			if end < 0 {
				return nil, "", false
			}
			seg, s = s[1:end+1], s[end+2:]
		default:
			i := 0
			for i < len(s) && (isBare(s[i])) {
				i++
			}
			if i == 0 {
				return nil, "", false
			}
			seg, s = s[:i], s[i:]
		}
		path = append(path, seg)
		t := strings.TrimLeft(s, " \t")
		if strings.HasPrefix(t, ".") {
			s = t[1:]
			continue
		}
		return path, s, true
	}
}

func isBare(c byte) bool {
	return c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// closeQuote finds the closing quote of a basic string starting at s[0].
func closeQuote(s string, q byte) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case q:
			return i
		}
	}
	return -1
}

// ---- the document ----

// line is one line of the file, without its newline.
type line struct {
	text string
	// For a key/value line: the table it is in, its own key, and how many
	// following lines its value takes (a multi-line array or string).
	table []string
	key   []string
	more  int
	// header: a [table] or [[array]] line; table is its path.
	header bool
}

type document struct {
	lines []line
	crlf  bool
}

func splitLines(data []byte) document {
	s := string(data)
	d := document{crlf: strings.Contains(s, "\r\n")}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	raw := strings.Split(s, "\n")
	if s == "" {
		raw = nil
	}
	var table []string
	for i := 0; i < len(raw); i++ {
		t := strings.TrimLeft(raw[i], " \t")
		l := line{text: raw[i], table: table}
		switch {
		case strings.HasPrefix(t, "[[") || strings.HasPrefix(t, "["):
			inner := strings.TrimLeft(t, "[")
			if p, rest, ok := parseKey(inner); ok && strings.HasPrefix(strings.TrimLeft(rest, " \t"), "]") {
				table = p
				l.table, l.header = p, true
			}
		case t == "" || t[0] == '#':
		default:
			if p, rest, ok := parseKey(t); ok && strings.HasPrefix(strings.TrimLeft(rest, " \t"), "=") {
				l.key = p
				// Count the lines a multi-line value takes.
				v := strings.TrimLeft(rest, " \t")[1:]
				for j := i; ; {
					if _, open := valueEnd(v); !open || j+1 >= len(raw) {
						l.more = j - i
						break
					}
					j++
					v += "\n" + raw[j]
				}
			}
		}
		d.lines = append(d.lines, l)
		i += l.more
		for k := 0; k < l.more; k++ {
			d.lines = append(d.lines, line{text: raw[i-l.more+k+1], table: table})
		}
	}
	return d
}

// valueEnd scans a value (the text after '=') and returns where it ends
// (before spaces and a comment) and whether it is still open at the end of
// v: a bracket or a multi-line string not yet closed.
func valueEnd(v string) (int, bool) {
	depth := 0
	end := 0
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case strings.HasPrefix(v[i:], `"""`) || strings.HasPrefix(v[i:], `'''`):
			q := v[i : i+3]
			j := strings.Index(v[i+3:], q)
			if j < 0 {
				return len(v), true
			}
			i += 3 + j + 2
			for i+1 < len(v) && v[i+1] == q[0] { // """a"""" ends with up to two more quotes
				i++
			}
			end = i + 1
		case c == '"':
			j := closeQuote(v[i:], '"')
			if j < 0 {
				return len(v), false
			}
			i += j
			end = i + 1
		case c == '\'':
			j := strings.IndexByte(v[i+1:], '\'')
			if j < 0 {
				return len(v), false
			}
			i += j + 1
			end = i + 1
		case c == '[' || c == '{':
			depth++
			end = i + 1
		case c == ']' || c == '}':
			depth--
			end = i + 1
		case c == '#':
			j := strings.IndexByte(v[i:], '\n')
			if j < 0 {
				return end, depth > 0
			}
			i += j
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
		default:
			end = i + 1
		}
	}
	return end, depth > 0
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func hasPrefix(path, prefix []string) bool {
	return len(path) >= len(prefix) && equal(path[:len(prefix)], prefix)
}

// full is a key/value line's whole path.
func (l line) full() []string {
	return append(append([]string(nil), l.table...), l.key...)
}

func (d document) set(path []string, val string, remove bool) (document, error) {
	// The line that sets the key now.
	for i, l := range d.lines {
		if l.key == nil {
			continue
		}
		full := l.full()
		switch {
		case equal(full, path):
			if remove {
				d.lines = append(d.lines[:i:i], d.lines[i+1+l.more:]...)
				return d, nil
			}
			d.lines = append(d.lines[:i:i], append([]line{replaceValue(l, val)}, d.lines[i+1+l.more:]...)...)
			return d, nil
		case hasPrefix(path, full):
			return d, ErrHandEdit // inside an inline table or array
		}
	}
	if remove {
		return d, nil
	}
	parent, key := path[:len(path)-1], path[len(path)-1]

	// The table that holds it: the header, or the start for the root table.
	start, found := -1, len(parent) == 0
	if !found {
		for i, l := range d.lines {
			if l.header && equal(l.table, parent) && !strings.HasPrefix(strings.TrimLeft(l.text, " \t"), "[[") {
				start, found = i, true
				break
			}
		}
	}
	if !found {
		// A new table at the end of the file. A dotted key elsewhere may
		// already define it; loading the result tells.
		if n := len(d.lines); n > 0 && strings.TrimSpace(d.lines[n-1].text) != "" {
			d.lines = append(d.lines, line{})
		}
		hdr := make([]string, len(parent))
		for i, p := range parent {
			hdr[i] = quoteKey(p)
		}
		d.lines = append(d.lines, line{text: "[" + strings.Join(hdr, ".") + "]", table: parent, header: true},
			line{text: quoteKey(key) + " = " + val, table: parent, key: []string{key}})
		return d, nil
	}
	end := len(d.lines) // the table's last line + 1
	for i := start + 1; i < len(d.lines); i++ {
		if d.lines[i].header {
			end = i
			break
		}
	}
	// Its commented-out example: "# key = example  # what it does".
	for i := start + 1; i < end; i++ {
		t := strings.TrimLeft(d.lines[i].text, " \t")
		if !strings.HasPrefix(t, "#") {
			continue
		}
		indent := d.lines[i].text[:len(d.lines[i].text)-len(t)]
		body := strings.TrimLeft(strings.TrimPrefix(t, "#"), " \t")
		p, rest, ok := parseKey(body)
		if !ok || !equal(p, []string{key}) || !strings.HasPrefix(strings.TrimLeft(rest, " \t"), "=") {
			continue
		}
		l := line{text: indent + body, table: parent, key: []string{key}}
		if _, open := valueEnd(strings.TrimLeft(rest, " \t")[1:]); open {
			continue // a multi-line example: leave it
		}
		d.lines[i] = replaceValue(l, val)
		return d, nil
	}
	// After the table's last key/value line, else right after its header.
	at := start + 1
	for i := start + 1; i < end; i++ {
		if d.lines[i].key != nil {
			at = i + 1 + d.lines[i].more
		}
	}
	if start < 0 {
		at = 0
		for i := 0; i < end; i++ {
			if d.lines[i].key != nil {
				at = i + 1 + d.lines[i].more
			}
		}
		if at == 0 { // no root keys: before the first table, after the opening comments
			for at < end && strings.HasPrefix(strings.TrimLeft(d.lines[at].text, " \t"), "#") {
				at++
			}
		}
	}
	nl := line{text: quoteKey(key) + " = " + val, table: parent, key: []string{key}}
	d.lines = append(d.lines[:at:at], append([]line{nl}, d.lines[at:]...)...)
	return d, nil
}

// replaceValue keeps a line's indentation, key, spacing and trailing
// comment, and puts val in place of its value.
func replaceValue(l line, val string) line {
	text := l.text
	eq := strings.IndexByte(text, '=')
	// The '=' after the key: a quoted key may hold one.
	t := strings.TrimLeft(text, " \t")
	if _, rest, ok := parseKey(t); ok {
		eq = len(text) - len(strings.TrimLeft(rest, " \t"))
	}
	head := text[:eq+1]
	v := text[eq+1:]
	lead := v[:len(v)-len(strings.TrimLeft(v, " \t"))]
	if lead == "" {
		lead = " "
	}
	v = v[len(lead):]
	if l.more > 0 {
		v = strings.SplitN(v, "\n", 2)[0]
	}
	end, open := valueEnd(v)
	tail := ""
	if !open {
		tail = v[end:]
		// Keep a trailing comment in its column when there is room.
		if t := strings.TrimLeft(tail, " \t"); strings.HasPrefix(t, "#") && !strings.Contains(tail[:len(tail)-len(t)], "\t") {
			gap := len(tail) - len(t) + end - len(val)
			tail = strings.Repeat(" ", max(1, gap)) + t
		}
	}
	return line{text: head + lead + val + tail, table: l.table, key: l.key}
}

func (d document) bytes() []byte {
	var b strings.Builder
	nl := "\n"
	if d.crlf {
		nl = "\r\n"
	}
	for i, l := range d.lines {
		if i > 0 {
			b.WriteString(nl)
		}
		b.WriteString(l.text)
	}
	if len(d.lines) > 0 {
		b.WriteString(nl)
	}
	return []byte(b.String())
}
