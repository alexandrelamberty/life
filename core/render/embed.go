package render

import (
	"bytes"
	"fmt"
	"mime"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"life/core/model"
)

// Shortcodes embed an attachment in a body (decision 0037), Hugo style, one
// per line:
//
//	{{< attachment 01JD8K2Q7XG4M9T3V5W8Y0ZB1C >}}       viewer from the file's type
//	{{< audio 01JD8K2Q7XG4M9T3V5W8Y0ZB1C start=1:30 >}}  or named
//	{{< sheet attachment:01JD… sheet="Budget 2026" rows=200 >}}
//
// Go renders a placeholder, <div class="life-embed" data-kind=… data-id=…
// data-mime=… data-args=…>, around a plain link to the file; the app
// mounts the viewer registered for the kind into it. A new kind of media is
// a new entry in Kinds and a viewer in the app; parser and sanitiser stay.

// Kinds are the viewers a shortcode can name. "attachment" picks one from
// the file's media type (KindOf).
var Kinds = []string{"image", "audio", "video", "pdf", "sheet", "text", "model", "doc", "render"}

// aliases are other names for a kind: {{< stl … >}} is {{< model … >}}.
var aliases = map[string]string{"stl": "model"}

// KindFile is the kind of a file no viewer shows: the placeholder is a link.
const KindFile = "file"

// KindOf is the viewer for a media type ("image/png", "audio/mpeg; …"), or
// KindFile.
func KindOf(mediaType string) string {
	mt, _, err := mime.ParseMediaType(mediaType)
	if err != nil {
		return KindFile
	}
	switch {
	case mt == "image/svg+xml":
		return "render" // as an <img> from a data: URL, never inline (decision 0058)
	case strings.HasPrefix(mt, "image/"):
		return "image"
	case strings.HasPrefix(mt, "audio/"):
		return "audio"
	case strings.HasPrefix(mt, "video/"):
		return "video"
	case mt == "application/pdf":
		return "pdf"
	case mt == "text/csv", mt == "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		mt == "application/vnd.oasis.opendocument.spreadsheet", mt == "application/vnd.ms-excel":
		return "sheet"
	case mt == "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		mt == "application/vnd.oasis.opendocument.text":
		return "doc" // decision 0057
	case mt == "text/html":
		return "render" // sanitised (decision 0058)
	case strings.HasPrefix(mt, "text/"), mt == "application/json", mt == "application/xml", mt == "application/yaml",
		mt == "application/toml", mt == "application/x-yaml":
		return "text"
	case mt == "model/stl", mt == "model/x.stl-binary", mt == "model/x.stl-ascii", mt == "application/sla",
		mt == "application/vnd.ms-pki.stl":
		return "model"
	}
	return KindFile
}

// sheetExt are the extensions of the sheets core/sheet reads.
var sheetExt = map[string]bool{".csv": true, ".xlsx": true, ".ods": true, ".xls": true}

// KindOfFile is KindOf, but a file stored with a generic type is known by
// its extension: an STL attached before Life knew the extension is
// application/octet-stream, and an ASCII one may be text/plain.
func KindOfFile(mediaType, filename string) string {
	mt, _, _ := mime.ParseMediaType(mediaType)
	generic := mt == "" || mt == "application/octet-stream" || mt == "text/plain" // an ASCII STL sniffs as text
	if generic && strings.EqualFold(path.Ext(filename), ".stl") {
		return "model"
	}
	if generic && sheetExt[strings.ToLower(path.Ext(filename))] {
		return "sheet" // an XLS or other sheet attached before Life knew the extension
	}
	if generic && RenderFileKind("", filename) != "" && RenderFileKind("", filename) != "markdown" {
		return "render" // HTML or SVG attached before Life knew them (decision 0058)
	}
	return KindOf(mediaType)
}

// Embed is a shortcode: an attachment and the viewer that shows it.
type Embed struct {
	ast.BaseBlock
	Name     string     // as written: "attachment", "audio", …
	ID       string     // the attachment; "" when the shortcode names none
	Args     url.Values // key=value and bare flags (value "")
	Viewer   string     // the kind of viewer; "" for an unknown name
	Filename string     // from Options.AttachmentInfo
	MIME     string
	Size     int64
	Href     string // the file's URL (Options.Attachment)
	Missing  bool   // no such attachment (deleted, or not synced yet)
}

var KindEmbed = ast.NewNodeKind("Embed")

func (n *Embed) Kind() ast.NodeKind { return KindEmbed }

func (n *Embed) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Name": n.Name, "ID": n.ID, "Viewer": n.Viewer}, nil)
}

// shortcodeLine is a whole line holding one shortcode (up to three spaces
// of indent, as other blocks allow).
var shortcodeLine = regexp.MustCompile(`^ {0,3}\{\{<\s*([a-z][a-z0-9-]*)((?:\s+[^\n]*?)?)\s*>\}\}[ \t]*\r?\n?$`)

type embedParser struct{}

func (embedParser) Trigger() []byte { return []byte{'{'} }

func (embedParser) Open(_ ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, seg := reader.PeekLine()
	m := shortcodeLine.FindSubmatch(line)
	if m == nil {
		return nil, parser.NoChildren
	}
	n := &Embed{Name: string(m[1]), Args: url.Values{}}
	args, ok := splitArgs(string(m[2]))
	if !ok {
		return nil, parser.NoChildren // an unclosed quote: not a shortcode, stays text
	}
	for _, a := range args {
		if k, v, isKV := strings.Cut(a, "="); isKV && validKey(k) {
			n.Args.Add(k, v)
		} else if n.ID == "" && !isKV {
			n.ID = strings.TrimPrefix(a, AttachmentScheme)
		} else {
			n.Args.Add(a, "")
		}
	}
	if !model.IsID(n.ID) {
		n.ID = ""
	}
	o := optionsOf(pc)
	if n.ID != "" {
		n.Href = attachmentURL(o, n.ID)
		n.Missing = true
		if o.AttachmentInfo != nil {
			if m, ok := o.AttachmentInfo(n.ID); ok {
				n.Filename, n.MIME, n.Size, n.Missing = m.Filename, m.MIME, m.Size, false
			}
		}
	}
	switch {
	case n.Name == "attachment":
		n.Viewer = KindOfFile(n.MIME, n.Filename)
	case aliases[n.Name] != "":
		n.Viewer = aliases[n.Name]
	case known(n.Name):
		n.Viewer = n.Name
	}
	// Up to the line end, as goldmark's one-line blocks do: the next line
	// starts a new block.
	reader.Advance(seg.Len() - len(line) + len(bytes.TrimRight(line, "\r\n")))
	return n, parser.NoChildren
}

func (embedParser) Continue(ast.Node, text.Reader, parser.Context) parser.State { return parser.Close }
func (embedParser) Close(ast.Node, text.Reader, parser.Context)                 {}
func (embedParser) CanInterruptParagraph() bool                                 { return true }
func (embedParser) CanAcceptIndentedLine() bool                                 { return false }

func known(name string) bool {
	for _, k := range Kinds {
		if k == name {
			return true
		}
	}
	return false
}

func validKey(k string) bool {
	return k != "" && strings.IndexFunc(k, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	}) < 0
}

// splitArgs splits on spaces outside double quotes; inside them \" and \\
// are escapes. false: a quote is not closed.
func splitArgs(s string) ([]string, bool) {
	var out []string
	var cur strings.Builder
	in, has := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case in && c == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\'):
			i++
			cur.WriteByte(s[i])
		case c == '"':
			in, has = !in, true
		case !in && (c == ' ' || c == '\t'):
			if has || cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteByte(c)
		}
	}
	if in {
		return nil, false
	}
	if has || cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out, true
}

type embedRenderer struct{}

func (embedRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindEmbed, func(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		n := node.(*Embed)
		esc := func(s string) string { return string(util.EscapeHTML([]byte(s))) }
		switch {
		case n.Viewer == "":
			fmt.Fprintf(w, "<p class=\"life-embed-error\">Unknown shortcode “%s”</p>\n", esc(n.Name))
			return ast.WalkSkipChildren, nil
		case n.ID == "":
			fmt.Fprintf(w, "<p class=\"life-embed-error\">The shortcode “%s” names no attachment</p>\n", esc(n.Name))
			return ast.WalkSkipChildren, nil
		case n.Missing:
			fmt.Fprintf(w, "<p class=\"life-embed-error\">Missing attachment %s</p>\n", esc(n.ID))
			return ast.WalkSkipChildren, nil
		}
		var b bytes.Buffer
		fmt.Fprintf(&b, `<div class="life-embed" data-kind="%s" data-id="%s"`, esc(n.Viewer), esc(n.ID))
		if mt, _, err := mime.ParseMediaType(n.MIME); err == nil {
			fmt.Fprintf(&b, ` data-mime="%s"`, esc(mt))
		}
		if len(n.Args) > 0 {
			fmt.Fprintf(&b, ` data-args="%s"`, esc(n.Args.Encode()))
		}
		fmt.Fprintf(&b, ` data-size="%d"`, n.Size)
		name := n.Filename
		if name == "" {
			name = n.ID
		}
		fmt.Fprintf(&b, `><a href="%s"%s>%s</a></div>`+"\n", esc(n.Href), fileAttrs(n.MIME, n.Size, false), esc(name))
		w.Write(b.Bytes())
		return ast.WalkSkipChildren, nil
	})
}

// SplitArgs splits a shortcode's arguments as the parser does: on spaces
// outside double quotes, with \" and \\ escapes inside. false: a quote is
// not closed.
func SplitArgs(s string) ([]string, bool) { return splitArgs(s) }
