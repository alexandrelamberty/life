package render

import (
	"errors"
	"strconv"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Task-list check boxes (decision 0054): each `- [ ]` / `- [x]` box is
// rendered with its number in document order,
//
//	<input data-task="0" disabled="" type="checkbox">
//
// and the app ticks box n with ToggleTask, which finds it in the source with
// the same parser, so the numbers always match. Ticking changes the one byte
// between the brackets and nothing else.

// taskAttr holds a box's number on its node.
var taskAttr = []byte("data-task")

// taskTransformer numbers the check boxes. It runs before the footnote
// transformer moves footnote definitions to the end, so a box keeps its
// number wherever it ends up; ToggleTask reads the number, not the order.
type taskTransformer struct{}

func (taskTransformer) Transform(doc *ast.Document, _ text.Reader, pc parser.Context) {
	if nested(pc) { // rendered Markdown (decision 0058): its boxes do not tick
		return
	}
	i := 0
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if b, ok := n.(*east.TaskCheckBox); ok && entering {
			b.SetAttribute(taskAttr, i)
			i++
		}
		return ast.WalkContinue, nil
	})
}

// taskRenderer writes a check box with its number; it takes the place of
// goldmark's (same output plus data-task).
type taskRenderer struct{}

func (taskRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(east.KindTaskCheckBox, func(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		b := node.(*east.TaskCheckBox)
		w.WriteString("<input")
		if v, ok := b.Attribute(taskAttr); ok {
			w.WriteString(` data-task="` + strconv.Itoa(v.(int)) + `"`)
		}
		if b.IsChecked {
			w.WriteString(` checked=""`)
		}
		w.WriteString(` disabled="" type="checkbox"> `)
		return ast.WalkContinue, nil
	})
}

// TaskBox is a task-list check box of a body.
type TaskBox struct {
	// Offset is the byte offset in the source of the character between the
	// brackets (a space, a tab, x or X).
	Offset  int
	Checked bool
}

// TaskBoxes lists the check boxes of src by their data-task numbers. Boxes
// in code spans, code blocks or block quotes that are not list items are
// text, as when rendering.
func (r *Renderer) TaskBoxes(src string) []TaskBox {
	source := []byte(src)
	doc := r.md.Parser().Parse(text.NewReader(source), parser.WithContext(parser.NewContext()))
	byNum := map[int]TaskBox{}
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		b, ok := n.(*east.TaskCheckBox)
		if !ok || !entering {
			return ast.WalkContinue, nil
		}
		v, ok := b.Attribute(taskAttr)
		if !ok || b.Parent() == nil || b.Parent().Lines().Len() == 0 {
			return ast.WalkContinue, nil
		}
		// The box opens the first line of the list item's text block:
		// the inline parser matched `[`, one character, `]` there.
		start := b.Parent().Lines().At(0).Start
		if start+2 < len(source) && source[start] == '[' && source[start+2] == ']' {
			byNum[v.(int)] = TaskBox{Offset: start + 1, Checked: b.IsChecked}
		}
		return ast.WalkContinue, nil
	})
	out := make([]TaskBox, len(byNum))
	for i := range out {
		b, ok := byNum[i]
		if !ok { // a box whose source could not be found: none can be trusted
			return nil
		}
		out[i] = b
	}
	return out
}

// ErrNoTask says a body has no check box with the number asked for: it was
// changed since it was shown.
var ErrNoTask = errors.New("this check box is no longer in the text; it changed since it was shown")

// ToggleTask ticks (checked) or unticks check box n of src. Ticking writes
// "x", unticking a space; a box already as asked is left as it is, so the
// text comes back unchanged. Nothing else in src changes.
func (r *Renderer) ToggleTask(src string, n int, checked bool) (string, error) {
	boxes := r.TaskBoxes(src)
	if n < 0 || n >= len(boxes) {
		return src, ErrNoTask
	}
	b := boxes[n]
	if b.Checked == checked {
		return src, nil
	}
	c := " "
	if checked {
		c = "x"
	}
	return src[:b.Offset] + c + src[b.Offset+1:], nil
}
