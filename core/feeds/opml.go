package feeds

import (
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/html/charset"
)

// Outline is one feed of an OPML file (decision 0116).
type Outline struct {
	Title       string   `json:"title"`
	URL         string   `json:"url"`            // xmlUrl
	Site        string   `json:"site,omitempty"` // htmlUrl
	Description string   `json:"description,omitempty"`
	Folder      []string `json:"folder,omitempty"` // the folders it is in, outermost first
}

type opmlDoc struct {
	XMLName xml.Name   `xml:"opml"`
	Version string     `xml:"version,attr"`
	Title   string     `xml:"head>title"`
	Created string     `xml:"head>dateCreated,omitempty"`
	Body    []opmlNode `xml:"body>outline"`
}

type opmlNode struct {
	Attrs    []xml.Attr `xml:",any,attr"`
	Children []opmlNode `xml:"outline"`
}

func (n opmlNode) attr(name string) string {
	for _, a := range n.Attrs {
		if strings.EqualFold(a.Name.Local, name) {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}

// ReadOPML reads the feeds of an OPML file: every outline with an xmlUrl,
// in the folders (outlines without one) it is in. An outline's category
// attribute ("/Dev/Go") gives the folder of a feed that is in none.
func ReadOPML(r io.Reader) ([]Outline, error) {
	var doc opmlDoc
	d := xml.NewDecoder(r)
	d.Strict = false
	d.CharsetReader = charsetReader
	if err := d.Decode(&doc); err != nil {
		return nil, fmt.Errorf("feeds: not an OPML file: %w", err)
	}
	var out []Outline
	var walk func(ns []opmlNode, folder []string)
	walk = func(ns []opmlNode, folder []string) {
		for _, n := range ns {
			title := clean(n.attr("title"))
			if title == "" {
				title = clean(n.attr("text"))
			}
			if u := n.attr("xmlUrl"); u != "" {
				o := Outline{Title: title, URL: u, Site: n.attr("htmlUrl"), Description: clean(n.attr("description")),
					Folder: append([]string(nil), folder...)}
				if len(o.Folder) == 0 {
					o.Folder = categoryFolder(n.attr("category"))
				}
				out = append(out, o)
			}
			if len(n.Children) > 0 {
				sub := folder
				if n.attr("xmlUrl") == "" && title != "" {
					sub = append(append([]string(nil), folder...), title)
				}
				walk(n.Children, sub)
			}
		}
	}
	walk(doc.Body, nil)
	return out, nil
}

// categoryFolder is the first of an OPML category attribute's
// comma-separated paths as folders; tags (no slash) are not folders.
func categoryFolder(cat string) []string {
	first := strings.TrimSpace(strings.Split(cat, ",")[0])
	if !strings.HasPrefix(first, "/") {
		return nil
	}
	var out []string
	for _, l := range strings.Split(first, "/") {
		if l = clean(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// WriteOPML writes feeds as an OPML 2.0 file titled title, each folder an
// outline holding its feeds and folders, in the order given.
func WriteOPML(w io.Writer, title string, feeds []Outline, now time.Time) error {
	type node struct {
		Text, Title, Type, XMLURL, HTMLURL, Desc string
		Children                                 []*node
	}
	root := &node{}
	folders := map[string]*node{}
	folderOf := func(path []string) *node {
		parent, key := root, ""
		for _, l := range path {
			key += "\x00" + l
			n, ok := folders[key]
			if !ok {
				n = &node{Text: l, Title: l}
				folders[key] = n
				parent.Children = append(parent.Children, n)
			}
			parent = n
		}
		return parent
	}
	for _, f := range feeds {
		t := f.Title
		if t == "" {
			t = f.URL
		}
		p := folderOf(f.Folder)
		p.Children = append(p.Children, &node{Text: t, Title: t, Type: "rss", XMLURL: f.URL, HTMLURL: f.Site, Desc: f.Description})
	}
	var write func(e *xml.Encoder, n *node) error
	write = func(e *xml.Encoder, n *node) error {
		start := xml.StartElement{Name: xml.Name{Local: "outline"}}
		add := func(k, v string) {
			if v != "" {
				start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: k}, Value: v})
			}
		}
		add("text", n.Text)
		add("title", n.Title)
		add("type", n.Type)
		add("xmlUrl", n.XMLURL)
		add("htmlUrl", n.HTMLURL)
		add("description", n.Desc)
		if err := e.EncodeToken(start); err != nil {
			return err
		}
		for _, c := range n.Children {
			if err := write(e, c); err != nil {
				return err
			}
		}
		return e.EncodeToken(start.End())
	}
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	e := xml.NewEncoder(w)
	e.Indent("", "  ")
	opml := xml.StartElement{Name: xml.Name{Local: "opml"}, Attr: []xml.Attr{{Name: xml.Name{Local: "version"}, Value: "2.0"}}}
	toks := []xml.Token{opml, xml.StartElement{Name: xml.Name{Local: "head"}},
		xml.StartElement{Name: xml.Name{Local: "title"}}, xml.CharData(title), xml.EndElement{Name: xml.Name{Local: "title"}},
		xml.StartElement{Name: xml.Name{Local: "dateCreated"}}, xml.CharData(now.UTC().Format(time.RFC1123Z)), xml.EndElement{Name: xml.Name{Local: "dateCreated"}},
		xml.EndElement{Name: xml.Name{Local: "head"}}, xml.StartElement{Name: xml.Name{Local: "body"}}}
	for _, t := range toks {
		if err := e.EncodeToken(t); err != nil {
			return err
		}
	}
	for _, c := range root.Children {
		if err := write(e, c); err != nil {
			return err
		}
	}
	for _, t := range []xml.Token{xml.EndElement{Name: xml.Name{Local: "body"}}, opml.End()} {
		if err := e.EncodeToken(t); err != nil {
			return err
		}
	}
	if err := e.Flush(); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}

// SortOutlines orders feeds by folder, then title, as an export lists them.
func SortOutlines(fs []Outline) {
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := strings.Join(fs[i].Folder, "\x00"), strings.Join(fs[j].Folder, "\x00")
		if a != b {
			return strings.ToLower(a) < strings.ToLower(b)
		}
		return strings.ToLower(fs[i].Title) < strings.ToLower(fs[j].Title)
	})
}

// charsetReader decodes an OPML file in another encoding than UTF-8.
func charsetReader(label string, r io.Reader) (io.Reader, error) {
	return charset.NewReaderLabel(label, r)
}
