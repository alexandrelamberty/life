package render

import (
	"bytes"
	"html"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/microcosm-cc/bluemonday"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// FeedHTML makes a feed entry's content or summary safe to show in the app
// (decision 0117). Feeds give HTML written for any page, or plain text
// (YouTube descriptions): text becomes paragraphs with its web addresses as
// links. Relative links and images are resolved against base (the entry's
// address), images load lazily without a referrer, and everything goes
// through an allow-list: no scripts, styles, forms, frames or event
// attributes.
func FeedHTML(src, base string) string {
	src = strings.TrimSpace(src)
	if src == "" {
		return ""
	}
	if !LooksLikeHTML(src) {
		return textHTML(src)
	}
	return feedPolicy().Sanitize(resolveFeedURLs(src, base))
}

var htmlTag = regexp.MustCompile(`<(/?[a-zA-Z][a-zA-Z0-9]*)[\s/>]|&(#[0-9]+|#x[0-9a-fA-F]+|[a-zA-Z]+);`)

// LooksLikeHTML says whether a feed's text is HTML: it has a tag or an
// entity. Feeds do not say which they give.
func LooksLikeHTML(s string) bool { return htmlTag.MatchString(s) }

var webAddr = regexp.MustCompile(`https?://[^\s<>"']+[^\s<>"'.,;:!?)\]]`)

// textHTML turns plain text into paragraphs, single newlines into breaks,
// and web addresses into links.
func textHTML(s string) string {
	var b strings.Builder
	for _, para := range regexp.MustCompile(`\n\s*\n`).Split(strings.ReplaceAll(s, "\r\n", "\n"), -1) {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		b.WriteString("<p>")
		for i, line := range strings.Split(para, "\n") {
			if i > 0 {
				b.WriteString("<br>")
			}
			last := 0
			for _, m := range webAddr.FindAllStringIndex(line, -1) {
				b.WriteString(html.EscapeString(line[last:m[0]]))
				u := html.EscapeString(line[m[0]:m[1]])
				b.WriteString(`<a href="` + u + `">` + u + `</a>`)
				last = m[1]
			}
			b.WriteString(html.EscapeString(line[last:]))
		}
		b.WriteString("</p>")
	}
	return b.String()
}

// resolveFeedURLs makes the href and src of src's elements absolute against base
// and marks images lazy and without referrer. Unparsable input is returned
// as it is, for the sanitiser.
func resolveFeedURLs(src, base string) string {
	bu, _ := url.Parse(base)
	ctx := &xhtml.Node{Type: xhtml.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := xhtml.ParseFragment(strings.NewReader(src), ctx)
	if err != nil {
		return src
	}
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			for i, a := range n.Attr {
				if (a.Key == "href" || a.Key == "src") && bu != nil {
					if u, err := bu.Parse(strings.TrimSpace(a.Val)); err == nil {
						n.Attr[i].Val = u.String()
					}
				}
			}
			if n.DataAtom == atom.Img {
				n.Attr = append(dropAttrs(n.Attr, "loading", "referrerpolicy", "srcset", "sizes"),
					xhtml.Attribute{Key: "loading", Val: "lazy"}, xhtml.Attribute{Key: "referrerpolicy", Val: "no-referrer"})
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	var b bytes.Buffer
	for _, n := range nodes {
		walk(n)
		if err := xhtml.Render(&b, n); err != nil {
			return src
		}
	}
	return b.String()
}

func dropAttrs(attrs []xhtml.Attribute, keys ...string) []xhtml.Attribute {
	out := attrs[:0]
	for _, a := range attrs {
		drop := false
		for _, k := range keys {
			drop = drop || strings.EqualFold(a.Key, k)
		}
		if !drop {
			out = append(out, a)
		}
	}
	return out
}

var (
	feedPolicyOnce sync.Once
	feedPolicyP    *bluemonday.Policy
)

// feedPolicy is the allow-list for feed HTML: text, lists, tables,
// quotes, code, images and figures; http(s) and mailto links only; no
// classes, ids or styles, which belong to the feed's own site.
func feedPolicy() *bluemonday.Policy {
	feedPolicyOnce.Do(func() {
		p := bluemonday.NewPolicy()
		p.AllowAttrs("dir").Matching(bluemonday.Direction).Globally()
		p.AllowAttrs("lang").Matching(regexp.MustCompile(`^[a-zA-Z]{2,20}(-[a-zA-Z0-9]{1,20})*$`)).Globally()
		p.AllowAttrs("title").Matching(bluemonday.Paragraph).Globally()
		p.AllowElements("article", "aside", "figure", "figcaption", "section", "summary", "details",
			"h1", "h2", "h3", "h4", "h5", "h6", "br", "div", "hr", "p", "span", "wbr",
			"abbr", "cite", "code", "dfn", "em", "mark", "s", "samp", "strong", "sub", "sup", "var", "kbd",
			"b", "i", "pre", "small", "u", "time", "del", "ins", "blockquote", "q")
		p.AllowAttrs("href").OnElements("a")
		p.AllowLists()
		p.AllowTables()
		p.AllowImages()
		p.AllowAttrs("loading").Matching(regexp.MustCompile(`^lazy$`)).OnElements("img")
		p.AllowAttrs("referrerpolicy").Matching(regexp.MustCompile(`^no-referrer$`)).OnElements("img")
		p.AllowStandardURLs()
		p.AllowURLSchemes("http", "https", "mailto")
		p.RequireNoFollowOnLinks(false)
		p.RequireNoReferrerOnLinks(true)
		feedPolicyP = p
	})
	return feedPolicyP
}

// FeedText is a feed entry's content or summary as plain text, for the
// terminal and for tools (decision 0117): paragraphs and headings
// separated by blank lines, list items with "- ", links as their text with
// the address in angle brackets when it differs, images as [image: alt].
func FeedText(src, base string) string { return feedText(src, base, true) }

// FeedWords is a feed entry's text without the link addresses and image
// markers FeedText adds: the words a list's excerpt shows.
func FeedWords(src string) string { return feedText(src, "", false) }

func feedText(src, base string, marks bool) string {
	src = strings.TrimSpace(src)
	if src == "" {
		return ""
	}
	if !LooksLikeHTML(src) {
		return strings.TrimSpace(strings.ReplaceAll(src, "\r\n", "\n"))
	}
	ctx := &xhtml.Node{Type: xhtml.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := xhtml.ParseFragment(strings.NewReader(resolveFeedURLs(src, base)), ctx)
	if err != nil {
		return src
	}
	t := textWriter{marks: marks}
	for _, n := range nodes {
		t.node(n)
	}
	return t.String()
}

type textWriter struct {
	b       strings.Builder
	pending int // newlines owed before the next text
	pre     bool
	marks   bool // link addresses and [image: alt]
}

func (t *textWriter) breakLines(n int) {
	if t.b.Len() > 0 && n > t.pending {
		t.pending = n
	}
}

func (t *textWriter) text(s string) {
	if !t.pre {
		s = spaces.ReplaceAllString(s, " ")
		if t.pending > 0 || t.b.Len() == 0 || strings.HasSuffix(t.b.String(), " ") || strings.HasSuffix(t.b.String(), "\n") {
			s = strings.TrimLeft(s, " ")
		}
		if s == "" {
			return
		}
	}
	if t.pending > 0 {
		t.b.WriteString(strings.Repeat("\n", t.pending))
		t.pending = 0
	}
	t.b.WriteString(s)
}

var blockElems = map[atom.Atom]bool{atom.P: true, atom.Div: true, atom.Section: true, atom.Article: true,
	atom.Blockquote: true, atom.Figure: true, atom.Figcaption: true, atom.Table: true, atom.Ul: true, atom.Ol: true,
	atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true, atom.Pre: true,
	atom.Hr: true, atom.Details: true, atom.Aside: true}

func (t *textWriter) node(n *xhtml.Node) {
	switch n.Type {
	case xhtml.TextNode:
		t.text(n.Data)
		return
	case xhtml.ElementNode:
	default:
		return
	}
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Head, atom.Noscript, atom.Iframe, atom.Template:
		return
	case atom.Br:
		t.breakLines(1)
		return
	case atom.Img:
		if alt := strings.TrimSpace(attr(n, "alt")); alt != "" && t.marks {
			t.text("[image: " + alt + "]")
		}
		return
	case atom.Li, atom.Tr:
		t.breakLines(1)
		if n.DataAtom == atom.Li {
			t.text("- ")
		}
	}
	block := blockElems[n.DataAtom]
	if block {
		t.breakLines(2)
	}
	if n.DataAtom == atom.Pre {
		t.pre = true
	}
	start := t.b.Len()
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		t.node(c)
	}
	if n.DataAtom == atom.Pre {
		t.pre = false
	}
	if n.DataAtom == atom.A && t.marks {
		href := attr(n, "href")
		shown := strings.TrimSpace(t.b.String()[start:])
		if strings.HasPrefix(href, "http") && href != shown {
			t.text(" <" + href + ">")
		}
	}
	if block {
		t.breakLines(2)
	}
}

func attr(n *xhtml.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

var spaces = regexp.MustCompile(`\s+`)

func (t *textWriter) String() string {
	lines := strings.Split(t.b.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
