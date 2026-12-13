// Package office reads word-processing documents, DOCX (Word) and ODT
// (LibreOffice Writer), into simple HTML for the app's document viewer and
// the website (decision 0057): headings, paragraphs, bold, italic,
// underline, strike-through, super- and subscript, links, lists, tables
// and images. Layout, fonts, colours, headers, footers, footnotes, comments
// and tracked deletions are left out. The HTML is not sanitised here:
// callers pass it through render.SanitizeDocument.
package office

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"path"
	"strings"

	"life/core/sheet"
)

// Media types of the documents this package reads.
const (
	DOCX = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	ODT  = "application/vnd.oasis.opendocument.text"
)

// ErrNotDocument is returned for a media type this package does not read.
var ErrNotDocument = errors.New("not a document this app can show (DOCX or ODT)")

// Limits keep a large document readable and the answer small.
const (
	maxXML       = 64 << 20 // an unpacked XML part
	maxHTML      = 4 << 20  // the HTML written; the rest is cut
	maxImage     = 4 << 20  // one image
	maxImages    = 12 << 20 // all images
	maxDepth     = 64       // nested lists and tables
	imageLeftOut = `<p class="life-doc-note">(an image is left out)</p>`
)

// Document is a document as HTML.
type Document struct {
	HTML string `json:"html"`
	// Cut: the document is longer than was written.
	Cut bool `json:"cut"`
	// Words is the number of words of its text.
	Words int `json:"words"`
}

// Read reads a document of mediaType; a generic type is known by the file
// name's extension.
func Read(data []byte, mediaType, filename string) (*Document, error) {
	mt, _, _ := mime.ParseMediaType(mediaType)
	switch {
	case mt == DOCX || (generic(mt) && strings.EqualFold(path.Ext(filename), ".docx")):
		return readDOCX(data)
	case mt == ODT || (generic(mt) && strings.EqualFold(path.Ext(filename), ".odt")):
		return readODT(data)
	}
	return nil, ErrNotDocument
}

func generic(mt string) bool {
	return mt == "" || mt == "application/octet-stream" || mt == "application/zip"
}

// node is an element of an XML part, or (Name empty) a run of text.
type node struct {
	Name xml.Name
	Attr []xml.Attr
	Kids []*node
	Text string
}

func (n *node) is(space, local string) bool { return n.Name.Space == space && n.Name.Local == local }

func (n *node) attr(space, local string) string {
	for _, a := range n.Attr {
		if a.Name.Space == space && a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// child is the first child named so, or nil.
func (n *node) child(space, local string) *node {
	for _, k := range n.Kids {
		if k.is(space, local) {
			return k
		}
	}
	return nil
}

// find is the first element named so under n, depth first, or nil.
func (n *node) find(space, local string) *node {
	for _, k := range n.Kids {
		if k.is(space, local) {
			return k
		}
		if f := k.find(space, local); f != nil {
			return f
		}
	}
	return nil
}

// parseXML reads a whole XML part into a tree.
func parseXML(b []byte) (*node, error) {
	d := xml.NewDecoder(bytes.NewReader(b))
	root := &node{}
	stack := []*node{root}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		top := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{Name: t.Name, Attr: t.Attr}
			top.Kids = append(top.Kids, n)
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			top.Kids = append(top.Kids, &node{Text: string(t)})
		}
	}
	if len(root.Kids) == 0 {
		return nil, errors.New("empty XML")
	}
	return root, nil
}

// part reads and parses one XML part of a zip package; a missing optional
// part is nil, nil.
func part(data []byte, name string, optional bool) (*node, error) {
	b, err := sheet.ZipPart(data, name, maxXML)
	if err != nil {
		if optional && strings.HasPrefix(err.Error(), "no ") {
			return nil, nil
		}
		return nil, err
	}
	n, err := parseXML(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return n, nil
}

// format is how a run of text looks.
type format struct {
	bold, italic, underline, strike, sup, sub bool
}

// writer builds the HTML, cutting it at maxHTML.
type writer struct {
	b      strings.Builder
	cut    bool
	words  int
	images int // bytes of images written
	data   []byte
}

func (w *writer) raw(s string) {
	if w.cut {
		return
	}
	if w.b.Len()+len(s) > maxHTML {
		w.cut = true
		return
	}
	w.b.WriteString(s)
}

// text writes s escaped in format f, and counts its words.
func (w *writer) text(s string, f format) {
	if s == "" {
		return
	}
	w.words += len(strings.Fields(s))
	open, close := "", ""
	for _, t := range []struct {
		on  bool
		tag string
	}{{f.bold, "strong"}, {f.italic, "em"}, {f.underline, "u"}, {f.strike, "s"}, {f.sup, "sup"}, {f.sub, "sub"}} {
		if t.on {
			open += "<" + t.tag + ">"
			close = "</" + t.tag + ">" + close
		}
	}
	w.raw(open + html.EscapeString(s) + close)
}

// image writes an image of the package (its path in the zip) as a data:
// URL: PNG, JPEG, GIF, WebP and BMP only (Word's EMF and WMF drawings are
// left out), each and all of them bounded.
func (w *writer) image(name, alt string) {
	types := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
		".webp": "image/webp", ".bmp": "image/bmp"}
	mt := types[strings.ToLower(path.Ext(name))]
	if mt == "" {
		w.raw(imageLeftOut)
		return
	}
	b, err := sheet.ZipPart(w.data, name, maxImage)
	if err != nil || w.images+len(b) > maxImages {
		w.raw(imageLeftOut)
		return
	}
	w.images += len(b)
	w.raw(`<img src="data:` + mt + `;base64,` + base64.StdEncoding.EncodeToString(b) + `" alt="` + html.EscapeString(alt) + `">`)
}

// list is an open list while writing: its tag and level.
type list struct {
	tag   string
	level int
}

// lists writes the list tags needed to put an item at level (0 = top) of a
// list with tag (ul or ol), or (level -1) closes them all.
func (w *writer) lists(open *[]list, level int, tag string) {
	for len(*open) > 0 {
		top := (*open)[len(*open)-1]
		if top.level < level || (top.level == level && top.tag == tag) {
			break
		}
		w.raw("</li></" + top.tag + ">\n")
		*open = (*open)[:len(*open)-1]
	}
	if level < 0 {
		return
	}
	if len(*open) > 0 && (*open)[len(*open)-1].level == level {
		w.raw("</li>\n<li>")
		return
	}
	for len(*open) == 0 || (*open)[len(*open)-1].level < level {
		l := 0
		if len(*open) > 0 {
			l = (*open)[len(*open)-1].level + 1
		}
		if l > maxDepth {
			break
		}
		w.raw("<" + tag + ">\n<li>")
		*open = append(*open, list{tag: tag, level: l})
	}
}

func (w *writer) doc() *Document {
	return &Document{HTML: w.b.String(), Cut: w.cut, Words: w.words}
}
