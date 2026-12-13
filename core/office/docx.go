package office

import (
	"fmt"
	"html"
	"path"
	"strconv"
	"strings"
)

// Office Open XML namespaces.
const (
	nsW  = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	nsR  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsA  = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsWP = "http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
	nsMC = "http://schemas.openxmlformats.org/markup-compatibility/2006"
	nsV  = "urn:schemas-microsoft-com:vml"
)

// docx is what a DOCX body refers to: relationships, styles, numbering.
type docx struct {
	w        *writer
	rels     map[string]rel    // by r:id
	heading  map[string]int    // paragraph style ID → heading level
	styleNum map[string]numRef // paragraph style ID → its list
	ordered  map[string]bool   // numId/ilvl → numbered (else bullets)
}

type rel struct {
	target   string
	external bool
}

type numRef struct {
	numID string
	level int
}

func readDOCX(data []byte) (*Document, error) {
	body, err := part(data, "word/document.xml", false)
	if err != nil {
		return nil, fmt.Errorf("DOCX: %w", err)
	}
	d := &docx{w: &writer{data: data}, rels: map[string]rel{}, heading: map[string]int{}, styleNum: map[string]numRef{},
		ordered: map[string]bool{}}
	if rels, _ := part(data, "word/_rels/document.xml.rels", true); rels != nil {
		d.readRels(rels)
	}
	if styles, _ := part(data, "word/styles.xml", true); styles != nil {
		d.readStyles(styles)
	}
	if num, _ := part(data, "word/numbering.xml", true); num != nil {
		d.readNumbering(num)
	}
	b := body.find(nsW, "body")
	if b == nil {
		return nil, fmt.Errorf("DOCX: no body")
	}
	d.blocks(b, 0)
	return d.w.doc(), nil
}

func (d *docx) readRels(n *node) {
	for _, r := range n.Kids {
		if r.Name.Local == "Relationship" {
			id := r.attr("", "Id")
			target := r.attr("", "Target")
			external := r.attr("", "TargetMode") == "External"
			if !external && !strings.HasPrefix(target, "/") {
				target = path.Join("word", target)
			}
			d.rels[id] = rel{target: strings.TrimPrefix(target, "/"), external: external}
		}
		if len(r.Kids) > 0 {
			d.readRels(r)
		}
	}
}

func (d *docx) readStyles(root *node) {
	styles := root.find(nsW, "styles")
	if styles == nil {
		return
	}
	for _, s := range styles.Kids {
		if !s.is(nsW, "style") || s.attr(nsW, "type") != "paragraph" {
			continue
		}
		id := s.attr(nsW, "styleId")
		name := ""
		if n := s.child(nsW, "name"); n != nil {
			name = strings.ToLower(n.attr(nsW, "val"))
		}
		switch {
		case name == "title":
			d.heading[id] = 1
		case strings.HasPrefix(name, "heading "):
			if l, err := strconv.Atoi(strings.TrimPrefix(name, "heading ")); err == nil && l >= 1 {
				d.heading[id] = min(l, 6)
			}
		}
		if ppr := s.child(nsW, "pPr"); ppr != nil {
			if o := ppr.child(nsW, "outlineLvl"); o != nil && d.heading[id] == 0 {
				if l, err := strconv.Atoi(o.attr(nsW, "val")); err == nil && l >= 0 && l < 9 {
					d.heading[id] = min(l+1, 6)
				}
			}
			if ref, ok := numPr(ppr); ok {
				d.styleNum[id] = ref
			}
		}
	}
}

func (d *docx) readNumbering(root *node) {
	n := root.find(nsW, "numbering")
	if n == nil {
		return
	}
	abstract := map[string]map[int]bool{} // abstractNumId → level → ordered
	for _, a := range n.Kids {
		if !a.is(nsW, "abstractNum") {
			continue
		}
		levels := map[int]bool{}
		for _, l := range a.Kids {
			if !l.is(nsW, "lvl") {
				continue
			}
			lvl, _ := strconv.Atoi(l.attr(nsW, "ilvl"))
			f := l.child(nsW, "numFmt")
			levels[lvl] = f != nil && f.attr(nsW, "val") != "bullet" && f.attr(nsW, "val") != "none"
		}
		abstract[a.attr(nsW, "abstractNumId")] = levels
	}
	for _, num := range n.Kids {
		if !num.is(nsW, "num") {
			continue
		}
		if a := num.child(nsW, "abstractNumId"); a != nil {
			for lvl, ord := range abstract[a.attr(nsW, "val")] {
				d.ordered[num.attr(nsW, "numId")+"/"+strconv.Itoa(lvl)] = ord
			}
		}
	}
}

// numPr is a paragraph's list: numId and level.
func numPr(ppr *node) (numRef, bool) {
	np := ppr.child(nsW, "numPr")
	if np == nil {
		return numRef{}, false
	}
	ref := numRef{}
	if id := np.child(nsW, "numId"); id != nil {
		ref.numID = id.attr(nsW, "val")
	}
	if l := np.child(nsW, "ilvl"); l != nil {
		ref.level, _ = strconv.Atoi(l.attr(nsW, "val"))
	}
	return ref, ref.numID != "" && ref.numID != "0" // numId 0: no list
}

// blocks writes the paragraphs and tables of a body, a cell or a content
// control, grouping list paragraphs into lists.
func (d *docx) blocks(n *node, depth int) {
	var open []list
	for _, k := range n.Kids {
		switch {
		case k.is(nsW, "p"):
			style, level := "", 0
			ppr := k.child(nsW, "pPr")
			ref, isList := numRef{}, false
			if ppr != nil {
				if s := ppr.child(nsW, "pStyle"); s != nil {
					style = s.attr(nsW, "val")
				}
				ref, isList = numPr(ppr)
				if !isList {
					ref, isList = d.styleNum[style]
				}
			}
			level = d.heading[style]
			if isList && level == 0 {
				tag := "ul"
				if d.ordered[ref.numID+"/"+strconv.Itoa(ref.level)] {
					tag = "ol"
				}
				d.w.lists(&open, min(ref.level, maxDepth), tag)
				d.inline(k, format{})
				continue
			}
			d.w.lists(&open, -1, "")
			tag := "p"
			if level > 0 {
				tag = "h" + strconv.Itoa(level)
			}
			if !hasText(k) {
				if hasDrawing(k) {
					d.inline(k, format{})
				}
				continue // empty paragraphs space a Word page; not here
			}
			d.w.raw("<" + tag + ">")
			d.inline(k, format{})
			d.w.raw("</" + tag + ">\n")
		case k.is(nsW, "tbl"):
			d.w.lists(&open, -1, "")
			if depth < maxDepth {
				d.table(k, depth+1)
			}
		case k.is(nsW, "sdt"):
			d.w.lists(&open, -1, "")
			if c := k.child(nsW, "sdtContent"); c != nil && depth < maxDepth {
				d.blocks(c, depth+1)
			}
		}
	}
	d.w.lists(&open, -1, "")
}

func (d *docx) table(t *node, depth int) {
	d.w.raw("<table>\n")
	for _, tr := range t.Kids {
		if !tr.is(nsW, "tr") {
			continue
		}
		d.w.raw("<tr>")
		for _, tc := range tr.Kids {
			if !tc.is(nsW, "tc") {
				continue
			}
			span := 1
			if pr := tc.child(nsW, "tcPr"); pr != nil {
				if g := pr.child(nsW, "gridSpan"); g != nil {
					if v, err := strconv.Atoi(g.attr(nsW, "val")); err == nil && v > 1 && v < 64 {
						span = v
					}
				}
			}
			if span > 1 {
				d.w.raw(`<td colspan="` + strconv.Itoa(span) + `">`)
			} else {
				d.w.raw("<td>")
			}
			d.blocks(tc, depth)
			d.w.raw("</td>")
		}
		d.w.raw("</tr>\n")
	}
	d.w.raw("</table>\n")
}

// inline writes a paragraph's runs, links and drawings.
func (d *docx) inline(n *node, f format) {
	for _, k := range n.Kids {
		switch {
		case k.is(nsW, "r"):
			d.run(k)
		case k.is(nsW, "hyperlink"):
			r, ok := d.rels[k.attr(nsR, "id")]
			if ok && r.external {
				d.w.raw(`<a href="` + attrEscape(r.target) + `">`)
				d.inline(k, f)
				d.w.raw("</a>")
			} else {
				d.inline(k, f)
			}
		case k.is(nsW, "ins"), k.is(nsW, "smartTag"), k.is(nsW, "fldSimple"), k.is(nsW, "customXml"):
			d.inline(k, f)
		case k.is(nsW, "sdt"):
			if c := k.child(nsW, "sdtContent"); c != nil {
				d.inline(c, f)
			}
		}
	}
}

// run writes one run: its text, tabs, breaks and drawings, formatted.
func (d *docx) run(r *node) {
	f := format{}
	if pr := r.child(nsW, "rPr"); pr != nil {
		f.bold = on(pr.child(nsW, "b"))
		f.italic = on(pr.child(nsW, "i"))
		if u := pr.child(nsW, "u"); u != nil && u.attr(nsW, "val") != "none" {
			f.underline = true
		}
		f.strike = on(pr.child(nsW, "strike")) || on(pr.child(nsW, "dstrike"))
		if v := pr.child(nsW, "vertAlign"); v != nil {
			f.sup = v.attr(nsW, "val") == "superscript"
			f.sub = v.attr(nsW, "val") == "subscript"
		}
	}
	for _, k := range r.Kids {
		switch {
		case k.is(nsW, "t"):
			d.w.text(textOf(k), f)
		case k.is(nsW, "tab"):
			d.w.text("\t", format{})
		case k.is(nsW, "br"), k.is(nsW, "cr"):
			if k.attr(nsW, "type") != "page" {
				d.w.raw("<br>")
			}
		case k.is(nsW, "noBreakHyphen"):
			d.w.text("-", f)
		case k.is(nsW, "drawing"):
			d.drawing(k)
		case k.is(nsMC, "AlternateContent"):
			if c := k.child(nsMC, "Choice"); c != nil {
				for _, dr := range c.Kids {
					if dr.is(nsW, "drawing") {
						d.drawing(dr)
					}
				}
			}
		case k.is(nsW, "pict"):
			if im := k.find(nsV, "imagedata"); im != nil {
				if rl, ok := d.rels[im.attr(nsR, "id")]; ok && !rl.external {
					d.w.image(rl.target, "")
				}
			}
		}
	}
}

func (d *docx) drawing(n *node) {
	blip := n.find(nsA, "blip")
	if blip == nil {
		return
	}
	alt := ""
	if p := n.find(nsWP, "docPr"); p != nil {
		alt = p.attr("", "descr")
	}
	if r, ok := d.rels[blip.attr(nsR, "embed")]; ok && !r.external {
		d.w.image(r.target, alt)
	}
}

// on reads a toggle property such as <w:b/> or <w:b w:val="false"/>.
func on(n *node) bool {
	if n == nil {
		return false
	}
	switch n.attr(nsW, "val") {
	case "0", "false", "off", "none":
		return false
	}
	return true
}

func textOf(n *node) string {
	var b strings.Builder
	for _, k := range n.Kids {
		b.WriteString(k.Text)
	}
	return b.String()
}

func hasText(p *node) bool {
	if p.is(nsW, "t") && strings.TrimSpace(textOf(p)) != "" {
		return true
	}
	for _, k := range p.Kids {
		if hasText(k) {
			return true
		}
	}
	return false
}

func hasDrawing(p *node) bool {
	return p.find(nsW, "drawing") != nil || p.find(nsW, "pict") != nil
}

func attrEscape(s string) string { return html.EscapeString(s) }
