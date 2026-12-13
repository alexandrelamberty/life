package office

import (
	"fmt"
	"strconv"
	"strings"
)

// OpenDocument namespaces.
const (
	nsOffice = "urn:oasis:names:tc:opendocument:xmlns:office:1.0"
	nsText   = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"
	nsTable  = "urn:oasis:names:tc:opendocument:xmlns:table:1.0"
	nsStyle  = "urn:oasis:names:tc:opendocument:xmlns:style:1.0"
	nsFO     = "urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
	nsDraw   = "urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
	nsXlink  = "http://www.w3.org/1999/xlink"
	nsSVG    = "urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
)

// odt is what an ODT body refers to: text styles and list styles.
type odt struct {
	w       *writer
	styles  map[string]format // text style name → its look (parents applied)
	ordered map[string]bool   // list style name/level (1-based) → numbered
	parent  map[string]string
}

func readODT(data []byte) (*Document, error) {
	content, err := part(data, "content.xml", false)
	if err != nil {
		return nil, fmt.Errorf("ODT: %w", err)
	}
	o := &odt{w: &writer{data: data}, styles: map[string]format{}, ordered: map[string]bool{}, parent: map[string]string{}}
	if s, _ := part(data, "styles.xml", true); s != nil {
		o.readStyles(s)
	}
	o.readStyles(content) // automatic styles, after the named ones they build on
	text := content.find(nsOffice, "text")
	if text == nil {
		return nil, fmt.Errorf("ODT: no text body")
	}
	o.blocks(text, 0)
	return o.w.doc(), nil
}

// readStyles reads text and list styles anywhere under n.
func (o *odt) readStyles(n *node) {
	for _, k := range n.Kids {
		switch {
		case k.is(nsStyle, "style"):
			name := k.attr(nsStyle, "name")
			f := o.styles[k.attr(nsStyle, "parent-style-name")]
			if p := k.child(nsStyle, "text-properties"); p != nil {
				if v := p.attr(nsFO, "font-weight"); v != "" {
					f.bold = v == "bold" || v >= "600" && v <= "900"
				}
				if v := p.attr(nsFO, "font-style"); v != "" {
					f.italic = v == "italic" || v == "oblique"
				}
				if v := p.attr(nsStyle, "text-underline-style"); v != "" {
					f.underline = v != "none"
				}
				if v := p.attr(nsStyle, "text-line-through-style"); v != "" {
					f.strike = v != "none"
				}
				if v := p.attr(nsStyle, "text-position"); v != "" {
					f.sup = strings.HasPrefix(v, "super") || (len(v) > 0 && v[0] >= '1' && v[0] <= '9')
					f.sub = strings.HasPrefix(v, "sub") || strings.HasPrefix(v, "-")
				}
			}
			o.styles[name] = f
		case k.is(nsText, "list-style"):
			name := k.attr(nsStyle, "name")
			for _, l := range k.Kids {
				lvl := l.attr(nsText, "level")
				switch {
				case l.is(nsText, "list-level-style-number"):
					o.ordered[name+"/"+lvl] = true
				case l.is(nsText, "list-level-style-bullet"), l.is(nsText, "list-level-style-image"):
					o.ordered[name+"/"+lvl] = false
				}
			}
		default:
			if len(k.Kids) > 0 && !k.is(nsOffice, "body") {
				o.readStyles(k)
			}
		}
	}
}

// blocks writes the headings, paragraphs, lists and tables under n.
func (o *odt) blocks(n *node, depth int) {
	for _, k := range n.Kids {
		switch {
		case k.is(nsText, "h"):
			l, err := strconv.Atoi(k.attr(nsText, "outline-level"))
			if err != nil || l < 1 {
				l = 1
			}
			tag := "h" + strconv.Itoa(min(l, 6))
			o.w.raw("<" + tag + ">")
			o.inline(k, o.styles[k.attr(nsText, "style-name")])
			o.w.raw("</" + tag + ">\n")
		case k.is(nsText, "p"):
			if !odtHasText(k) {
				if k.find(nsDraw, "image") != nil {
					o.inline(k, format{})
				}
				continue
			}
			o.w.raw("<p>")
			o.inline(k, o.styles[k.attr(nsText, "style-name")])
			o.w.raw("</p>\n")
		case k.is(nsText, "list"):
			if depth < maxDepth {
				o.list(k, k.attr(nsText, "style-name"), 1, depth+1)
			}
		case k.is(nsTable, "table"):
			if depth < maxDepth {
				o.table(k, depth+1)
			}
		case k.is(nsText, "section"), k.is(nsText, "index-body"), k.is(nsTable, "table-header-rows"), k.is(nsTable, "table-rows"):
			if depth < maxDepth {
				o.blocks(k, depth+1)
			}
		case k.is(nsText, "table-of-content"), k.is(nsText, "alphabetical-index"), k.is(nsText, "bibliography"):
			if b := k.child(nsText, "index-body"); b != nil && depth < maxDepth {
				o.blocks(b, depth+1)
			}
		}
	}
}

// list writes a text:list; a nested list continues its parent's style.
func (o *odt) list(l *node, style string, level, depth int) {
	if s := l.attr(nsText, "style-name"); s != "" {
		style = s
	}
	tag := "ul"
	if o.ordered[style+"/"+strconv.Itoa(level)] {
		tag = "ol"
	}
	o.w.raw("<" + tag + ">\n")
	for _, item := range l.Kids {
		if !item.is(nsText, "list-item") && !item.is(nsText, "list-header") {
			continue
		}
		o.w.raw("<li>")
		first := true
		for _, k := range item.Kids {
			switch {
			case k.is(nsText, "p"), k.is(nsText, "h"):
				if !first {
					o.w.raw("<br>")
				}
				o.inline(k, o.styles[k.attr(nsText, "style-name")])
				first = false
			case k.is(nsText, "list"):
				if depth < maxDepth {
					o.list(k, style, level+1, depth+1)
				}
			}
		}
		o.w.raw("</li>\n")
	}
	o.w.raw("</" + tag + ">\n")
}

func (o *odt) table(t *node, depth int) {
	o.w.raw("<table>\n")
	var rows func(n *node)
	rows = func(n *node) {
		for _, tr := range n.Kids {
			switch {
			case tr.is(nsTable, "table-row"):
				o.w.raw("<tr>")
				for _, tc := range tr.Kids {
					if tc.is(nsTable, "covered-table-cell") || !tc.is(nsTable, "table-cell") {
						continue
					}
					if v, err := strconv.Atoi(tc.attr(nsTable, "number-columns-spanned")); err == nil && v > 1 && v < 64 {
						o.w.raw(`<td colspan="` + strconv.Itoa(v) + `">`)
					} else {
						o.w.raw("<td>")
					}
					o.blocks(tc, depth)
					o.w.raw("</td>")
				}
				o.w.raw("</tr>\n")
			case tr.is(nsTable, "table-header-rows"), tr.is(nsTable, "table-rows"), tr.is(nsTable, "table-row-group"):
				rows(tr)
			}
		}
	}
	rows(t)
	o.w.raw("</table>\n")
}

// inline writes the text of a paragraph or heading in format f.
func (o *odt) inline(n *node, f format) {
	for _, k := range n.Kids {
		switch {
		case k.Name.Local == "" && k.Text != "":
			o.w.text(collapse(k.Text), f)
		case k.is(nsText, "span"):
			s, ok := o.styles[k.attr(nsText, "style-name")]
			if !ok {
				s = f
			} else {
				s = merge(f, s)
			}
			o.inline(k, s)
		case k.is(nsText, "a"):
			href := k.attr(nsXlink, "href")
			if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") || strings.HasPrefix(href, "mailto:") {
				o.w.raw(`<a href="` + attrEscape(href) + `">`)
				o.inline(k, f)
				o.w.raw("</a>")
			} else {
				o.inline(k, f)
			}
		case k.is(nsText, "s"):
			c, err := strconv.Atoi(k.attr(nsText, "c"))
			if err != nil || c < 1 {
				c = 1
			}
			o.w.text(strings.Repeat(" ", min(c, 100)), format{})
		case k.is(nsText, "tab"):
			o.w.text("\t", format{})
		case k.is(nsText, "line-break"):
			o.w.raw("<br>")
		case k.is(nsDraw, "frame"):
			if img := k.child(nsDraw, "image"); img != nil {
				alt := ""
				if t := k.child(nsSVG, "title"); t != nil {
					alt = textOf(t)
				} else if t := k.child(nsSVG, "desc"); t != nil {
					alt = textOf(t)
				}
				if href := img.attr(nsXlink, "href"); href != "" && !strings.Contains(href, "://") {
					o.w.image(strings.TrimPrefix(href, "./"), alt)
				}
			}
		case k.is(nsDraw, "a"), k.is(nsText, "meta"), k.is(nsText, "ruby-base"), k.is(nsText, "date"), k.is(nsText, "time"),
			k.is(nsText, "page-number"), k.is(nsText, "title"), k.is(nsText, "subject"), k.is(nsText, "author-name"),
			k.is(nsText, "chapter"), k.is(nsText, "sequence"), k.is(nsText, "bookmark-ref"), k.is(nsText, "reference-ref"):
			o.inline(k, f)
		}
		// Notes, annotations, bookmarks, change marks: left out.
	}
}

// collapse turns runs of white space into one space, as ODF text does
// (its spaces beyond the first are text:s).
func collapse(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if !space {
				b.WriteByte(' ')
			}
			space = true
			continue
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

// merge adds s's look to f: a span inside bold text stays bold.
func merge(f, s format) format {
	return format{bold: f.bold || s.bold, italic: f.italic || s.italic, underline: f.underline || s.underline,
		strike: f.strike || s.strike, sup: f.sup || s.sup, sub: f.sub || s.sub}
}

func odtHasText(n *node) bool {
	for _, k := range n.Kids {
		if k.Name.Local == "" && strings.TrimSpace(k.Text) != "" {
			return true
		}
		if (k.is(nsText, "span") || k.is(nsText, "a")) && odtHasText(k) {
			return true
		}
	}
	return false
}
