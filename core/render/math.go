package render

import (
	"bytes"
	"html"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Math (decision 0056), as Pandoc, GitHub and Obsidian write it:
//
//	inline $e^{i\pi} + 1 = 0$, and $$\sum_i x_i$$ in a line
//
//	$$
//	\int_0^1 x\,dx = \tfrac12
//	$$
//
// and a fenced ```math block. The TeX is kept as escaped text in
// <span class="life-math"> (inline) or <div class="life-math life-math-display">;
// the app typesets it with KaTeX, the website with Hugo's transform.ToMath.
// Without either, the TeX shows as written.
//
// An inline $ opens only before a character that is not a space, and closes
// only after one, at a $ not followed by a digit, on the same line: "$5 and
// $10" stays text. A backslash escapes a $; math never spans a backtick.

// MathSpan is math found in a line: line[Start:End] is the whole of it,
// dollars included, and line[From:To] the TeX.
type MathSpan struct {
	Start, End int
	From, To   int
	Display    bool
}

// MathAt is the math that starts at line[i], if any. The website's rewrite
// (core/site) and the renderer share it, so both see the same math.
func MathAt(line string, i int) (MathSpan, bool) {
	n := len(line)
	if i >= n || line[i] != '$' || (i > 0 && line[i-1] == '\\') {
		return MathSpan{}, false
	}
	if i+1 < n && line[i+1] == '$' { // $$…$$ in a line
		for j := i + 2; j+1 < n; j++ {
			switch line[j] {
			case '\\':
				j++
			case '`', '\n', '\r':
				return MathSpan{}, false
			case '$':
				if line[j+1] != '$' {
					return MathSpan{}, false
				}
				if len(bytes.TrimSpace([]byte(line[i+2:j]))) == 0 {
					return MathSpan{}, false
				}
				return MathSpan{Start: i, End: j + 2, From: i + 2, To: j, Display: true}, true
			}
		}
		return MathSpan{}, false
	}
	if i+1 >= n || isSpace(line[i+1]) || line[i+1] == '$' {
		return MathSpan{}, false
	}
	for j := i + 1; j < n; j++ {
		switch line[j] {
		case '\\':
			j++
		case '`', '\n', '\r':
			return MathSpan{}, false
		case '$':
			if !isSpace(line[j-1]) && (j+1 >= n || line[j+1] < '0' || line[j+1] > '9') {
				return MathSpan{Start: i, End: j + 1, From: i + 1, To: j}, true
			}
		}
	}
	return MathSpan{}, false
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// MathBlockLine says whether a line (without its indent of up to three
// spaces) opens a display block: "$$" alone, or "$$…$$" as the whole line.
// For the latter, tex is what is between the dollars.
func MathBlockLine(line string) (tex string, oneLine, ok bool) {
	t := string(bytes.TrimSpace([]byte(line)))
	if t == "$$" {
		return "", false, true
	}
	if len(t) > 4 && t[:2] == "$$" && t[len(t)-2:] == "$$" {
		if s, found := MathAt(t, 0); found && s.End == len(t) {
			return t[2 : len(t)-2], true, true
		}
	}
	return "", false, false
}

// Math is TeX to typeset; its lines (blocks) or segment (inline) are the TeX.
type Math struct {
	ast.BaseInline
	Segment text.Segment
	Display bool
}

var KindMath = ast.NewNodeKind("Math")

func (n *Math) Kind() ast.NodeKind { return KindMath }

func (n *Math) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// MathBlock is a display block of TeX, its lines the TeX.
type MathBlock struct {
	ast.BaseBlock
	closed bool
}

var KindMathBlock = ast.NewNodeKind("MathBlock")

func (n *MathBlock) Kind() ast.NodeKind { return KindMathBlock }

func (n *MathBlock) IsRaw() bool { return true }

func (n *MathBlock) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// mathParser reads inline math.
type mathParser struct{}

func (mathParser) Trigger() []byte { return []byte{'$'} }

func (mathParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, seg := block.PeekLine()
	s, ok := MathAt(string(line), 0)
	if !ok {
		return nil
	}
	// A $ right after a backslash was escaped: MathAt cannot see the byte
	// before the line it is given, so look in the source.
	if seg.Start > 0 && block.Source()[seg.Start-1] == '\\' {
		return nil
	}
	block.Advance(s.End)
	return &Math{Segment: text.NewSegment(seg.Start+s.From, seg.Start+s.To), Display: s.Display}
}

// mathBlockParser reads $$ blocks: from a "$$" line to the next one (or the
// end of the container, as a fenced block), or one "$$…$$" line.
type mathBlockParser struct{}

func (mathBlockParser) Trigger() []byte { return []byte{'$'} }

func (mathBlockParser) Open(_ ast.Node, reader text.Reader, _ parser.Context) (ast.Node, parser.State) {
	line, seg := reader.PeekLine()
	tex, oneLine, ok := MathBlockLine(string(line))
	if !ok {
		return nil, parser.NoChildren
	}
	n := &MathBlock{}
	if oneLine {
		start := seg.Start + bytes.Index(line, []byte(tex))
		n.Lines().Append(text.NewSegment(start, start+len(tex)))
		n.closed = true
	}
	reader.Advance(seg.Len() - 1)
	return n, parser.NoChildren
}

func (mathBlockParser) Continue(node ast.Node, reader text.Reader, _ parser.Context) parser.State {
	n := node.(*MathBlock)
	if n.closed {
		return parser.Close
	}
	line, seg := reader.PeekLine()
	if line == nil {
		return parser.Close
	}
	if t := bytes.TrimSpace(line); bytes.Equal(t, []byte("$$")) {
		reader.Advance(seg.Len() - 1)
		n.closed = true
		return parser.Close
	}
	n.Lines().Append(seg)
	reader.Advance(seg.Len() - 1)
	return parser.Continue | parser.NoChildren
}

func (mathBlockParser) Close(ast.Node, text.Reader, parser.Context) {}
func (mathBlockParser) CanInterruptParagraph() bool                 { return true }
func (mathBlockParser) CanAcceptIndentedLine() bool                 { return false }

// mathFenceTransformer turns ```math fenced blocks into MathBlocks.
type mathFenceTransformer struct{}

func (mathFenceTransformer) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	src := reader.Source()
	var fences []*ast.FencedCodeBlock
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if f, ok := n.(*ast.FencedCodeBlock); ok && entering && string(bytes.ToLower(f.Language(src))) == "math" {
			fences = append(fences, f)
		}
		return ast.WalkContinue, nil
	})
	for _, f := range fences {
		m := &MathBlock{closed: true}
		m.SetLines(f.Lines())
		parent := f.Parent()
		parent.ReplaceChild(parent, f, m)
	}
}

type mathRenderer struct{}

func (mathRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindMath, func(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		n := node.(*Math)
		class := "life-math"
		if n.Display {
			class += " life-math-display"
		}
		w.WriteString(`<span class="` + class + `">` + html.EscapeString(string(n.Segment.Value(src))) + `</span>`)
		return ast.WalkSkipChildren, nil
	})
	reg.Register(KindMathBlock, func(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var tex bytes.Buffer
		for i := 0; i < node.Lines().Len(); i++ {
			s := node.Lines().At(i)
			tex.Write(s.Value(src))
		}
		w.WriteString(`<div class="life-math life-math-display">` + html.EscapeString(string(bytes.TrimSpace(tex.Bytes()))) + "</div>\n")
		return ast.WalkSkipChildren, nil
	})
}
