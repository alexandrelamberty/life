package render

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Runnable code blocks (decision 0039): a fenced block whose info string is
// "<language> run", such as
//
//	```bash run
//	ls ~/projects
//	```
//
// is rendered inside <div class="life-run" data-lang="bash" data-block="0">,
// numbered in document order; the desktop app adds a Run button and an
// output panel. What runs is taken from the saved body by RunBlocks, with
// the same parser, so the numbers always match. The renderer names any
// language; which ones run is the app's configuration.

// RunBlock is a runnable fenced code block; its child is the code block.
type RunBlock struct {
	ast.BaseBlock
	Lang  string
	Index int
}

var KindRunBlock = ast.NewNodeKind("RunBlock")

func (n *RunBlock) Kind() ast.NodeKind { return KindRunBlock }

func (n *RunBlock) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Lang": n.Lang, "Index": fmt.Sprint(n.Index)}, nil)
}

var runLang = regexp.MustCompile(`^[a-z0-9_+-]{1,32}$`)

// runLanguage is the language of a runnable block's info string, or "".
func runLanguage(info string) string {
	f := strings.Fields(info)
	if len(f) < 2 || f[1] != "run" {
		return ""
	}
	lang := strings.ToLower(f[0])
	if !runLang.MatchString(lang) {
		return ""
	}
	return lang
}

// runTransformer wraps runnable fenced blocks in RunBlocks.
type runTransformer struct{}

func (runTransformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	if nested(pc) { // rendered Markdown (decision 0058): its blocks stay code
		return
	}
	src := reader.Source()
	var blocks []*ast.FencedCodeBlock
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if f, ok := n.(*ast.FencedCodeBlock); ok && entering && f.Info != nil && runLanguage(string(f.Info.Segment.Value(src))) != "" {
			blocks = append(blocks, f)
		}
		return ast.WalkContinue, nil
	})
	for i, f := range blocks { // after the walk: it must not see the tree change
		rb := &RunBlock{Lang: runLanguage(string(f.Info.Segment.Value(src))), Index: i}
		parent := f.Parent()
		parent.ReplaceChild(parent, f, rb)
		rb.AppendChild(rb, f)
	}
}

type runRenderer struct{}

func (runRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindRunBlock, func(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		n := node.(*RunBlock)
		if entering {
			fmt.Fprintf(w, `<div class="life-run" data-lang="%s" data-block="%d">`+"\n", n.Lang, n.Index)
		} else {
			w.WriteString("</div>\n")
		}
		return ast.WalkContinue, nil
	})
}

// Runnable is a runnable block of a body: its language and its code.
type Runnable struct {
	Lang string
	Code string
}

// RunBlocks lists the runnable blocks of src in document order, the order
// of their data-block numbers. Blocks in code spans or other code blocks
// are text, as when rendering.
func (r *Renderer) RunBlocks(src string) []Runnable {
	source := []byte(src)
	doc := r.md.Parser().Parse(text.NewReader(source), parser.WithContext(parser.NewContext()))
	var out []Runnable
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		rb, ok := n.(*RunBlock)
		if !ok || !entering {
			return ast.WalkContinue, nil
		}
		var code strings.Builder
		if f, ok := rb.FirstChild().(*ast.FencedCodeBlock); ok {
			for i := 0; i < f.Lines().Len(); i++ {
				seg := f.Lines().At(i)
				code.Write(seg.Value(source))
			}
		}
		out = append(out, Runnable{Lang: rb.Lang, Code: code.String()})
		return ast.WalkSkipChildren, nil
	})
	return out
}
