// Package render turns Markdown bodies into sanitised HTML for the apps
// (section 12, "Rendering Markdown"). Go renders, so every client shows the
// same thing: GFM tables, task lists and strikethrough, footnotes, `[[ref]]`
// wikilinks resolved to titles (a missing target is a broken link, never an
// error, section 13), `attachment:<id>` URLs, `{{< … >}}` shortcodes that
// embed attachments (embed.go), and highlighted code. Raw HTML
// in a body is kept, then everything goes through an allow-list sanitiser.
package render

import (
	"bytes"
	"fmt"
	"mime"
	"regexp"
	"slices"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"life/core/model"
)

// Options are the per-document inputs.
type Options struct {
	// Resolve returns the display title of a wikilink target, and false when
	// the target does not exist (deleted, or not synced yet). nil treats
	// every target as missing.
	Resolve func(model.Ref) (title string, ok bool)
	// Attachment returns the URL of attachment:<id>. nil = "/attachment/<id>",
	// served by the app.
	Attachment func(id string) string
	// AttachmentInfo describes an attachment, for shortcodes (embed.go) and
	// file links; false when it does not exist. nil treats every attachment
	// as missing.
	AttachmentInfo func(id string) (AttachmentMeta, bool)
}

// AttachmentMeta is what the renderer needs to know about an attachment.
type AttachmentMeta struct {
	Filename string
	MIME     string
	Size     int64
}

// Renderer renders Markdown. It is safe for concurrent use.
type Renderer struct {
	md     goldmark.Markdown
	policy *bluemonday.Policy
}

// New returns a renderer.
func New() *Renderer {
	r := &Renderer{policy: policy()}
	r.md = goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.Footnote,
			highlighting.NewHighlighting(highlighting.WithFormatOptions(chromahtml.WithClasses(true)))),
		goldmark.WithParserOptions(
			parser.WithInlineParsers(util.Prioritized(wikiParser{}, 199), // before links (200)
				util.Prioritized(mathParser{}, 500)),
			parser.WithBlockParsers(util.Prioritized(embedParser{}, 750), // after fenced code (700)
				util.Prioritized(mathBlockParser{}, 760)),
			parser.WithAutoHeadingID(),
			parser.WithASTTransformers(util.Prioritized(attachmentTransformer{}, 100), util.Prioritized(alertTransformer{}, 105),
				util.Prioritized(runTransformer{}, 110), util.Prioritized(&renderTransformer{r: r}, 111), util.Prioritized(mathFenceTransformer{}, 112), util.Prioritized(codeTransformer{}, 115), util.Prioritized(headingTransformer{}, 116),
				util.Prioritized(taskTransformer{}, 120)), // before footnotes (999)
		),
		goldmark.WithRendererOptions(
			html.WithUnsafe(), // raw HTML is kept here and sanitised below
			renderer.WithNodeRenderers(util.Prioritized(wikiRenderer{}, 100), util.Prioritized(embedRenderer{}, 100),
				util.Prioritized(fileLinkRenderer{}, 100), util.Prioritized(runRenderer{}, 100),
				util.Prioritized(taskRenderer{}, 100), util.Prioritized(blockRenderer{}, 100), util.Prioritized(mathRenderer{}, 100),
				util.Prioritized(renderBlockRenderer{}, 100)), // before GFM's (500)
		),
	)
	return r
}

// SanitizeDocument sanitises the HTML of a word-processing document
// (core/office, decision 0057) with the policy of bodies, which allows the
// data: images it uses for the document's own pictures.
func (r *Renderer) SanitizeDocument(html string) string {
	return r.policy.Sanitize(html)
}

// HTML renders src to sanitised HTML.
func (r *Renderer) HTML(src string, o Options) (string, error) {
	pc := parser.NewContext()
	pc.Set(optionsKey, &o)
	var b bytes.Buffer
	if err := r.md.Convert([]byte(src), &b, parser.WithContext(pc)); err != nil {
		return "", err
	}
	return r.policy.Sanitize(b.String()), nil
}

var optionsKey = parser.NewContextKey()

func optionsOf(pc parser.Context) *Options {
	if o, ok := pc.Get(optionsKey).(*Options); ok {
		return o
	}
	return &Options{}
}

// WikiLink is a `[[ref]]` or `[[ref|label]]` link.
type WikiLink struct {
	ast.BaseInline
	Ref    model.Ref
	Label  string // from [[ref|label]]; "" = the title
	Title  string // the target's title when it exists
	Broken bool   // the target does not exist
}

var KindWikiLink = ast.NewNodeKind("WikiLink")

func (n *WikiLink) Kind() ast.NodeKind { return KindWikiLink }

func (n *WikiLink) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Ref": n.Ref.String(), "Label": n.Label}, nil)
}

// wikiParser reads wikilinks with the syntax core/doc.WikiLinks extracts
// for the links table: a target without brackets, bars or newlines, and an
// optional label after the first bar. Code spans and code blocks are parsed
// before inline parsers run, so links in code stay text, as in doc.WikiLinks.
type wikiParser struct{}

func (wikiParser) Trigger() []byte { return []byte{'['} }

func (wikiParser) Parse(_ ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if !bytes.HasPrefix(line, []byte("[[")) {
		return nil
	}
	end := bytes.Index(line[2:], []byte("]]"))
	if end < 0 {
		return nil
	}
	inner := string(line[2 : 2+end])
	if strings.ContainsAny(inner, "[]\n") {
		return nil
	}
	target, label, _ := strings.Cut(inner, "|")
	if strings.TrimSpace(target) == "" {
		return nil
	}
	ref, err := model.ParseRef(strings.TrimSpace(target))
	if err != nil {
		return nil // not a link: stays text, like doc.WikiLinks ignores it
	}
	block.Advance(2 + end + 2)
	n := &WikiLink{Ref: ref, Label: strings.TrimSpace(label), Broken: true}
	if o := optionsOf(pc); o.Resolve != nil {
		if title, ok := o.Resolve(ref); ok {
			n.Title, n.Broken = title, false
		}
	}
	return n
}

type wikiRenderer struct{}

func (wikiRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindWikiLink, func(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		n := node.(*WikiLink)
		text := n.Label
		if text == "" {
			text = n.Title
		}
		if text == "" {
			text = n.Ref.String()
		}
		class := "wikilink"
		if n.Broken {
			class += " broken"
		}
		ref := n.Ref.String()
		fmt.Fprintf(w, `<a class="%s" href="%s" data-ref="%s"`, class, util.EscapeHTML([]byte(LinkScheme+ref)), util.EscapeHTML([]byte(ref)))
		if n.Broken {
			w.WriteString(` title="not found"`)
		}
		w.WriteString(">")
		w.Write(util.EscapeHTML([]byte(text)))
		w.WriteString("</a>")
		return ast.WalkSkipChildren, nil
	})
}

// LinkScheme starts the href of a wikilink; the app opens the target itself.
const LinkScheme = "life:"

// AttachmentScheme starts a Markdown URL that names an attachment (section 13).
const AttachmentScheme = "attachment:"

// attachmentTransformer rewrites attachment:<id> in images and links. A link
// becomes a FileLink, which the app shows with the file's icon and size.
type attachmentTransformer struct{}

func (attachmentTransformer) Transform(doc *ast.Document, _ text.Reader, pc parser.Context) {
	o := optionsOf(pc)
	url := func(id string) string { return attachmentURL(o, id) }
	var links []*ast.Link
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var dest *[]byte
		switch n := n.(type) {
		case *ast.Image:
			dest = &n.Destination
		case *ast.Link:
			dest = &n.Destination
		default:
			return ast.WalkContinue, nil
		}
		if id, ok := bytes.CutPrefix(*dest, []byte(AttachmentScheme)); ok && model.IsID(string(id)) {
			*dest = []byte(url(string(id)))
			if l, ok := n.(*ast.Link); ok {
				l.SetAttributeString(fileLinkID, string(id))
				links = append(links, l)
			}
		}
		return ast.WalkContinue, nil
	})
	for _, l := range links { // after the walk: it must not see the tree change
		id, _ := l.AttributeString(fileLinkID)
		f := &FileLink{Href: string(l.Destination), Title: string(l.Title), Missing: true}
		if o.AttachmentInfo != nil {
			if m, ok := o.AttachmentInfo(id.(string)); ok {
				f.MIME, f.Size, f.Missing = m.MIME, m.Size, false
			}
		}
		for c := l.FirstChild(); c != nil; {
			next := c.NextSibling()
			f.AppendChild(f, c)
			c = next
		}
		l.Parent().ReplaceChild(l.Parent(), l, f)
	}
}

const fileLinkID = "life-attachment"

// FileLink is a Markdown link to an attachment: [name](attachment:<id>).
type FileLink struct {
	ast.BaseInline
	Href    string
	Title   string
	MIME    string
	Size    int64
	Missing bool // the attachment does not exist
}

var KindFileLink = ast.NewNodeKind("FileLink")

func (n *FileLink) Kind() ast.NodeKind { return KindFileLink }

func (n *FileLink) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Href": n.Href, "MIME": n.MIME}, nil)
}

// fileAttrs are the attributes that tell the app what a file link names.
func fileAttrs(mediaType string, size int64, missing bool) string {
	if missing {
		return ` class="life-file missing"`
	}
	s := ` class="life-file"`
	if mt, _, err := mime.ParseMediaType(mediaType); err == nil {
		s += fmt.Sprintf(` data-mime="%s"`, util.EscapeHTML([]byte(mt)))
	}
	return s + fmt.Sprintf(` data-size="%d"`, size)
}

type fileLinkRenderer struct{}

func (fileLinkRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindFileLink, func(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		n := node.(*FileLink)
		if !entering {
			w.WriteString("</a>")
			return ast.WalkContinue, nil
		}
		fmt.Fprintf(w, `<a href="%s"%s`, util.EscapeHTML(util.URLEscape([]byte(n.Href), true)), fileAttrs(n.MIME, n.Size, n.Missing))
		if n.Title != "" {
			fmt.Fprintf(w, ` title="%s"`, util.EscapeHTML([]byte(n.Title)))
		}
		w.WriteString(">")
		return ast.WalkContinue, nil
	})
}

// AttachmentRefs returns the IDs of the attachments src names, in shortcodes
// and in attachment: links and images, each once, in the order the parser
// meets them. References in code stay text and are not counted, as when
// rendering.
func (r *Renderer) AttachmentRefs(src string) []string {
	seen := map[string]bool{}
	var ids []string
	o := Options{Attachment: func(id string) string { // every reference passes here
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
		return ""
	}}
	pc := parser.NewContext()
	pc.Set(optionsKey, &o)
	r.md.Parser().Parse(text.NewReader([]byte(src)), parser.WithContext(pc))
	return ids
}

// attachmentURL is where attachment id is served.
func attachmentURL(o *Options, id string) string {
	if o.Attachment != nil {
		return o.Attachment(id)
	}
	return "/attachment/" + id
}

// policy is the sanitiser. It is bluemonday's policy for user content
// (UGCPolicy), written out so it can leave out one thing: a global "id".
// An id from a body could clobber the app's own elements, so ids are kept
// only for footnote anchors. Added: what the extensions emit (task-list
// check boxes, footnote anchors, highlight classes), wikilinks, and a few
// harmless inline elements (kbd, mark).
func policy() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowAttrs("dir").Matching(bluemonday.Direction).Globally()
	p.AllowAttrs("lang").Matching(regexp.MustCompile(`^[a-zA-Z]{2,20}(-[a-zA-Z0-9]{1,20})*$`)).Globally()
	p.AllowAttrs("title").Matching(bluemonday.Paragraph).Globally()
	p.AllowAttrs("class").Matching(regexp.MustCompile(`^[A-Za-z0-9 _-]+$`)).Globally()

	p.AllowElements("article", "aside", "figure", "figcaption", "section", "summary", "hgroup",
		"h1", "h2", "h3", "h4", "h5", "h6", "br", "div", "hr", "p", "span", "wbr",
		"abbr", "acronym", "cite", "code", "dfn", "em", "mark", "s", "samp", "strong", "sub", "sup", "var", "kbd",
		"b", "i", "pre", "small", "strike", "tt", "u", "rp", "rt", "ruby")
	p.AllowAttrs("open").Matching(regexp.MustCompile(`(?i)^(|open)$`)).OnElements("details")
	p.AllowElements("details")
	p.AllowAttrs("cite").OnElements("blockquote", "q")
	p.AllowElements("blockquote", "q")
	p.AllowAttrs("href").OnElements("a")
	p.AllowAttrs("data-ref").Matching(regexp.MustCompile(`^[A-Za-z0-9:/._@+-]+$`)).OnElements("a")
	p.AllowAttrs("role").Matching(regexp.MustCompile(`^doc-(noteref|backlink|endnotes)$`)).OnElements("a", "div", "section")
	p.AllowAttrs("id").Matching(regexp.MustCompile(`^fn(ref)?:[0-9]+(:[0-9]+)?$`)).OnElements("li", "sup")
	p.AllowAttrs("id").Matching(regexp.MustCompile(`^h-[A-Za-z0-9_-]{1,200}$`)).OnElements("h1", "h2", "h3", "h4", "h5", "h6") // blocks.go
	p.AllowAttrs("datetime").Matching(bluemonday.ISO8601).OnElements("time", "del", "ins")
	p.AllowAttrs("cite").Matching(bluemonday.Paragraph).OnElements("del", "ins")
	p.AllowElements("time", "del", "ins")
	p.AllowAttrs("dir").Matching(bluemonday.Direction).OnElements("bdi", "bdo")
	p.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	p.AllowAttrs("checked", "disabled").Matching(regexp.MustCompile(`^(|checked|disabled)$`)).OnElements("input")
	p.AllowAttrs("data-task").Matching(regexp.MustCompile(`^[0-9]{1,5}$`)).OnElements("input") // tasks.go
	// Shortcode placeholders (embed.go): the app reads these, never a URL.
	p.AllowAttrs("data-kind").Matching(regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)).OnElements("div")
	p.AllowAttrs("data-id").Matching(regexp.MustCompile(`^[0-9A-Z]{26}$`)).OnElements("div")
	p.AllowAttrs("data-mime").Matching(regexp.MustCompile(`^[a-z0-9.+-]{1,64}/[a-z0-9.+-]{1,128}$`)).OnElements("div")
	p.AllowAttrs("data-args").Matching(regexp.MustCompile(`^[A-Za-z0-9%=&._+~*-]{0,1000}$`)).OnElements("div")
	p.AllowAttrs("data-mime").Matching(regexp.MustCompile(`^[a-z0-9.+-]{1,64}/[a-z0-9.+-]{1,128}$`)).OnElements("a")
	p.AllowAttrs("data-size").Matching(regexp.MustCompile(`^[0-9]{1,15}$`)).OnElements("a", "div")
	p.AllowAttrs("data-lang").Matching(regexp.MustCompile(`^[a-z0-9_+-]{1,32}$`)).OnElements("div")
	p.AllowAttrs("data-block").Matching(regexp.MustCompile(`^[0-9]{1,5}$`)).OnElements("div")
	p.AllowLists()
	p.AllowTables()
	p.AllowImages()
	// Images from data: URLs (only image types, base64): pictures of office
	// documents (decision 0057) and rendered SVG (0058); an <img> runs no
	// script. bluemonday applies it to every URL attribute: a data: link
	// leads nowhere in the app, which opens only http, mailto and tel.
	p.AllowDataURIImages()
	// After AllowImages, which calls AllowStandardURLs and so turns
	// rel="nofollow" on (it means nothing in the app).
	p.AllowStandardURLs()
	p.AllowURLSchemes("http", "https", "mailto", "tel", strings.TrimSuffix(LinkScheme, ":"))
	p.RequireNoFollowOnLinks(false)
	return p
}

// CSS returns the stylesheet for highlighted code in a chroma style, e.g.
// "github" for light and "github-dark" for dark themes. An unknown style
// falls back to chroma's default.
func CSS(style string) (string, error) {
	var b bytes.Buffer
	err := chromahtml.New(chromahtml.WithClasses(true)).WriteCSS(&b, styles.Get(style))
	return b.String(), err
}

// ThemedCSS returns the highlighting stylesheet for an app with two themes:
// the light style applies by default and the dark one under darkScope, a
// selector such as `:root[data-theme="dark"]`. Chroma's .bg rule is left
// out: its selector is not limited to code blocks. A token class the light
// style sets and the dark one does not (github-dark leaves punctuation and
// names to the block's colour) is reset under darkScope, so the light
// style's dark text does not show on the dark background.
func ThemedCSS(light, dark, darkScope string) (string, error) {
	var b strings.Builder
	sel := map[string][]string{} // style → its selectors, in order
	for _, s := range []struct{ style, scope string }{{light, ""}, {dark, darkScope}} {
		css, err := CSS(s.style)
		if err != nil {
			return "", err
		}
		for _, line := range strings.Split(css, "\n") {
			comment, rule, ok := strings.Cut(line, "*/ ")
			if !ok || strings.HasPrefix(rule, ".bg ") {
				continue
			}
			if selector, _, ok := strings.Cut(rule, " {"); ok {
				sel[s.scope] = append(sel[s.scope], selector)
			}
			if s.scope != "" {
				rule = s.scope + " " + rule
			}
			b.WriteString(comment + "*/ " + rule + "\n")
		}
	}
	for _, selector := range sel[""] {
		if selector == ".chroma" || !strings.HasPrefix(selector, ".chroma .") || slices.Contains(sel[darkScope], selector) {
			continue
		}
		b.WriteString("/* reset */ " + darkScope + " " + selector +
			" { color: inherit; background-color: transparent; font-weight: inherit; font-style: inherit; text-decoration: inherit }\n")
	}
	return b.String(), nil
}
