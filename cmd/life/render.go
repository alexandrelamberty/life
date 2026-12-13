package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"

	"life/core/model"
)

// renderItem prints an item formatted for the terminal (`show --render`,
// decision 0012): a header with the title and fields, then the body.
// Colours follow NO_COLOR and TTY detection.
func (e *env) renderItem(ctx context.Context, a *app, it *model.Item, slug string) error {
	st := e.styles()
	var b strings.Builder
	b.WriteString(st.title(it.DisplayTitle()) + "\n")
	meta := []string{string(it.Type), slug}
	if s := statusOf(it); s != "" {
		meta = append(meta, s)
	}
	if len(it.Tags) > 0 {
		meta = append(meta, "#"+strings.Join(it.Tags, " #"))
	}
	if it.Pinned {
		meta = append(meta, "pinned")
	}
	if it.Archived {
		meta = append(meta, "archived")
	}
	meta = append(meta, "updated "+e.formatDate(it.Updated))
	b.WriteString(st.dim(strings.Join(meta, " · ")) + "\n")
	for _, f := range model.MetaFields(it.Meta) {
		v := f.String()
		if f.Kind == model.FieldList {
			v = strings.Join(f.List(), ", ")
		}
		if v != "" && f.Name != "status" && f.Name != "read_status" {
			b.WriteString(st.dim(f.Name+": ") + v + "\n")
		}
	}
	b.WriteString("\n")
	body := e.resolveWikiLinks(ctx, a, it.Body)
	b.WriteString(renderMarkdown(body, st))
	_, err := fmt.Fprint(e.stdout, strings.TrimRight(b.String(), "\n")+"\n")
	return err
}

var wikiLinkRe = regexp.MustCompile(`\[\[([0-9A-Za-z]{26})(?:\|([^\[\]\n]*))?\]\]`)

// resolveWikiLinks replaces [[id]] with the target's title; a missing target
// is shown as broken, never an error (section 13).
func (e *env) resolveWikiLinks(ctx context.Context, a *app, body string) string {
	return wikiLinkRe.ReplaceAllStringFunc(body, func(m string) string {
		sub := wikiLinkRe.FindStringSubmatch(m)
		label := sub[2]
		it, err := a.db.Item(ctx, strings.ToUpper(sub[1]))
		switch {
		case err != nil && label == "":
			return "[[" + sub[1] + " (missing)]]"
		case err != nil:
			return "[[" + label + " (missing)]]"
		case label == "":
			label = it.DisplayTitle()
		}
		return "[[" + label + "]]"
	})
}

type styles struct{ color bool }

func (e *env) styles() styles {
	return styles{color: e.stdoutTTY && e.getenv("NO_COLOR") == ""}
}

func (s styles) wrap(code, text string) string {
	if !s.color || text == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s styles) title(t string) string  { return s.wrap("1;4", t) }
func (s styles) bold(t string) string   { return s.wrap("1", t) }
func (s styles) italic(t string) string { return s.wrap("3", t) }
func (s styles) code(t string) string   { return s.wrap("36", t) }
func (s styles) dim(t string) string    { return s.wrap("2", t) }
func (s styles) link(t string) string   { return s.wrap("4;34", t) }

var md = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote))

// renderMarkdown formats Markdown for a terminal: headings, emphasis, code,
// lists, quotes, links, tables (as text) and thematic breaks.
func renderMarkdown(src string, st styles) string {
	source := []byte(src)
	doc := md.Parser().Parse(text.NewReader(source))
	r := &termRenderer{src: source, st: st}
	r.block(doc, "")
	return r.out.String()
}

type termRenderer struct {
	src []byte
	st  styles
	out strings.Builder
}

func (r *termRenderer) block(n ast.Node, indent string) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Heading:
			line := r.inline(c)
			if c.Level <= 2 {
				line = r.st.title(line)
			} else {
				line = r.st.bold(line)
			}
			r.out.WriteString(indent + line + "\n\n")
		case *ast.Paragraph, *ast.TextBlock:
			for _, l := range strings.Split(r.inline(c), "\n") {
				r.out.WriteString(indent + l + "\n")
			}
			if _, tight := c.(*ast.TextBlock); !tight {
				r.out.WriteString("\n")
			}
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			lines := c.Lines()
			for i := 0; i < lines.Len(); i++ {
				seg := lines.At(i)
				r.out.WriteString(indent + "    " + r.st.code(strings.TrimRight(string(seg.Value(r.src)), "\n")) + "\n")
			}
			r.out.WriteString("\n")
		case *ast.Blockquote:
			var inner termRenderer
			inner.src, inner.st = r.src, r.st
			inner.block(c, "")
			for _, l := range strings.Split(strings.TrimRight(inner.out.String(), "\n"), "\n") {
				r.out.WriteString(indent + r.st.dim("│ ") + l + "\n")
			}
			r.out.WriteString("\n")
		case *ast.List:
			n := c.Start
			for item := c.FirstChild(); item != nil; item = item.NextSibling() {
				marker := "• "
				if c.IsOrdered() {
					marker = fmt.Sprintf("%d. ", n)
					n++
				}
				if cb, ok := firstTaskCheckBox(item); ok {
					marker = map[bool]string{true: "[x] ", false: "[ ] "}[cb]
				}
				var inner termRenderer
				inner.src, inner.st = r.src, r.st
				inner.block(item, "")
				lines := strings.Split(strings.TrimRight(inner.out.String(), "\n"), "\n")
				pad := strings.Repeat(" ", len([]rune(marker)))
				for i, l := range lines {
					if i == 0 {
						r.out.WriteString(indent + marker + l + "\n")
					} else if l != "" {
						r.out.WriteString(indent + pad + l + "\n")
					}
				}
			}
			r.out.WriteString("\n")
		case *ast.ThematicBreak:
			r.out.WriteString(indent + r.st.dim(strings.Repeat("─", 40)) + "\n\n")
		case *east.Table:
			for row := c.FirstChild(); row != nil; row = row.NextSibling() {
				var cells []string
				for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
					cells = append(cells, r.inline(cell))
				}
				line := strings.Join(cells, " │ ")
				if _, ok := row.(*east.TableHeader); ok {
					line = r.st.bold(line)
				}
				r.out.WriteString(indent + line + "\n")
			}
			r.out.WriteString("\n")
		case *ast.HTMLBlock:
			lines := c.Lines()
			for i := 0; i < lines.Len(); i++ {
				seg := lines.At(i)
				r.out.WriteString(indent + r.st.dim(strings.TrimRight(string(seg.Value(r.src)), "\n")) + "\n")
			}
		default:
			r.block(c, indent)
		}
	}
}

func firstTaskCheckBox(item ast.Node) (bool, bool) {
	if p := item.FirstChild(); p != nil {
		if cb, ok := p.FirstChild().(*east.TaskCheckBox); ok {
			return cb.IsChecked, true
		}
	}
	return false, false
}

func (r *termRenderer) inline(n ast.Node) string {
	var b strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Text:
			b.Write(c.Segment.Value(r.src))
			if c.HardLineBreak() || c.SoftLineBreak() {
				b.WriteString("\n")
			}
		case *ast.String:
			b.Write(c.Value)
		case *ast.CodeSpan:
			b.WriteString(r.st.code(r.plain(c)))
		case *ast.Emphasis:
			if c.Level >= 2 {
				b.WriteString(r.st.bold(r.inline(c)))
			} else {
				b.WriteString(r.st.italic(r.inline(c)))
			}
		case *ast.Link:
			label := r.inline(c)
			b.WriteString(r.st.link(label))
			if dest := string(c.Destination); dest != label {
				b.WriteString(r.st.dim(" (" + dest + ")"))
			}
		case *ast.AutoLink:
			b.WriteString(r.st.link(string(c.URL(r.src))))
		case *ast.Image:
			b.WriteString(r.st.dim("[image: " + r.inline(c) + "]"))
		case *ast.RawHTML:
			segs := c.Segments
			for i := 0; i < segs.Len(); i++ {
				seg := segs.At(i)
				b.WriteString(r.st.dim(string(seg.Value(r.src))))
			}
		case *east.TaskCheckBox:
			// rendered as the list marker
		case *east.Strikethrough:
			b.WriteString(r.st.wrap("9", r.inline(c)))
		default:
			b.WriteString(r.inline(c))
		}
	}
	return strings.TrimLeft(b.String(), " ")
}

func (r *termRenderer) plain(n ast.Node) string {
	var b strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok {
			b.Write(t.Segment.Value(r.src))
		} else {
			b.WriteString(r.plain(c))
		}
	}
	return b.String()
}
