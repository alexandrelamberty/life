package site

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.yaml.in/yaml/v3"
	"golang.org/x/text/unicode/norm"

	"life/core/doc"
	"life/core/model"
	"life/core/render"
)

// Lookup gives RenderPage what the body refers to.
type Lookup struct {
	// Attachment returns a live attachment row by ID.
	Attachment func(id string) (*model.Attachment, bool)
	// Page returns the published page of an item ID; false = not published.
	Page func(id string) (Page, bool)
}

// File is an attachment copied into a page bundle.
type File struct {
	Name   string // file name in the bundle
	SHA256 string
}

// front is a page's Hugo frontmatter, in this order.
type front struct {
	Title      string         `yaml:"title"`
	Date       string         `yaml:"date"`
	Lastmod    string         `yaml:"lastmod"`
	Weight     int            `yaml:"weight,omitempty"` // pinned items first
	Tags       []string       `yaml:"tags,omitempty"`
	Categories []string       `yaml:"categories,omitempty"`
	Params     map[string]any `yaml:"params"`
}

// RenderPage writes the index.md of a page bundle and lists the attachment
// files the body uses, which go next to it. Pure: the same page and lookup
// give the same bytes.
func RenderPage(p Page, l Lookup) ([]byte, []File, error) {
	it := p.Item
	f := front{
		Title:   it.DisplayTitle(),
		Date:    it.Created.UTC().Format(time.RFC3339),
		Lastmod: it.Updated.UTC().Format(time.RFC3339),
		Tags:    it.Tags,
		Params:  map[string]any{"life_id": it.ID, "life_type": string(it.Type)},
	}
	if it.Pinned {
		f.Weight = 1
	}
	if it.Meta != nil {
		b, err := json.Marshal(it.Meta)
		if err != nil {
			return nil, nil, err
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, nil, err
		}
		for k, v := range m {
			if v != nil && v != "" {
				f.Params[k] = v
			}
		}
		if cat, _ := m["category"].(string); cat != "" {
			f.Categories = []string{cat}
		}
	}
	fm, err := yaml.Marshal(f)
	if err != nil {
		return nil, nil, err
	}
	bf := bundleFiles{lookup: l}
	body := transformBody(it.Body, p, l, &bf)
	var b bytes.Buffer
	b.WriteString("---\n")
	b.Write(fm)
	b.WriteString("---\n")
	b.WriteString(body)
	if !strings.HasSuffix(body, "\n") {
		b.WriteByte('\n')
	}
	return b.Bytes(), bf.files, nil
}

// bundleFiles names the attachments of one page, each once.
type bundleFiles struct {
	lookup Lookup
	files  []File
	byID   map[string]string
}

// add returns the bundle file name of attachment id; ok=false when there is
// no such attachment.
func (bf *bundleFiles) add(id string) (name string, a *model.Attachment, ok bool) {
	if bf.lookup.Attachment == nil {
		return "", nil, false
	}
	a, ok = bf.lookup.Attachment(id)
	if !ok {
		return "", nil, false
	}
	if n, done := bf.byID[id]; done {
		return n, a, true
	}
	if bf.byID == nil {
		bf.byID = map[string]string{}
	}
	name = fileName(a.Filename)
	taken := func(n string) bool {
		return slices.ContainsFunc(bf.files, func(f File) bool { return f.Name == n })
	}
	if taken(name) || name == "index.md" {
		name = strings.ToLower(id) + "-" + name
	}
	bf.byID[id] = name
	bf.files = append(bf.files, File{Name: name, SHA256: a.SHA256})
	return name, a, true
}

// contentExt are extensions Hugo reads as pages inside a bundle instead of
// publishing the file: such attachments get ".txt" added.
var contentExt = map[string]bool{".md": true, ".markdown": true, ".mdown": true, ".html": true, ".htm": true,
	".org": true, ".adoc": true, ".asciidoc": true, ".rst": true, ".pandoc": true, ".pdc": true, ".ad": true}

// fileName makes an attachment's name safe for a URL and a file system.
func fileName(name string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(path.Base(strings.ReplaceAll(name, "\\", "/"))) {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue // combining accent: é → e
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	n := strings.Trim(b.String(), ".-")
	if n == "" {
		n = "file"
	}
	if contentExt[strings.ToLower(path.Ext(n))] {
		n += ".txt"
	}
	return n
}

var (
	// shortcodeLine is a Life shortcode alone on its line (decision 0037).
	shortcodeLine = regexp.MustCompile(`^( {0,3})\{\{<\s*([a-z][a-z0-9-]*)((?:\s+[^\n]*?)?)\s*>\}\}[ \t]*$`)
	// anyShortcode is Hugo shortcode syntax anywhere: escaped so Hugo prints it.
	anyShortcode  = regexp.MustCompile(`\{\{([<%])(.*?)([>%])\}\}`)
	attachmentURL = regexp.MustCompile(`\]\(\s*attachment:([0-9A-Za-z]{26})`)
	wikiLink      = regexp.MustCompile(`\[\[([^\[\]|\n]+)(?:\|([^\[\]\n]*))?\]\]`)
)

// transformBody rewrites a Life body for Hugo, line by line, leaving code
// alone except for escaping shortcode syntax:
//   - Life shortcodes become the site's life-embed shortcode;
//   - attachment:<id> links and images point at the bundle's copy;
//   - [[id]] links to a published item become links to its page, other
//     wikilinks become their label (an unpublished title is not shown).
func transformBody(body string, p Page, l Lookup, bf *bundleFiles) string {
	lines := strings.Split(body, "\n")
	fence := ""
	for i, line := range lines {
		switch {
		case fence != "":
			if doc.ClosesFence(fence, line) {
				fence = ""
			}
			lines[i] = escapeShortcodes(line)
			continue
		case doc.FenceMarker(line) != "":
			fence = doc.FenceMarker(line)
			lines[i] = escapeShortcodes(line)
			continue
		}
		if m := shortcodeLine.FindStringSubmatch(line); m != nil {
			if out, ok := embed(m[1], m[2], m[3], bf); ok {
				lines[i] = out
				continue
			}
		}
		lines[i] = transformInline(line, p, l, bf)
	}
	return strings.Join(lines, "\n")
}

func escapeShortcodes(s string) string {
	return anyShortcode.ReplaceAllStringFunc(s, func(m string) string {
		sm := anyShortcode.FindStringSubmatch(m)
		if strings.HasPrefix(sm[2], "/*") {
			return m // already escaped
		}
		return "{{" + sm[1] + "/*" + sm[2] + "*/" + sm[3] + "}}"
	})
}

// transformInline rewrites one line outside code blocks, skipping code spans.
func transformInline(line string, p Page, l Lookup, bf *bundleFiles) string {
	var b strings.Builder
	for _, seg := range splitCodeSpans(line) {
		if seg.code {
			b.WriteString(escapeShortcodes(seg.text))
			continue
		}
		t := escapeShortcodes(seg.text)
		t = attachmentURL.ReplaceAllStringFunc(t, func(m string) string {
			id := attachmentURL.FindStringSubmatch(m)[1]
			if name, _, ok := bf.add(id); ok {
				return "](" + name
			}
			return "](#missing-attachment"
		})
		t = wikiLink.ReplaceAllStringFunc(t, func(m string) string {
			sm := wikiLink.FindStringSubmatch(m)
			id, label := strings.TrimSpace(sm[1]), strings.TrimSpace(sm[2])
			if !model.IsID(id) {
				return m // not a link Life knows (a dav: ref or text)
			}
			target, ok := Page{}, false
			if l.Page != nil {
				target, ok = l.Page(id)
			}
			if !ok {
				return escapeLabel(label)
			}
			if label == "" {
				label = target.Item.DisplayTitle()
			}
			return "[" + escapeLabel(label) + "](" + relURL(p, target) + ")"
		})
		b.WriteString(t)
	}
	return b.String()
}

// relURL is the link from page p to page t, relative so the site works
// under any base URL: every page is /<section>/<slug>/.
func relURL(p, t Page) string {
	if p.Section == t.Section {
		return "../" + t.Slug + "/"
	}
	return "../../" + t.Section + "/" + t.Slug + "/"
}

func escapeLabel(s string) string {
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`).Replace(s)
}

type segment struct {
	text string
	code bool
}

// splitCodeSpans cuts a line into text and inline code spans (CommonMark:
// a run of n backticks closes at the next run of exactly n).
func splitCodeSpans(line string) []segment {
	var out []segment
	start := 0
	for i := 0; i < len(line); {
		if line[i] != '`' {
			i++
			continue
		}
		n := runLen(line, i)
		closeAt := -1
		for j := i + n; j < len(line); {
			if line[j] != '`' {
				j++
				continue
			}
			m := runLen(line, j)
			if m == n {
				closeAt = j
				break
			}
			j += m
		}
		if closeAt < 0 {
			i += n
			continue
		}
		if i > start {
			out = append(out, segment{text: line[start:i]})
		}
		out = append(out, segment{text: line[i : closeAt+n], code: true})
		i = closeAt + n
		start = i
	}
	if start < len(line) || len(out) == 0 {
		out = append(out, segment{text: line[start:]})
	}
	return out
}

func runLen(s string, i int) int {
	n := 0
	for i+n < len(s) && s[i+n] == '`' {
		n++
	}
	return n
}

// lengthArg is a CSS length the shortcode accepts (decision 0037).
var lengthArg = regexp.MustCompile(`^\d+(\.\d+)?(px|rem|em|%|vh|vw)?$`)

// embed turns a Life shortcode into {{< life-embed … >}}, with named
// arguments only (Hugo does not mix positional and named ones). ok=false:
// not a Life shortcode, leave the line to the inline rules.
func embed(indent, name, rawArgs string, bf *bundleFiles) (string, bool) {
	kind := name
	if kind == "stl" {
		kind = "model"
	}
	if kind != "attachment" && !slices.Contains(render.Kinds, kind) {
		return "", false
	}
	args, ok := render.SplitArgs(rawArgs)
	if !ok {
		return "", false
	}
	var id string
	vals := url.Values{}
	for _, a := range args {
		if k, v, isKV := strings.Cut(a, "="); isKV {
			vals.Set(k, v)
		} else if id == "" {
			id = strings.TrimPrefix(a, render.AttachmentScheme)
		} else {
			vals.Set(a, "true")
		}
	}
	if !model.IsID(id) {
		return indent + "*(attachment not available)*", true
	}
	file, a, ok := bf.add(id)
	if !ok {
		return indent + "*(attachment not available)*", true
	}
	if kind == "attachment" {
		kind = render.KindOfFile(a.MIME, a.Filename)
	}
	switch kind {
	case "image", "audio", "video", "pdf":
	default:
		kind = "file" // sheet, text, model: a download link for now
	}
	out := map[string]string{"kind": kind, "src": file, "name": a.Filename}
	for _, k := range []string{"width", "height"} {
		if v := vals.Get(k); lengthArg.MatchString(v) {
			out[k] = v
		}
	}
	for _, k := range []string{"alt", "caption"} {
		if v := vals.Get(k); v != "" {
			out[k] = v
		}
	}
	for _, k := range []string{"loop", "muted"} {
		if vals.Has(k) && vals.Get(k) != "false" {
			out[k] = "true"
		}
	}
	if s, ok := seconds(vals.Get("start")); ok {
		out["start"] = strconv.Itoa(s)
	}
	if pg, err := strconv.Atoi(vals.Get("page")); err == nil && pg > 0 {
		out["page"] = strconv.Itoa(pg)
	}
	if pid := strings.TrimPrefix(vals.Get("poster"), render.AttachmentScheme); model.IsID(pid) {
		if pf, _, ok := bf.add(pid); ok {
			out["poster"] = pf
		}
	}
	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	b.WriteString(indent + "{{< life-embed")
	for _, k := range keys {
		// Raw string arguments: backticks cannot be escaped, so drop them.
		fmt.Fprintf(&b, " %s=`%s`", k, strings.ReplaceAll(out[k], "`", ""))
	}
	b.WriteString(" >}}")
	return b.String(), true
}

// seconds reads 90, 1:30 or 1:02:03.
func seconds(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	total := 0
	for _, part := range strings.Split(s, ":") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return 0, false
		}
		total = total*60 + n
	}
	return total, true
}
