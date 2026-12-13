package render

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"golang.org/x/net/html"
	xatom "golang.org/x/net/html/atom"
)

// Rendering code (decision 0058), as Run does for running it: a fenced
// block whose info string is "<language> render" shows its code and, under
// it, what it renders to:
//
//	```html render
//	<p>Hello <b>world</b></p>
//	```
//
// markdown (or md), html and svg render. The output is made when the body
// is rendered, by Go, and sanitised with the body: Markdown as a body of
// its own (no run bars, no task boxes that tick, no render blocks inside),
// HTML by the policy and balanced, so it stays in its box, and SVG as an
// <img> from a data: URL, so it runs no script. {{< render <id> >}} does the
// same for an attached .md, .html or .svg file (Rendered).

// RenderLangs maps the languages a block can render to their kind.
var RenderLangs = map[string]string{"markdown": "markdown", "md": "markdown", "html": "html", "svg": "svg"}

// MaxRendered bounds the source Rendered accepts.
const MaxRendered = 1 << 20

// ErrNotRendered is returned for a kind of source that does not render.
var ErrNotRendered = errors.New("only Markdown, HTML and SVG render")

// RenderKind is the kind a fence's info string renders as, or "".
func RenderKind(info string) string {
	f := strings.Fields(info)
	if len(f) < 2 || f[1] != "render" {
		return ""
	}
	return RenderLangs[strings.ToLower(f[0])]
}

// RenderFileKind is the kind an attached file renders as, or "".
func RenderFileKind(mediaType, filename string) string {
	mt := strings.ToLower(strings.TrimSpace(strings.Split(mediaType, ";")[0]))
	ext := strings.ToLower(filename[strings.LastIndex(filename, ".")+1:])
	switch {
	case mt == "text/markdown" || ext == "md" || ext == "markdown":
		return "markdown"
	case mt == "text/html" || ext == "html" || ext == "htm":
		return "html"
	case mt == "image/svg+xml" || ext == "svg":
		return "svg"
	}
	return ""
}

// nestedKey marks a body rendered inside another: its run blocks, task
// boxes and render blocks are plain, so they cannot act on the outer body.
var nestedKey = parser.NewContextKey()

func nested(pc parser.Context) bool { return pc.Get(nestedKey) != nil }

// Rendered renders src of kind (markdown, html or svg) to sanitised HTML.
func (r *Renderer) Rendered(kind, src string, o Options) (string, error) {
	if len(src) > MaxRendered {
		return "", fmt.Errorf("larger than %d MB: not rendered", MaxRendered>>20)
	}
	var out string
	switch kind {
	case "markdown":
		pc := parser.NewContext()
		pc.Set(optionsKey, &o)
		pc.Set(nestedKey, true)
		var b bytes.Buffer
		if err := r.md.Convert([]byte(src), &b, parser.WithContext(pc)); err != nil {
			return "", err
		}
		out = b.String()
	case "html":
		out = src
	case "svg":
		if !strings.Contains(src, "<svg") {
			return "", errors.New("not an SVG image")
		}
		out = `<img class="life-svg" alt="" src="data:image/svg+xml;base64,` + base64.StdEncoding.EncodeToString([]byte(src)) + `">`
	default:
		return "", ErrNotRendered
	}
	return balance(r.policy.Sanitize(out)), nil
}

// balance parses HTML as the content of a div and writes it again, every
// element closed: a stray </div> in a fragment cannot close the box it is
// shown in.
func balance(s string) string {
	nodes, err := html.ParseFragment(strings.NewReader(s), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: xatom.Div})
	if err != nil {
		return ""
	}
	var b bytes.Buffer
	for _, n := range nodes {
		html.Render(&b, n)
	}
	return b.String()
}

// RenderBlock is a fenced block marked "render"; its child is the block.
type RenderBlock struct {
	ast.BaseBlock
	Lang   string // markdown, html or svg
	Output string // sanitised HTML
	Err    string
}

var KindRenderBlock = ast.NewNodeKind("RenderBlock")

func (n *RenderBlock) Kind() ast.NodeKind { return KindRenderBlock }

func (n *RenderBlock) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Lang": n.Lang}, nil)
}

// renderTransformer wraps render blocks and renders them, with the
// renderer it belongs to.
type renderTransformer struct{ r *Renderer }

func (t *renderTransformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	if nested(pc) {
		return
	}
	src := reader.Source()
	var blocks []*ast.FencedCodeBlock
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if f, ok := n.(*ast.FencedCodeBlock); ok && entering && f.Info != nil && RenderKind(string(f.Info.Segment.Value(src))) != "" {
			blocks = append(blocks, f)
		}
		return ast.WalkContinue, nil
	})
	o := optionsOf(pc)
	for _, f := range blocks {
		var code bytes.Buffer
		for i := 0; i < f.Lines().Len(); i++ {
			seg := f.Lines().At(i)
			code.Write(seg.Value(src))
		}
		rb := &RenderBlock{Lang: RenderKind(string(f.Info.Segment.Value(src)))}
		out, err := t.r.Rendered(rb.Lang, code.String(), *o)
		if err != nil {
			rb.Err = err.Error()
		}
		rb.Output = out
		parent := f.Parent()
		parent.ReplaceChild(parent, f, rb)
		rb.AppendChild(rb, f)
	}
}

type renderBlockRenderer struct{}

func (renderBlockRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindRenderBlock, func(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		n := node.(*RenderBlock)
		if entering {
			fmt.Fprintf(w, `<div class="life-rendered" data-lang="%s">`+"\n", n.Lang)
			return ast.WalkContinue, nil
		}
		if n.Err != "" {
			w.WriteString(`<p class="life-embed-error">` + html.EscapeString(n.Err) + "</p>\n")
		} else {
			w.WriteString(`<div class="life-rendered-output">` + n.Output + "</div>\n")
		}
		w.WriteString("</div>\n")
		return ast.WalkContinue, nil
	})
}
