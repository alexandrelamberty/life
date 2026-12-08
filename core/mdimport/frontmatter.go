// Package mdimport imports a folder of Markdown files as notes (decision
// 0041): each .md file becomes a note; its YAML frontmatter gives the
// title, category, tags and times; files next to it become its
// attachments; links between the files become wikilinks. It is pure Go
// over core/store, for the desktop app and `life import --markdown`.
package mdimport

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// splitFrontmatter returns the frontmatter between the opening and closing
// "---" lines and the body after it. ok is false when the text has none.
func splitFrontmatter(text string) (fm, body string, ok bool) {
	text = strings.TrimPrefix(text, "\ufeff")
	if !strings.HasPrefix(text, "---\n") {
		return "", text, false
	}
	rest := text[4:]
	if strings.HasPrefix(rest, "---\n") || rest == "---" {
		return "", strings.TrimPrefix(strings.TrimPrefix(rest, "---"), "\n"), true
	}
	i := strings.Index(rest, "\n---\n")
	if i < 0 {
		if strings.HasSuffix(rest, "\n---") {
			return rest[:len(rest)-4], "", true
		}
		return "", text, false
	}
	return rest[:i], rest[i+5:], true
}

// parseFrontmatter reads frontmatter as YAML; when that fails it reads it
// leniently (see lenient) and reports so. Keys are lower-cased.
func parseFrontmatter(fm string) (map[string]any, bool, error) {
	var m map[string]yaml.Node
	if err := yaml.Unmarshal([]byte(fm), &m); err == nil {
		out := map[string]any{}
		for k, n := range m {
			// A timestamp keeps its text: YAML would make 2023-11-10 midnight
			// UTC, where the lenient reader (and when) take the local zone.
			var v any = n.Value
			if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!timestamp" {
				if err := n.Decode(&v); err != nil {
					return nil, false, err
				}
			}
			out[strings.ToLower(strings.TrimSpace(k))] = v
		}
		return out, false, nil
	}
	out, err := lenient(fm)
	return out, true, err
}

var keyLine = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_-]*)\s*:(.*)$`)

// lenient reads "key: value" lines the way people write them when the YAML
// is not quite right: "description: | text on the same line", ">" folded
// text, continuation lines that are not indented, and [a, "b"] lists. A
// line that starts a new key ends the value before it; a value's lines are
// joined with spaces.
func lenient(fm string) (map[string]any, error) {
	out := map[string]any{}
	var key string
	var lines []string
	flush := func() {
		if key == "" {
			return
		}
		// Lines are folded, "|" or not: a frontmatter that is not valid
		// YAML holds prose wrapped by hand, not text whose lines matter.
		var parts []string
		for _, l := range lines {
			if l = strings.TrimSpace(l); l != "" {
				parts = append(parts, l)
			}
		}
		v := strings.Join(parts, " ")
		out[key] = scalar(v)
		key, lines = "", nil
	}
	for _, l := range strings.Split(fm, "\n") {
		if strings.TrimSpace(l) == "" && key == "" {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(l), "#") && key == "" {
			continue
		}
		if m := keyLine.FindStringSubmatch(l); m != nil && !strings.HasPrefix(l, " ") && !strings.HasPrefix(l, "\t") {
			flush()
			key = strings.ToLower(m[1])
			v := strings.TrimSpace(m[2])
			for _, ind := range []string{"|-", "|+", ">-", ">+", "|", ">"} {
				if v == ind || strings.HasPrefix(v, ind+" ") {
					v = strings.TrimSpace(v[len(ind):])
					break
				}
			}
			lines = []string{v}
			continue
		}
		if key == "" {
			return nil, fmt.Errorf("frontmatter line %q has no key", strings.TrimSpace(l))
		}
		lines = append(lines, l)
	}
	flush()
	return out, nil
}

// scalar turns a lenient value into a list ([a, "b"]) or an unquoted
// string; "" stays "" (an empty value).
func scalar(v string) any {
	if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") {
		var list []string
		for _, p := range strings.Split(v[1:len(v)-1], ",") {
			list = append(list, unquote(strings.TrimSpace(p)))
		}
		return list
	}
	return unquote(v)
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}

// text is a frontmatter value as one line of text ("" for none): a list
// gives its first non-empty element (categories: [Software, Protocol]).
func text(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		s := strings.TrimSpace(x)
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") { // a list written as a string
			return text(scalar(s))
		}
		return s
	case []string:
		for _, s := range x {
			if s = strings.TrimSpace(s); s != "" {
				return s
			}
		}
		return ""
	case []any:
		for _, e := range x {
			if s := text(e); s != "" {
				return s
			}
		}
		return ""
	case time.Time:
		return x.Format(time.RFC3339)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

// list is a frontmatter value as a list of strings: a YAML list, a
// [a, b] string or "a, b".
func list(v any) []string {
	var raw []string
	switch x := v.(type) {
	case nil:
	case []string:
		raw = x
	case []any:
		for _, e := range x {
			raw = append(raw, text(e))
		}
	case string:
		if s := strings.TrimSpace(x); strings.HasPrefix(s, "[") {
			if l, ok := scalar(s).([]string); ok {
				raw = l
			}
		} else {
			raw = strings.Split(s, ",")
		}
	default:
		raw = []string{text(x)}
	}
	var out []string
	for _, s := range raw {
		if s = strings.TrimSpace(unquote(strings.TrimSpace(s))); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// when reads a frontmatter time: RFC 3339, "2006-01-02 15:04:05" or a
// date. The zero time when empty or unreadable.
func when(v any, loc *time.Location) time.Time {
	if t, ok := v.(time.Time); ok {
		return t
	}
	s := text(v)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t
		}
	}
	return time.Time{}
}
