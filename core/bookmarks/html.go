package bookmarks

import (
	"bufio"
	"fmt"
	"html"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"
)

// ReadHTML reads a Netscape bookmark file, the HTML every browser exports
// and imports. Folders are <H3> followed by a <DL>; a top-level folder
// marked PERSONAL_TOOLBAR_FOLDER is the toolbar, UNFILED_BOOKMARKS_FOLDER
// Other. A file that marks either is a browser's export, so everything else
// at its top level is the menu (Firefox writes its Bookmarks Menu there); a
// file that marks neither keeps its own folders, without a root.
func ReadHTML(r io.Reader) ([]Bookmark, error) {
	z := xhtml.NewTokenizer(bufio.NewReader(r))
	type level struct {
		name    string
		special bool // a root found by its mark
		open    bool // its <DL> was seen
	}
	var (
		stack   []level // the open folders, the document's own <DL> first (no name)
		pending *level  // an <H3> waiting for its <DL>
		out     []Bookmark
		under   []bool // per bookmark: inside a marked root
		marked  bool
		lastA   = -1 // the bookmark a <DD> describes
		inDD    = -1 // the bookmark whose <DD> text is being read
		dd      strings.Builder
		sawDL   bool
	)
	// endDD stores the text of a <DD> once the next tag starts.
	endDD := func() {
		if inDD >= 0 {
			if d := strings.Join(strings.Fields(dd.String()), " "); d != "" {
				out[inDD].Description = d
			}
		}
		inDD = -1
		dd.Reset()
	}
	text := func(end string) string {
		var b strings.Builder
		for {
			tt := z.Next()
			switch tt {
			case xhtml.ErrorToken:
				return b.String()
			case xhtml.TextToken:
				b.Write(z.Text())
			case xhtml.EndTagToken, xhtml.StartTagToken, xhtml.SelfClosingTagToken:
				name, _ := z.TagName()
				if tt == xhtml.EndTagToken && string(name) == end {
					return strings.TrimSpace(b.String())
				}
			}
		}
	}
	folder := func() ([]string, bool) {
		var f []string
		special := false
		for i, l := range stack {
			if i == 0 {
				continue
			}
			if i == 1 && l.special {
				special = true
			}
			f = append(f, l.name)
		}
		return f, special
	}
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			if err := z.Err(); err != io.EOF {
				return nil, fmt.Errorf("bookmarks: read HTML: %w", err)
			}
			endDD()
			break
		}
		if tt == xhtml.TextToken {
			if inDD >= 0 {
				dd.Write(z.Text())
			}
			continue
		}
		endDD()
		name, hasAttr := z.TagName()
		attrs := map[string]string{}
		for hasAttr && (tt == xhtml.StartTagToken || tt == xhtml.SelfClosingTagToken) {
			var k, v []byte
			k, v, hasAttr = z.TagAttr()
			attrs[string(k)] = string(v)
		}
		switch {
		case tt == xhtml.StartTagToken && string(name) == "dl":
			sawDL = true
			if pending != nil {
				pending.open = true
				stack = append(stack, *pending)
				pending = nil
			} else {
				stack = append(stack, level{open: true})
			}
		case tt == xhtml.EndTagToken && string(name) == "dl":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case tt == xhtml.StartTagToken && string(name) == "h3":
			l := level{name: folderName(text("h3"))}
			if len(stack) == 1 {
				switch {
				case strings.EqualFold(attrs["personal_toolbar_folder"], "true"):
					l.name, l.special, marked = RootToolbar, true, true
				case strings.EqualFold(attrs["unfiled_bookmarks_folder"], "true"):
					l.name, l.special, marked = RootOther, true, true
				}
			}
			pending, lastA = &l, -1
		case tt == xhtml.StartTagToken && string(name) == "a":
			href := strings.TrimSpace(attrs["href"])
			title := text("a")
			if skipped(href) {
				lastA = -1
				continue
			}
			f, special := folder()
			b := Bookmark{Title: title, URL: href, Folder: f, Added: unixAttr(attrs["add_date"]),
				Modified: unixAttr(attrs["last_modified"])}
			if b.Modified.IsZero() {
				b.Modified = b.Added
			}
			for _, t := range strings.Split(attrs["tags"], ",") {
				if t = strings.TrimSpace(t); t != "" {
					b.Tags = append(b.Tags, t)
				}
			}
			out, under = append(out, b), append(under, special)
			lastA = len(out) - 1
		case tt == xhtml.StartTagToken && string(name) == "dd":
			inDD, lastA = lastA, -1 // a folder's <DD> (lastA -1) is read and dropped
		}
	}
	if !sawDL && len(out) == 0 {
		return nil, fmt.Errorf("bookmarks: not a bookmark file (no <DL> and no links)")
	}
	if marked {
		for i := range out {
			if !under[i] {
				out[i].Folder = append([]string{RootMenu}, out[i].Folder...)
			}
		}
	}
	return out, nil
}

func unixAttr(s string) time.Time {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	if n > 1e14 { // some exporters write microseconds
		return time.UnixMicro(n).UTC()
	}
	return time.Unix(n, 0).UTC()
}

// WriteHTML writes bookmarks as a Netscape bookmark file that browsers
// import, the way ReadHTML reads it back: the Menu's contents at the top
// level, Toolbar and Other as marked folders, Mobile and folders without a
// root as top-level folders. Folders come in the order their first bookmark
// does.
func WriteHTML(w io.Writer, bms []Bookmark) error {
	type node struct {
		name    string
		mark    string
		folders []*node
		links   []Bookmark
		order   []any // *node or int (index into links), in first-seen order
		byName  map[string]*node
	}
	newNode := func(name string) *node { return &node{name: name, byName: map[string]*node{}} }
	top := newNode("")
	child := func(n *node, name string) *node {
		if c := n.byName[name]; c != nil {
			return c
		}
		c := newNode(name)
		n.byName[name], n.folders = c, append(n.folders, c)
		n.order = append(n.order, c)
		return c
	}
	for _, b := range bms {
		f := b.Folder
		n := top
		if len(f) > 0 && f[0] == RootMenu {
			f = f[1:]
		} else if len(f) > 0 && (f[0] == RootToolbar || f[0] == RootOther) {
			n = child(top, f[0])
			if f[0] == RootToolbar {
				n.mark = ` PERSONAL_TOOLBAR_FOLDER="true"`
			} else {
				n.mark = ` UNFILED_BOOKMARKS_FOLDER="true"`
			}
			f = f[1:]
		}
		for _, l := range f {
			n = child(n, l)
		}
		n.links = append(n.links, b)
		n.order = append(n.order, len(n.links)-1)
	}
	// The marked roots go first, as browsers write them.
	slices.SortStableFunc(top.order, func(a, b any) int {
		rank := func(x any) int {
			if n, ok := x.(*node); ok && n.mark != "" {
				return 0
			}
			return 1
		}
		return rank(a) - rank(b)
	})
	bw := bufio.NewWriter(w)
	fmt.Fprint(bw, "<!DOCTYPE NETSCAPE-Bookmark-file-1>\n<!-- This is an automatically generated file.\n     It will be read and overwritten.\n     DO NOT EDIT! -->\n"+
		"<META HTTP-EQUIV=\"Content-Type\" CONTENT=\"text/html; charset=UTF-8\">\n<TITLE>Bookmarks</TITLE>\n<H1>Bookmarks</H1>\n")
	var write func(n *node, indent string)
	write = func(n *node, indent string) {
		fmt.Fprintf(bw, "%s<DL><p>\n", indent)
		for _, x := range n.order {
			switch x := x.(type) {
			case *node:
				fmt.Fprintf(bw, "%s    <DT><H3%s>%s</H3>\n", indent, x.mark, html.EscapeString(x.name))
				write(x, indent+"    ")
			case int:
				b := n.links[x]
				fmt.Fprintf(bw, "%s    <DT><A HREF=\"%s\"", indent, html.EscapeString(b.URL))
				if !b.Added.IsZero() {
					fmt.Fprintf(bw, " ADD_DATE=\"%d\"", b.Added.Unix())
				}
				if !b.Modified.IsZero() {
					fmt.Fprintf(bw, " LAST_MODIFIED=\"%d\"", b.Modified.Unix())
				}
				if len(b.Tags) > 0 {
					fmt.Fprintf(bw, " TAGS=\"%s\"", html.EscapeString(strings.Join(b.Tags, ",")))
				}
				fmt.Fprintf(bw, ">%s</A>\n", html.EscapeString(b.Title))
				if d := strings.Join(strings.Fields(b.Description), " "); d != "" {
					fmt.Fprintf(bw, "%s    <DD>%s\n", indent, html.EscapeString(d))
				}
			}
		}
		fmt.Fprintf(bw, "%s</DL><p>\n", indent)
	}
	write(top, "")
	return bw.Flush()
}
