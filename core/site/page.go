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
	// Base returns the base URL of another section's site (layout
	// domains), "" when links between sections are relative.
	Base func(section string) string
}

// File is an attachment copied into a page bundle, or (Sheet set) the
// table of one, which the build reads into JSON for the sheet shortcode.
type File struct {
	Name   string // file name in the bundle
	SHA256 string
	Sheet  *SheetSource
	Doc    *DocSource
}

// DocSource is the DOCX or ODT document a doc shortcode shows (decision
// 0057): the build writes its HTML, sanitised, into a JSON file.
type DocSource struct {
	SHA256   string
	MIME     string
	Filename string
	// Render: an HTML or SVG file a render shortcode shows (decision
	// 0058), rendered as in the app, not read as a document.
	Render bool
}

// SheetSource is the spreadsheet a sheet shortcode shows: the attachment
// and the sheet of it (XLSX; "" = the first).
type SheetSource struct {
	SHA256   string
	MIME     string
	Filename string
	Sheet    string
}

// front is a page's Hugo frontmatter, in this order.
type front struct {
	Title       string         `yaml:"title"`
	Description string         `yaml:"description,omitempty"`
	Date        string         `yaml:"date"`
	Lastmod     string         `yaml:"lastmod"`
	Weight      int            `yaml:"weight,omitempty"` // pinned items first; a page's own
	Type        string         `yaml:"type,omitempty"`   // a page item's theme template (decision 0133)
	Layout      string         `yaml:"layout,omitempty"`
	Menu        map[string]any `yaml:"menu,omitempty"` // a page in the main menu (decision 0129)
	Tags        []string       `yaml:"tags,omitempty"`
	Categories  []string       `yaml:"categories,omitempty"`
	Params      map[string]any `yaml:"params"`
}

// RenderPage writes the index.md of a page bundle and lists the attachment
// files the body uses, which go next to it. Pure: the same page and lookup
// give the same bytes.
func RenderPage(p Page, l Lookup) ([]byte, []File, error) {
	b, fs, _, err := renderPage(p, l)
	return b, fs, err
}

// renderPage is RenderPage that also returns the page's frontmatter, which
// the build's feed of the whole site reads (feed.go).
func renderPage(p Page, l Lookup) ([]byte, []File, front, error) {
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
	// Of the extra keys, only these site keys are published: the others
	// may hold anything, and the site shows what it is given.
	if d, ok := it.Extra[DescriptionKey].(string); ok {
		f.Description = strings.TrimSpace(d)
	}
	if a, ok := it.Extra[AnnounceKey].(bool); ok && a {
		f.Params[AnnounceKey] = true
	}
	switch c := it.Extra[CoverKey].(type) {
	case bool:
		if c {
			f.Params[CoverKey] = true
		}
	case string:
		if c = strings.TrimSpace(c); c != "" {
			f.Params[CoverKey] = c
		}
	}
	bf := bundleFiles{lookup: l}
	web, isWeb := it.Meta.(model.WebMeta)
	if isWeb {
		// A website item (decision 0127): dated on its publish day, its
		// summary the description and its cover one of its attachments.
		w := web.Web()
		if w.Published != "" {
			f.Date = string(w.Published)
		}
		if s := strings.TrimSpace(w.Summary); s != "" {
			f.Description = s
		}
		if w.Cover != "" {
			if name, _, ok := bf.add(w.Cover); ok {
				f.Params[CoverKey] = name
			}
		}
	}
	if pm, ok := it.Meta.(*model.PageMeta); ok {
		f.Weight = pm.Weight
		// The theme's template for the page, as a page file says it
		// (layout: about): kept by the import as extra keys (decision 0133).
		for key, dst := range map[string]*string{"layout": &f.Layout, "type": &f.Type} {
			if v, ok := it.Extra[key].(string); ok && templateName.MatchString(strings.TrimSpace(v)) {
				*dst = strings.TrimSpace(v)
			}
		}
		if pm.InMenu() {
			entry := map[string]any{"name": f.Title}
			if pm.Weight != 0 {
				entry["weight"] = pm.Weight
			}
			f.Menu = map[string]any{"main": entry}
		}
	}
	if it.Meta != nil {
		b, err := json.Marshal(it.Meta)
		if err != nil {
			return nil, nil, front{}, err
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, nil, front{}, err
		}
		for k, v := range m {
			if isWeb && webOnly[k] || it.Type == model.TypePage && pageOnly[k] {
				continue
			}
			if v != nil && v != "" {
				f.Params[k] = v
			}
		}
		if cat, _ := m["category"].(string); cat != "" {
			f.Categories = []string{cat}
		}
		if wm, ok := it.Meta.(*model.WorkMeta); ok && wm.Project != "" {
			// A work's project (decision 0131) is a link when the project is
			// published, else nothing: its ID tells a visitor nothing.
			delete(f.Params, "project")
			if l.Page != nil {
				if t, ok := l.Page(wm.Project); ok {
					f.Params["project"] = map[string]any{"title": t.Item.DisplayTitle(), "url": relURL(p, t, l.Base)}
				}
			}
		}
		if u, _ := m["url"].(string); it.Type == model.TypeArticle && u != "" {
			f.Params["canonical"] = u // where it first appeared; a news item's url stays params.url, where to read more
		}
	}
	// A gallery's photos and a whiteboard's picture (decision 0132); the
	// first is the cover when none is chosen.
	src, pictures := pictureBody(it, &bf)
	if _, set := f.Params[CoverKey]; !set && pictures.first != "" {
		f.Params[CoverKey] = pictures.first
	}
	fm, err := yaml.Marshal(f)
	if err != nil {
		return nil, nil, front{}, err
	}
	body := pictures.restore(transformBody(src, p, l, &bf))
	var b bytes.Buffer
	b.WriteString("---\n")
	b.Write(fm)
	b.WriteString("---\n")
	b.WriteString(body)
	if !strings.HasSuffix(body, "\n") {
		b.WriteByte('\n')
	}
	return b.Bytes(), bf.files, f, nil
}

// templateName is a Hugo layout or content type a page may name: a name
// and path segments, nothing that leaves the layouts folder.
var templateName = regexp.MustCompile(`^[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*$`)

// webOnly are the website fields that are the page's date, description
// and cover rather than params; status is always published on the site.
var webOnly = map[string]bool{"status": true, "published": true, "summary": true, "cover": true}

// pageOnly are a page's fields that say where it goes and its menu entry,
// not params (decision 0129).
var pageOnly = map[string]bool{"section": true, "path": true, "menu": true, "weight": true}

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
//   - math ($…$, $$…$$ and $$ blocks, decision 0056) becomes the life-math
//     shortcode, which Hugo typesets; render.MathAt finds it, as for the app.
func transformBody(body string, p Page, l Lookup, bf *bundleFiles) string {
	lines := strings.Split(body, "\n")
	fence := ""
	inMath := false
	renderKind := "" // the open fence is "<lang> render" (decision 0058)
	var renderSrc []string
	for i, line := range lines {
		if inMath {
			if strings.TrimSpace(line) == "$$" {
				lines[i] = mathClose
				inMath = false
			}
			continue // TeX, as written
		}
		if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
			// indented code (or a list's continuation): no math block opens here
		} else if fence == "" {
			if tex, oneLine, ok := render.MathBlockLine(line); ok {
				if oneLine {
					lines[i] = mathOpen(true) + tex + mathClose
				} else {
					lines[i] = mathOpen(true)
					inMath = true
				}
				continue
			}
		}
		switch {
		case fence != "":
			lines[i] = escapeShortcodes(line)
			if doc.ClosesFence(fence, line) {
				fence = ""
				if renderKind != "" {
					lines[i] += "\n\n" + renderedShortcode(renderKind, strings.Join(renderSrc, "\n"))
					renderKind, renderSrc = "", nil
				}
			} else if renderKind != "" {
				renderSrc = append(renderSrc, line)
			}
			continue
		case doc.FenceMarker(line) != "":
			fence = doc.FenceMarker(line)
			renderKind = render.RenderKind(strings.TrimLeft(strings.TrimSpace(line), fence[:1]))
			lines[i] = escapeShortcodes(line)
			continue
		}
		if m := shortcodeLine.FindStringSubmatch(line); m != nil {
			if out, ok := lifeShortcode(m[1], m[2], m[3], bf); ok {
				lines[i] = out
				continue
			}
		}
		lines[i] = transformInline(line, p, l, bf)
	}
	if inMath { // left open: it ends with the text, as in the app
		lines = append(lines, mathClose)
	}
	return strings.Join(lines, "\n")
}

// renderedShortcode is what a render block renders to on the site (decision
// 0058): Markdown for Hugo to render, HTML and SVG rendered and sanitised
// here, as in the app. Shortcode syntax inside is escaped: it is text.
func renderedShortcode(kind, src string) string {
	if kind == "markdown" {
		return "{{< life-rendered kind=markdown >}}\n" + escapeShortcodes(src) + "\n{{< /life-rendered >}}"
	}
	out, err := docRenderer().Rendered(kind, src, render.Options{})
	if err != nil {
		return "*(" + err.Error() + ")*"
	}
	return "{{< life-rendered >}}" + escapeShortcodes(out) + "{{< /life-rendered >}}"
}

// The life-math shortcode around TeX: Hugo passes its inner text as is.
const mathClose = "{{< /life-math >}}"

func mathOpen(display bool) string {
	if display {
		return "{{< life-math display=true >}}"
	}
	return "{{< life-math >}}"
}

// splitMath cuts text (outside code spans) into math and the rest.
func splitMath(s string) []segment {
	var out []segment
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] != '$' {
			continue
		}
		m, ok := render.MathAt(s, i)
		if !ok {
			if i+1 < len(s) && s[i+1] == '$' {
				i++ // "$$" that is not math: not an inline opener either
			}
			continue
		}
		if i > start {
			out = append(out, segment{text: s[start:i]})
		}
		out = append(out, segment{text: mathOpen(m.Display) + s[m.From:m.To] + mathClose, code: true})
		i = m.End - 1
		start = m.End
	}
	if start < len(s) || len(out) == 0 {
		out = append(out, segment{text: s[start:]})
	}
	return out
}

// HasDiagrams says whether a body has a fenced block the site draws as a
// diagram (render.Diagrams: mermaid, dot, graphviz).
func HasDiagrams(body string) bool {
	fence := ""
	for _, line := range strings.Split(body, "\n") {
		if fence != "" {
			if doc.ClosesFence(fence, line) {
				fence = ""
			}
			continue
		}
		if f := doc.FenceMarker(line); f != "" {
			fence = f
			info := strings.Fields(strings.TrimLeft(strings.TrimSpace(line), f[:1]))
			if len(info) > 0 && render.Diagrams[strings.ToLower(info[0])] != "" {
				return true
			}
		}
	}
	return false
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
	var segs []segment
	for _, seg := range splitCodeSpans(line) {
		if seg.code {
			segs = append(segs, segment{text: escapeShortcodes(seg.text), code: true})
			continue
		}
		segs = append(segs, splitMath(seg.text)...) // math comes out ready
	}
	for _, seg := range segs {
		if seg.code {
			b.WriteString(seg.text)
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
			return "[" + escapeLabel(label) + "](" + relURL(p, target, l.Base) + ")"
		})
		b.WriteString(t)
	}
	return b.String()
}

// relURL is the link from page p to page t, relative so the site works
// under any base URL: from p's folder (Dir) up to where the two paths part,
// then down to t's. Between sections that are sites of their own (base
// set), the link is absolute.
func relURL(p, t Page, base func(string) string) string {
	if base != nil && p.Section != t.Section {
		if b := base(t.Section); b != "" {
			return strings.TrimSuffix(b, "/") + t.URL()
		}
	}
	from, to := levels(p.dir()), levels(t.dir())
	n := 0
	for n < len(from) && n < len(to) && from[n] == to[n] {
		n++
	}
	if n == len(from) && n == len(to) {
		return "./"
	}
	if n == len(to) && n > 0 && len(from) > n { // t is above p: say its name
		n--
	}
	rel := strings.Repeat("../", len(from)-n) + strings.Join(to[n:], "/")
	if len(to) > n {
		rel += "/"
	}
	return rel
}

// levels splits a page folder into its path levels ("" has none).
func levels(dir string) []string {
	if dir == "" {
		return nil
	}
	return strings.Split(dir, "/")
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

// Arguments the shortcodes accept (decision 0037): a CSS length, a
// language for highlighting, a colour and a camera view of a 3D model.
var (
	lengthArg = regexp.MustCompile(`^\d+(\.\d+)?(px|rem|em|%|vh|vw)?$`)
	langArg   = regexp.MustCompile(`^[a-z0-9][a-z0-9+#_-]{0,19}$`)
	colorArg  = regexp.MustCompile(`^(#[0-9a-fA-F]{3,8}|[a-zA-Z]{3,20})$`)
	viewArg   = regexp.MustCompile(`^[a-z]{2,12}$`)
)

// langOf is the highlighting language of a text file, from its extension
// ("" = plain text; .md is shown as Markdown).
func langOf(name string) string {
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
	switch ext {
	case "", "txt", "text", "log":
		return ""
	case "md", "markdown":
		return "markdown"
	case "yml":
		return "yaml"
	case "sh", "zsh":
		return "bash"
	}
	if langArg.MatchString(ext) {
		return ext
	}
	return ""
}

// sheet adds the JSON table of a spreadsheet attachment to the bundle, next
// to the file; it returns its name.
func (bf *bundleFiles) sheet(file string, a *model.Attachment, name string) string {
	data := file + ".json"
	if name != "" {
		data = file + "-" + fileName(name) + ".json"
	}
	if !slices.ContainsFunc(bf.files, func(f File) bool { return f.Name == data }) {
		bf.files = append(bf.files, File{Name: data, Sheet: &SheetSource{SHA256: a.SHA256, MIME: a.MIME, Filename: a.Filename, Sheet: name}})
	}
	return data
}

// doc adds the JSON of a document attachment's HTML to the bundle, next to
// the file; it returns its name.
func (bf *bundleFiles) doc(file string, a *model.Attachment, rendered bool) string {
	data := file + ".json"
	if !slices.ContainsFunc(bf.files, func(f File) bool { return f.Name == data }) {
		bf.files = append(bf.files, File{Name: data, Doc: &DocSource{SHA256: a.SHA256, MIME: a.MIME, Filename: a.Filename, Render: rendered}})
	}
	return data
}

// lifeShortcode turns a Life shortcode into the same shortcode, with named
// arguments only (Hugo does not mix positional and named ones). ok=false:
// not a Life shortcode, leave the line to the inline rules.
func lifeShortcode(indent, name, rawArgs string, bf *bundleFiles) (string, bool) {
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
	if !slices.Contains(render.Kinds, kind) {
		kind = render.KindFile
	}
	// The shortcode is the app's own (decision 0037), with named arguments;
	// file is a download link for what no viewer shows.
	out := map[string]string{"src": file, "name": a.Filename}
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
	flag := func(k string) {
		if vals.Has(k) && vals.Get(k) != "false" {
			out[k] = "true"
		}
	}
	switch kind {
	case "audio", "video":
		flag("loop")
		flag("muted")
		if s, ok := seconds(vals.Get("start")); ok {
			out["start"] = strconv.Itoa(s)
		}
		if pid := strings.TrimPrefix(vals.Get("poster"), render.AttachmentScheme); model.IsID(pid) {
			if pf, _, ok := bf.add(pid); ok {
				out["poster"] = pf
			}
		}
	case "pdf":
		if pg, err := strconv.Atoi(vals.Get("page")); err == nil && pg > 0 {
			out["page"] = strconv.Itoa(pg)
		}
	case "sheet":
		if n, err := strconv.Atoi(vals.Get("rows")); err == nil && n > 0 {
			out["rows"] = strconv.Itoa(n)
		}
		if h := strings.ToLower(vals.Get("header")); h == "false" || h == "0" || h == "no" || h == "off" {
			out["header"] = "false"
		}
		if v := vals.Get("sheet"); v != "" {
			out["sheet"] = v
		}
		out["data"] = bf.sheet(file, a, vals.Get("sheet"))
	case "doc":
		out["data"] = bf.doc(file, a, false)
	case "render":
		// Markdown: Hugo renders the file; HTML and SVG: rendered here.
		if render.RenderFileKind(a.MIME, a.Filename) != "markdown" {
			out["data"] = bf.doc(file, a, true)
		}
	case "text":
		if l := strings.ToLower(vals.Get("lang")); langArg.MatchString(l) {
			out["lang"] = l
		} else if l := langOf(a.Filename); l != "" {
			out["lang"] = l
		}
	case "model":
		flag("wireframe")
		if c := vals.Get("color"); colorArg.MatchString(c) {
			out["color"] = c
		}
		if v := strings.ToLower(vals.Get("view")); viewArg.MatchString(v) {
			out["view"] = v
		}
	}
	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	b.WriteString(indent + "{{< " + kind)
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
