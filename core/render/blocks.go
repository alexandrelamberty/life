package render

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Blocks the preview shows in a frame of their own (decision 0055):
//
//   - Alerts, GitHub's syntax as Hugo reads it: a block quote whose first
//     line is `[!NOTE]`, `[!TIP]`, `[!IMPORTANT]`, `[!WARNING]` or
//     `[!CAUTION]` (any word works, in any case), optionally followed by a
//     title. It is rendered as
//     <div class="markdown-alert markdown-alert-note"><p class="markdown-alert-title">Note</p>…</div>.
//   - Code blocks, wrapped in <div class="life-code" data-lang="go"> so the
//     app can show the language and a Copy button. Runnable blocks have their
//     own frame (run.go) and are not wrapped again.
//   - Diagrams (```mermaid, ```dot, ```graphviz, decision 0056) are framed in
//     <div class="life-diagram" data-kind="mermaid"> around the highlighted
//     source instead; the app draws them, and shows the source without it.
//   - Headings get an id, `h-` and goldmark's slug of their text
//     (`## Set up` → h-set-up), so `[see](#set-up)` scrolls there in the app;
//     the prefix keeps a body's ids apart from the app's own.

// Alert is a block quote marked as an alert; its children are the quote's.
type Alert struct {
	ast.BaseBlock
	AlertType string // lower case: note, tip, important, warning, caution, or another word
	Title     string // "" = the type's name
}

var KindAlert = ast.NewNodeKind("Alert")

func (n *Alert) Kind() ast.NodeKind { return KindAlert }

func (n *Alert) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Type": n.AlertType, "Title": n.Title}, nil)
}

// alertLine is an alert's first line: the type, a fold sign Obsidian and
// Hugo accept (ignored here), and an optional title.
var alertLine = regexp.MustCompile(`^\[!([A-Za-z]{1,20})\][+-]?(?:[ \t]+(.*?))?[ \t]*\r?\n?$`)

// alertTransformer turns marked block quotes into Alerts.
type alertTransformer struct{}

func (alertTransformer) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	src := reader.Source()
	var quotes []*ast.Blockquote
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if q, ok := n.(*ast.Blockquote); ok && entering {
			quotes = append(quotes, q)
		}
		return ast.WalkContinue, nil
	})
	for _, q := range quotes { // after the walk: it must not see the tree change
		p, ok := q.FirstChild().(*ast.Paragraph)
		if !ok || p.Lines().Len() == 0 {
			continue
		}
		first := p.Lines().At(0)
		m := alertLine.FindSubmatch(first.Value(src))
		if m == nil {
			continue
		}
		a := &Alert{AlertType: strings.ToLower(string(m[1])), Title: string(m[2])}
		// The marker's line is not text of the alert: drop the inlines on it.
		for c := p.FirstChild(); c != nil; {
			next := c.NextSibling()
			if start, ok := firstStart(c); !ok || start >= first.Stop {
				break
			}
			p.RemoveChild(p, c)
			c = next
		}
		if !p.HasChildren() {
			q.RemoveChild(q, p)
		}
		parent := q.Parent()
		parent.ReplaceChild(parent, q, a)
		for c := q.FirstChild(); c != nil; {
			next := c.NextSibling()
			a.AppendChild(a, c)
			c = next
		}
	}
}

// firstStart is where the first text under n starts in the source.
func firstStart(n ast.Node) (int, bool) {
	if t, ok := n.(*ast.Text); ok {
		return t.Segment.Start, true
	}
	if r, ok := n.(*ast.RawHTML); ok && r.Segments.Len() > 0 {
		return r.Segments.At(0).Start, true
	}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if s, ok := firstStart(c); ok {
			return s, true
		}
	}
	return 0, false
}

// CodeBlock frames a code block; its child is the block.
type CodeBlock struct {
	ast.BaseBlock
	Lang    string // "" = none or not a plain name
	Diagram string // mermaid or dot: a diagram the app draws (math.go's decision 0056)
}

// Diagrams maps a fence's language to the kind of diagram it is drawn as.
var Diagrams = map[string]string{"mermaid": "mermaid", "dot": "dot", "graphviz": "dot"}

var KindCodeBlock = ast.NewNodeKind("LifeCodeBlock")

func (n *CodeBlock) Kind() ast.NodeKind { return KindCodeBlock }

func (n *CodeBlock) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Lang": n.Lang}, nil)
}

// codeTransformer frames fenced and indented code blocks, after the run
// transformer has framed the runnable ones.
type codeTransformer struct{}

func (codeTransformer) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	src := reader.Source()
	var blocks []ast.Node
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch n.(type) {
		case *RunBlock:
			return ast.WalkSkipChildren, nil
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			if entering {
				blocks = append(blocks, n)
			}
		}
		return ast.WalkContinue, nil
	})
	for _, b := range blocks {
		cb := &CodeBlock{}
		if f, ok := b.(*ast.FencedCodeBlock); ok {
			if l := strings.ToLower(string(f.Language(src))); runLang.MatchString(l) {
				cb.Lang = l
				cb.Diagram = Diagrams[l]
			}
		}
		parent := b.Parent()
		parent.ReplaceChild(parent, b, cb)
		cb.AppendChild(cb, b)
	}
}

// headingTransformer prefixes goldmark's heading ids with h-.
type headingTransformer struct{}

func (headingTransformer) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			if v, ok := h.AttributeString("id"); ok {
				if id, ok := v.([]byte); ok {
					h.SetAttributeString("id", append([]byte("h-"), id...))
				}
			}
		}
		return ast.WalkContinue, nil
	})
}

// blockRenderer writes Alerts and CodeBlocks.
type blockRenderer struct{}

func (blockRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindAlert, func(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		n := node.(*Alert)
		if !entering {
			w.WriteString("</div>\n")
			return ast.WalkContinue, nil
		}
		title := n.Title
		if title == "" {
			title = strings.ToUpper(n.AlertType[:1]) + n.AlertType[1:]
		}
		fmt.Fprintf(w, `<div class="markdown-alert markdown-alert-%s">`+"\n"+`<p class="markdown-alert-title">%s</p>`+"\n",
			n.AlertType, html.EscapeString(title))
		return ast.WalkContinue, nil
	})
	reg.Register(KindCodeBlock, func(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		n := node.(*CodeBlock)
		switch {
		case !entering:
			w.WriteString("</div>\n")
		case n.Diagram != "":
			fmt.Fprintf(w, `<div class="life-diagram" data-kind="%s" data-lang="%s">`+"\n", n.Diagram, n.Lang)
		case n.Lang != "":
			fmt.Fprintf(w, `<div class="life-code" data-lang="%s">`+"\n", n.Lang)
		default:
			w.WriteString(`<div class="life-code">` + "\n")
		}
		return ast.WalkContinue, nil
	})
}
