package site

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The site's name, slogan and license are Hugo settings (decision 0051):
// title, params.description and params.license in the site's Hugo config
// (hugo.toml, or the shared config.yaml of a site per section), where each
// theme reads them its own way. Life no longer keeps them; it only writes
// them into the Hugo config when it creates a site, and moves them there
// once from a site.toml of before (decision 0042).

// Identity is the site's name, slogan and license.
type Identity struct {
	Title       string // Hugo's title
	Description string // params.description: the slogan
	License     string // params.license, such as "MIT"
}

func (id Identity) empty() bool { return id.Title == "" && id.Description == "" && id.License == "" }

// identityKeys pairs each value with its key in the Hugo config.
func (id Identity) keys() []struct{ key, v string } {
	return []struct{ key, v string }{{"title", id.Title}, {"params.description", id.Description}, {"params.license", id.License}}
}

// MoveIdentity moves site.toml's title, description and license into the
// site's Hugo config, then removes them from site.toml. A key the Hugo
// config sets already keeps its value there (it won over site.toml's). It
// returns what it did, for the build to report; nil when site.toml had none.
func MoveIdentity(dir string, c *Config) ([]string, error) {
	id := Identity{c.Title, c.Description, c.License}
	if id.empty() {
		return nil, nil
	}
	p := HugoConfigPath(dir, c)
	rel := filepath.Base(p)
	written, kept, err := AddIdentity(p, id)
	if err != nil {
		return nil, fmt.Errorf("moving the site's title, slogan and license from %s to %s: %w (add them there yourself and remove them from %s)",
			ConfigName, rel, err, ConfigName)
	}
	if c.Domains() {
		if err := replaceOldHeader(p); err != nil {
			return nil, err
		}
	}
	c.Title, c.Description, c.License = "", "", ""
	if err := SaveConfig(dir, c); err != nil {
		return nil, err
	}
	var out []string
	if len(written) > 0 {
		out = append(out, fmt.Sprintf("moved %s from %s into %s, where you edit them now", strings.Join(written, ", "), ConfigName, rel))
	}
	if len(kept) > 0 {
		out = append(out, fmt.Sprintf("removed %s from %s: %s sets them already", strings.Join(kept, ", "), ConfigName, rel))
	}
	return out, nil
}

// AddIdentity writes the identity's non-empty values into the Hugo config
// file p (TOML, or YAML for .yaml/.yml) by adding lines, so the rest of the
// file and its comments stay as they are; a missing file is created. Keys
// the file sets already are left alone. It returns the keys written and the
// keys kept.
func AddIdentity(p string, id Identity) (written, kept []string, err error) {
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	src := string(b)
	m := map[string]any{}
	if len(bytes.TrimSpace(b)) > 0 {
		if m = readConfigMap(p); m == nil {
			return nil, nil, fmt.Errorf("%s does not parse", filepath.Base(p))
		}
	}
	params, _ := lookup(m, "params").(map[string]any)
	if lookup(m, "params") != nil && params == nil {
		return nil, nil, errors.New("its params is not a table")
	}
	yamlFile := isYAML(p)
	s := src
	for _, kv := range id.keys() {
		if kv.v == "" {
			continue
		}
		key, inParams := strings.CutPrefix(kv.key, "params.")
		if (!inParams && lookup(m, key) != nil) || (inParams && params != nil && lookup(params, key) != nil) {
			kept = append(kept, kv.key)
			continue
		}
		var ok bool
		if yamlFile {
			s, ok = addYAML(s, key, inParams, kv.v)
		} else {
			s, ok = addTOML(s, key, inParams, kv.v)
		}
		if !ok {
			return nil, nil, fmt.Errorf("cannot add %s to it: its params is not written as a block", kv.key)
		}
		written = append(written, kv.key)
	}
	if len(written) == 0 {
		return nil, kept, nil
	}
	if err := checkIdentity(p, s, id, written); err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		return nil, nil, err
	}
	return written, kept, nil
}

// checkIdentity parses the new text and checks each written key reads back.
func checkIdentity(p, s string, id Identity, written []string) error {
	if err := CheckConfigText(p, s); err != nil {
		return err
	}
	m := parseConfigMap(p, []byte(s))
	params, _ := lookup(m, "params").(map[string]any)
	for _, kv := range id.keys() {
		for _, w := range written {
			if w != kv.key {
				continue
			}
			var got any
			if key, inParams := strings.CutPrefix(kv.key, "params."); inParams {
				got = lookup(params, key)
			} else {
				got = lookup(m, key)
			}
			if got != kv.v {
				return fmt.Errorf("%s did not read back as written", kv.key)
			}
		}
	}
	return nil
}

func isYAML(p string) bool {
	e := strings.ToLower(filepath.Ext(p))
	return e == ".yaml" || e == ".yml"
}

// lookup is m[k] in any letter case, as Hugo reads keys.
func lookup(m map[string]any, k string) any {
	for key, v := range m {
		if strings.EqualFold(key, k) {
			return v
		}
	}
	return nil
}

// quoted is v as a double-quoted string, valid in YAML and in TOML.
func quoted(v string) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(v) // a string always encodes
	return strings.TrimSuffix(b.String(), "\n")
}

var (
	yamlParams = regexp.MustCompile(`(?mi)^params:[ \t]*(#.*)?$`)
	yamlTop    = regexp.MustCompile(`(?m)^[^\s#]`)
	tomlParams = regexp.MustCompile(`(?mi)^\[params\][ \t]*(#.*)?$`)
	tomlTable  = regexp.MustCompile(`(?m)^[ \t]*\[`)
)

// addYAML adds key: value at the top level, or under a block params: (made
// at the end when missing). false: params is written another way.
func addYAML(s, key string, inParams bool, v string) (string, bool) {
	s = withNewline(s)
	line := key + ": " + quoted(v)
	if !inParams {
		// After the leading comments (and a --- line), so a header comment
		// stays on top.
		if loc := yamlTop.FindStringIndex(s); loc != nil {
			at := loc[0]
			if strings.HasPrefix(s[at:], "---") {
				if nl := strings.IndexByte(s[at:], '\n'); nl >= 0 {
					at += nl + 1
				} else {
					return s + "\n" + line + "\n", true
				}
			}
			return s[:at] + line + "\n" + s[at:], true
		}
		return withNewline(s) + line + "\n", true
	}
	loc := yamlParams.FindStringIndex(s)
	if loc == nil {
		if regexp.MustCompile(`(?mi)^params:`).MatchString(s) {
			return s, false // params: {…} or the like
		}
		return withNewline(s) + "params:\n  " + line + "\n", true
	}
	start := lineEnd(s, loc[1])
	end := blockEnd(s, start, yamlTop)
	return s[:end] + yamlIndent(s[start:end]) + line + "\n" + s[end:], true
}

// lineEnd is the index after the newline ending the line at i.
func lineEnd(s string, i int) int {
	if nl := strings.IndexByte(s[i:], '\n'); nl >= 0 {
		return i + nl + 1
	}
	return len(s)
}

// blockEnd is where a block starting at start ends: at the next line next
// matches, less the blank lines before it.
func blockEnd(s string, start int, next *regexp.Regexp) int {
	end := len(s)
	if loc := next.FindStringIndex(s[start:]); loc != nil {
		end = start + loc[0]
	}
	for end > start {
		prev := strings.LastIndexByte(s[:end-1], '\n') + 1 // start of the line before end
		if strings.TrimSpace(s[prev:end]) != "" {
			break
		}
		end = prev
	}
	return end
}

// yamlIndent is the indentation of the first indented line of a block, two
// spaces when there is none.
func yamlIndent(rest string) string {
	for _, l := range strings.Split(rest, "\n") {
		t := strings.TrimLeft(l, " ")
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if n := len(l) - len(t); n > 0 {
			return l[:n]
		}
		break
	}
	return "  "
}

// addTOML adds key = value before the first table, or under [params]
// (made at the end when missing). false: params is written another way
// (dotted keys or an inline table).
func addTOML(s, key string, inParams bool, v string) (string, bool) {
	s = withNewline(s)
	line := key + " = " + quoted(v)
	if !inParams {
		// At the end of the top-level keys, before the first table.
		end := blockEnd(s, 0, tomlTable)
		return s[:end] + line + "\n" + s[end:], true
	}
	loc := tomlParams.FindStringIndex(s)
	if loc == nil {
		if regexp.MustCompile(`(?mi)^[ \t]*params[ \t]*[.=]`).MatchString(s) {
			return s, false
		}
		return withNewline(s) + "\n[params]\n" + line + "\n", true
	}
	start := lineEnd(s, loc[1])
	end := blockEnd(s, start, tomlTable)
	return s[:end] + line + "\n" + s[end:], true
}

func withNewline(s string) string {
	if s != "" && !strings.HasSuffix(s, "\n") {
		return s + "\n"
	}
	return s
}

// The head comment of a shared config.yaml written before decision 0051,
// and what it says now. Only this exact text, which Life wrote, is replaced.
const (
	oldSharedHead = `# Hugo config every section shares: sections/<name>/config.yaml is merged
# over it (and sets baseURL), so put the theme and common params here. The
# title, slogan and license are site.toml's (Settings → Website): set here,
# they would override it.
`
	sharedHead = `# Hugo config every section shares: sections/<name>/config.yaml is merged
# over it (and sets baseURL), so put the theme, the site's title, slogan
# (params.description), license (params.license) and common params here.
`
)

// replaceOldHeader updates the head comment of a shared config.yaml Life wrote.
func replaceOldHeader(p string) error {
	b, err := os.ReadFile(p)
	if err != nil || !bytes.HasPrefix(b, []byte(oldSharedHead)) {
		return nil
	}
	return os.WriteFile(p, append([]byte(sharedHead), b[len(oldSharedHead):]...), 0o644)
}
