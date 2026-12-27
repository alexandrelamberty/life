package site

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"life/core/model"
)

const (
	idA   = "01JD8K2Q7XG4M9T3V5W8Y0ZB1A" // the page
	idB   = "01JD8K2Q7XG4M9T3V5W8Y0ZB1B" // published, same section
	idC   = "01JD8K2Q7XG4M9T3V5W8Y0ZB1C" // published, other section
	idP   = "01JD8K2Q7XG4M9T3V5W8Y0ZB1D" // not published
	attI  = "01JD8K2Q7XG4M9T3V5W8Y0ZBA1" // image
	attV  = "01JD8K2Q7XG4M9T3V5W8Y0ZBA2" // video
	attM  = "01JD8K2Q7XG4M9T3V5W8Y0ZBA3" // markdown file
	attI2 = "01JD8K2Q7XG4M9T3V5W8Y0ZBA4" // another image named like attI
	attD  = "01JD8K2Q7XG4M9T3V5W8Y0ZBA5" // a DOCX document
	attH  = "01JD8K2Q7XG4M9T3V5W8Y0ZBA6" // an HTML page
	attX  = "01JD8K2Q7XG4M9T3V5W8Y0ZBA9" // no such attachment
)

func testLookup() Lookup {
	atts := map[string]*model.Attachment{
		attI:  {ID: attI, Filename: "Photo 1.png", MIME: "image/png", SHA256: "aa"},
		attV:  {ID: attV, Filename: "clip.mp4", MIME: "video/mp4", SHA256: "bb"},
		attM:  {ID: attM, Filename: "readme.md", MIME: "text/markdown", SHA256: "cc"},
		attI2: {ID: attI2, Filename: "Photo 1.png", MIME: "image/png", SHA256: "dd"},
		attH:  {ID: attH, Filename: "page.html", MIME: "text/html; charset=utf-8", SHA256: "ff"},
		attD:  {ID: attD, Filename: "Report.docx", MIME: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", SHA256: "ee"},
	}
	pages := map[string]Page{
		idB: {Item: &model.Item{ID: idB, Title: "Bee [x]"}, Section: "notes", Slug: "bee"},
		idC: {Item: &model.Item{ID: idC, Title: "Sea"}, Section: "ideas", Slug: "sea"},
	}
	return Lookup{
		Attachment: func(id string) (*model.Attachment, bool) { a, ok := atts[id]; return a, ok },
		Page:       func(id string) (Page, bool) { p, ok := pages[id]; return p, ok },
	}
}

func TestTransformBody(t *testing.T) {
	page := Page{Item: &model.Item{ID: idA}, Section: "notes", Slug: "a"}
	cases := []struct {
		name, in, want string
		files          []File
	}{
		{"plain text", "Hello *world*", "Hello *world*", nil},
		{"wikilink same section", "See [[" + idB + "]].", `See [Bee \[x\]](../bee/).`, nil},
		{"wikilink other section", "See [[" + idC + "|the sea]].", "See [the sea](../../ideas/sea/).", nil},
		{"wikilink unpublished with label", "See [[" + idP + "|this]].", "See this.", nil},
		{"wikilink unpublished hides title", "See [[" + idP + "]].", "See .", nil},
		{"dav ref left alone", "[[dav:calendars/home/x]]", "[[dav:calendars/home/x]]", nil},
		{"wikilink in code span", "`[[" + idB + "]]`", "`[[" + idB + "]]`", nil},
		{"wikilink in fence", "```\n[[" + idB + "]]\n```", "```\n[[" + idB + "]]\n```", nil},
		{"image", "![p](attachment:" + attI + ")", "![p](Photo-1.png)", []File{{Name: "Photo-1.png", SHA256: "aa"}}},
		{"same attachment twice", "![p](attachment:" + attI + ") [f](attachment:" + attI + ")",
			"![p](Photo-1.png) [f](Photo-1.png)", []File{{Name: "Photo-1.png", SHA256: "aa"}}},
		{"two files one name", "![a](attachment:" + attI + ")\n![b](attachment:" + attI2 + ")",
			"![a](Photo-1.png)\n![b](" + strings.ToLower(attI2) + "-Photo-1.png)",
			[]File{{Name: "Photo-1.png", SHA256: "aa"}, {Name: strings.ToLower(attI2) + "-Photo-1.png", SHA256: "dd"}}},
		{"content extension gets .txt", "[r](attachment:" + attM + ")", "[r](readme.md.txt)", []File{{Name: "readme.md.txt", SHA256: "cc"}}},
		{"missing attachment", "![x](attachment:" + attX + ")", "![x](#missing-attachment)", nil},
		{"shortcode by type", "{{< attachment " + attI + " caption=\"A `pic`\" width=50% >}}",
			"{{< image caption=`A pic` name=`Photo 1.png` src=`Photo-1.png` width=`50%` >}}", []File{{Name: "Photo-1.png", SHA256: "aa"}}},
		{"video with args", "  {{< video attachment:" + attV + " start=1:30 loop muted=false poster=" + attI + " width=url(x) >}}",
			"  {{< video loop=`true` name=`clip.mp4` poster=`Photo-1.png` src=`clip.mp4` start=`90` >}}",
			[]File{{Name: "clip.mp4", SHA256: "bb"}, {Name: "Photo-1.png", SHA256: "aa"}}},
		{"sheet gets its table", "{{< sheet " + attM + " rows=5 header=no sheet=\"Q1 2026\" >}}",
			"{{< sheet data=`readme.md.txt-Q1-2026.json` header=`false` name=`readme.md` rows=`5` sheet=`Q1 2026` src=`readme.md.txt` >}}",
			[]File{{Name: "readme.md.txt", SHA256: "cc"}, {Name: "readme.md.txt-Q1-2026.json", Sheet: &SheetSource{SHA256: "cc", MIME: "text/markdown", Filename: "readme.md", Sheet: "Q1 2026"}}}},
		{"text by type", "{{< attachment " + attM + " height=10rem lang=../x >}}",
			"{{< text height=`10rem` lang=`markdown` name=`readme.md` src=`readme.md.txt` >}}", []File{{Name: "readme.md.txt", SHA256: "cc"}}},
		{"model", "{{< stl " + attV + " color=#e0a040 view=Top wireframe >}}",
			"{{< model color=`#e0a040` name=`clip.mp4` src=`clip.mp4` view=`top` wireframe=`true` >}}", []File{{Name: "clip.mp4", SHA256: "bb"}}},
		{"shortcode missing attachment", "{{< audio " + attX + " >}}", "*(attachment not available)*", nil},
		{"shortcode without id", "{{< pdf >}}", "*(attachment not available)*", nil},
		{"document gets its HTML (decision 0057)", "{{< attachment " + attD + " height=20rem >}}",
			"{{< doc data=`Report.docx.json` height=`20rem` name=`Report.docx` src=`Report.docx` >}}",
			[]File{{Name: "Report.docx", SHA256: "ee"}, {Name: "Report.docx.json", Doc: &DocSource{SHA256: "ee", MIME: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", Filename: "Report.docx"}}}},
		// Render blocks and files (decision 0058).
		{"html render block", "```html render\n<b>x</b><script>y</script>\n```\nafter",
			"```html render\n<b>x</b><script>y</script>\n```\n\n{{< life-rendered >}}<b>x</b>{{< /life-rendered >}}\nafter", nil},
		{"markdown render block, shortcodes inside escaped", "~~~md render\n# T\n{{< audio x >}}\n~~~",
			"~~~md render\n# T\n{{</* audio x */>}}\n~~~\n\n{{< life-rendered kind=markdown >}}\n# T\n{{</* audio x */>}}\n{{< /life-rendered >}}", nil},
		{"svg render block", "```svg render\nnope\n```", "```svg render\nnope\n```\n\n*(not an SVG image)*", nil},
		{"plain html block untouched", "```html\n<b>x</b>\n```", "```html\n<b>x</b>\n```", nil},
		{"html file renders", "{{< attachment " + attH + " >}}",
			"{{< render data=`page.html.txt.json` name=`page.html` src=`page.html.txt` >}}",
			[]File{{Name: "page.html.txt", SHA256: "ff"}, {Name: "page.html.txt.json", Doc: &DocSource{SHA256: "ff", MIME: "text/html; charset=utf-8", Filename: "page.html", Render: true}}}},
		{"markdown file renders through Hugo", "{{< render " + attM + " >}}",
			"{{< render name=`readme.md` src=`readme.md.txt` >}}", []File{{Name: "readme.md.txt", SHA256: "cc"}}},
		{"unknown shortcode escaped", "{{< youtube abc >}}", "{{</* youtube abc */>}}", nil},
		{"inline shortcode escaped", "a {{< b >}} c {{% d %}}", "a {{</* b */>}} c {{%/* d */%}}", nil},
		{"fenced shortcode escaped", "```\n{{< audio " + attV + " >}}\n```", "```\n{{</* audio " + attV + " */>}}\n```", nil},
		{"already escaped kept", "{{</* x */>}}", "{{</* x */>}}", nil},
		{"fence closes", "~~~\ncode\n~~~\n[[" + idC + "]]", "~~~\ncode\n~~~\n[Sea](../../ideas/sea/)", nil},

		// Math (decision 0056): the life-math shortcode, the TeX as written.
		{"inline math", "Euler $e^{i\\pi}+1=0$ here.", "Euler {{< life-math >}}e^{i\\pi}+1=0{{< /life-math >}} here.", nil},
		{"display math in a line", "Sum $$\\sum_i x_i$$.", "Sum {{< life-math display=true >}}\\sum_i x_i{{< /life-math >}}.", nil},
		{"money is not math", "It costs $5 and $10.", "It costs $5 and $10.", nil},
		{"escaped dollar", "Not \\$x$ math.", "Not \\$x$ math.", nil},
		{"math in a code span", "`$x$` and $y$", "`$x$` and {{< life-math >}}y{{< /life-math >}}", nil},
		{"math beside a wikilink", "$a_1$ [[" + idB + "]]", "{{< life-math >}}a_1{{< /life-math >}} [Bee \\[x\\]](../bee/)", nil},
		{"TeX not rewritten", "$[[" + idB + "]]$", "{{< life-math >}}[[" + idB + "]]{{< /life-math >}}", nil},
		{"math block", "$$\n\\int_0^1 x\\,dx\n$$\nafter", "{{< life-math display=true >}}\n\\int_0^1 x\\,dx\n{{< /life-math >}}\nafter", nil},
		{"math block on one line", "  $$ a^2 $$", "{{< life-math display=true >}} a^2 {{< /life-math >}}", nil},
		{"math block left open", "$$\nx", "{{< life-math display=true >}}\nx\n{{< /life-math >}}", nil},
		{"$$ in a fence", "```\n$$\nx\n```", "```\n$$\nx\n```", nil},
		{"indented $$ is code", "    $$\n    x", "    $$\n    x", nil},
		{"math fence left to Hugo", "```math\n\\frac{a}{b}\n```", "```math\n\\frac{a}{b}\n```", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bf := &bundleFiles{lookup: testLookup()}
			got := transformBody(c.in, page, bf.lookup, bf)
			if got != c.want {
				t.Errorf("body\n got: %q\nwant: %q", got, c.want)
			}
			if len(bf.files) != len(c.files) {
				t.Fatalf("files %v, want %v", bf.files, c.files)
			}
			for i := range c.files {
				if !reflect.DeepEqual(bf.files[i], c.files[i]) {
					t.Errorf("file %d = %+v, want %+v", i, bf.files[i], c.files[i])
				}
			}
		})
	}
}

func TestRenderPage(t *testing.T) {
	ts := func(s string) model.Timestamp { tt, _ := time.Parse(time.RFC3339, s); return model.Timestamp{Time: tt} }
	cases := []struct {
		name string
		it   *model.Item
		want string
	}{
		{"note with category", &model.Item{ID: idA, Type: model.TypeNote, Title: "Go: tips", Tags: []string{"dev/go"}, Pinned: true,
			Meta: &model.NoteMeta{Category: "Software / Go", Source: "https://go.dev"}, Body: "Text",
			Created: ts("2026-01-02T03:04:05Z"), Updated: ts("2026-02-03T04:05:06+01:00")},
			`---
title: 'Go: tips'
date: "2026-01-02T03:04:05Z"
lastmod: "2026-02-03T03:05:06Z"
weight: 1
tags:
    - dev/go
categories:
    - Software / Go
params:
    category: Software / Go
    life_id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1A
    life_type: note
    source: https://go.dev
---
Text
`},
		// A project's source code URLs and websites are lists in params (decision 0065).
		{"project with URLs", &model.Item{ID: idA, Type: model.TypeProject, Title: "Life Suite",
			Meta: &model.ProjectMeta{Status: model.ProjectActive, Sources: []string{"https://git.example.org/life", "https://github.com/x/life"},
				Websites: []string{"https://life.example.org"}}, Body: "Text",
			Created: ts("2026-01-02T03:04:05Z"), Updated: ts("2026-01-02T03:04:05Z")},
			`---
title: Life Suite
date: "2026-01-02T03:04:05Z"
lastmod: "2026-01-02T03:04:05Z"
params:
    life_id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1A
    life_type: project
    sources:
        - https://git.example.org/life
        - https://github.com/x/life
    status: active
    websites:
        - https://life.example.org
---
Text
`},
		{"untitled memo", &model.Item{ID: idA, Type: model.TypeMemo, Meta: &model.MemoMeta{}, Body: "# Buy milk\nsoon\n",
			Created: ts("2026-01-02T03:04:05Z"), Updated: ts("2026-01-02T03:04:05Z")},
			`---
title: Buy milk
date: "2026-01-02T03:04:05Z"
lastmod: "2026-01-02T03:04:05Z"
params:
    life_id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1A
    life_type: memo
---
# Buy milk
soon
`},
		{"site keys only", &model.Item{ID: idA, Type: model.TypeNote, Title: "Read", Meta: &model.NoteMeta{},
			Extra:   map[string]any{"description": " Why it matters. ", "cover": "cover.png", "publish": true, "secret": "keep me off the web"},
			Created: ts("2026-01-02T03:04:05Z"), Updated: ts("2026-01-02T03:04:05Z")},
			`---
title: Read
description: Why it matters.
date: "2026-01-02T03:04:05Z"
lastmod: "2026-01-02T03:04:05Z"
params:
    cover: cover.png
    life_id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1A
    life_type: note
---

`},
		{"cover true, blank description", &model.Item{ID: idA, Type: model.TypeNote, Title: "Read", Meta: &model.NoteMeta{},
			Extra:   map[string]any{"description": 5, "cover": true},
			Created: ts("2026-01-02T03:04:05Z"), Updated: ts("2026-01-02T03:04:05Z")},
			`---
title: Read
date: "2026-01-02T03:04:05Z"
lastmod: "2026-01-02T03:04:05Z"
params:
    cover: true
    life_id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1A
    life_type: note
---

`},
		// A website item (decision 0127): dated on its publish day; its
		// summary and cover win over the extra keys; its status, summary
		// and cover ID are no params; its URL is the canonical one.
		{"published article", &model.Item{ID: idA, Type: model.TypeArticle, Title: "Runners",
			Meta: &model.ArticleMeta{WebFields: model.WebFields{Status: model.WebPublished, Published: "2026-12-07",
				Summary: " Build on every system. ", Cover: attI}, URL: "https://dev.example.org/runners", Author: "Ann", Category: "Dev"},
			Extra:   map[string]any{"description": "old", "cover": "old.png", "publish": true},
			Created: ts("2026-01-02T03:04:05Z"), Updated: ts("2026-12-08T03:04:05Z")},
			`---
title: Runners
description: Build on every system.
date: "2026-12-07"
lastmod: "2026-12-08T03:04:05Z"
categories:
    - Dev
params:
    author: Ann
    canonical: https://dev.example.org/runners
    category: Dev
    cover: Photo-1.png
    life_id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1A
    life_type: article
    url: https://dev.example.org/runners
---

`},
		// A news item's url is where to read more, not its canonical address (decision 0130).
		{"news", &model.Item{ID: idA, Type: model.TypeNews, Title: "v1 is out",
			Meta:    &model.NewsMeta{WebFields: model.WebFields{Status: model.WebPublished, Published: "2026-12-20"}, URL: "https://example.org/v1"},
			Extra:   map[string]any{},
			Created: ts("2026-01-02T03:04:05Z"), Updated: ts("2026-01-02T03:04:05Z")},
			`---
title: v1 is out
date: "2026-12-20"
lastmod: "2026-01-02T03:04:05Z"
params:
    life_id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1A
    life_type: news
    url: https://example.org/v1
---

`},
		// A page keeps the theme template its file named (decision 0133); other extra keys stay off.
		{"page with a layout", &model.Item{ID: idA, Type: model.TypePage, Title: "About",
			Meta:    &model.PageMeta{WebFields: model.WebFields{Status: model.WebPublished, Published: "2026-12-20"}, Section: "about"},
			Extra:   map[string]any{"layout": "about", "type": "../../etc", "theme_color": "red"},
			Created: ts("2026-01-02T03:04:05Z"), Updated: ts("2026-01-02T03:04:05Z")},
			`---
title: About
date: "2026-12-20"
lastmod: "2026-01-02T03:04:05Z"
layout: about
params:
    life_id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1A
    life_type: page
---

`},
		// A work links to its project when the project is published (decision 0131).
		{"work with a published project", &model.Item{ID: idA, Type: model.TypeWork, Title: "Sea site",
			Meta: &model.WorkMeta{WebFields: model.WebFields{Status: model.WebPublished, Published: "2026-12-20"}, Project: idC,
				Role: "Design", Start: "2026-03-01", End: "2026-06-30"},
			Extra:   map[string]any{},
			Created: ts("2026-01-02T03:04:05Z"), Updated: ts("2026-01-02T03:04:05Z")},
			`---
title: Sea site
date: "2026-12-20"
lastmod: "2026-01-02T03:04:05Z"
params:
    end: "2026-06-30"
    life_id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1A
    life_type: work
    project:
        title: Sea
        url: ../../ideas/sea/
    role: Design
    start: "2026-03-01"
---

`},
		{"work with an unpublished project", &model.Item{ID: idA, Type: model.TypeWork, Title: "Hidden",
			Meta:    &model.WorkMeta{WebFields: model.WebFields{Status: model.WebPublished}, Project: "01JD8K2Q7XG4M9T3V5W8Y0ZB9Y", Client: "ACME"},
			Extra:   map[string]any{},
			Created: ts("2026-01-02T03:04:05Z"), Updated: ts("2026-01-02T03:04:05Z")},
			`---
title: Hidden
date: "2026-01-02T03:04:05Z"
lastmod: "2026-01-02T03:04:05Z"
params:
    client: ACME
    life_id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1A
    life_type: work
---

`},
		{"article without a date or cover", &model.Item{ID: idA, Type: model.TypeArticle, Title: "Plain",
			Meta:    &model.ArticleMeta{WebFields: model.WebFields{Status: model.WebPublished, Cover: "01JD8K2Q7XG4M9T3V5W8Y0ZB9Z"}},
			Extra:   map[string]any{},
			Created: ts("2026-01-02T03:04:05Z"), Updated: ts("2026-01-02T03:04:05Z")},
			`---
title: Plain
date: "2026-01-02T03:04:05Z"
lastmod: "2026-01-02T03:04:05Z"
params:
    life_id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1A
    life_type: article
---

`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, _, err := RenderPage(Page{Item: c.it, Section: "notes", Slug: "x"}, testLookup())
			if err != nil {
				t.Fatal(err)
			}
			if string(b) != c.want {
				t.Errorf("got:\n%s\nwant:\n%s", b, c.want)
			}
		})
	}
}

func TestFileName(t *testing.T) {
	for in, want := range map[string]string{
		"a b.png": "a-b.png", "../../etc/passwd": "passwd", `C:\x\y.pdf`: "y.pdf", "été.txt": "ete.txt",
		"...": "file", "index.html": "index.html.txt", "Notes.MD": "Notes.MD.txt",
	} {
		if got := fileName(in); got != want {
			t.Errorf("fileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSeconds(t *testing.T) {
	for in, want := range map[string]int{"90": 90, "1:30": 90, "1:02:03": 3723, "": -1, "x": -1, "-1": -1} {
		got, ok := seconds(in)
		if !ok {
			got = -1
		}
		if got != want {
			t.Errorf("seconds(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestHasDiagrams(t *testing.T) {
	cases := map[string]bool{
		"```mermaid\ngraph TD\n```":     true,
		"text\n~~~ dot\ndigraph{}\n~~~": true,
		"```Graphviz\ndigraph{}\n```":   true,
		"```go\nx\n```":                 false,
		"```\n```mermaid\n```":          false, // inside a fence
		"    ```mermaid":                false, // indented code
		"plain mermaid text":            false,
	}
	for body, want := range cases {
		if got := HasDiagrams(body); got != want {
			t.Errorf("%q: %v, want %v", body, got, want)
		}
	}
}

// A website item's cover is copied into its bundle, as an attachment its
// body uses would be (decision 0127).
func TestRenderPageCoverFile(t *testing.T) {
	ts := func(s string) model.Timestamp { tt, _ := time.Parse(time.RFC3339, s); return model.Timestamp{Time: tt} }
	it := &model.Item{ID: idA, Type: model.TypeArticle, Title: "C", Body: "![x](attachment:" + attI + ")",
		Meta:    &model.ArticleMeta{WebFields: model.WebFields{Status: model.WebPublished, Cover: attI}},
		Created: ts("2026-01-02T03:04:05Z"), Updated: ts("2026-01-02T03:04:05Z")}
	_, files, err := RenderPage(Page{Item: it, Section: "articles", Slug: "c"}, testLookup())
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name != "Photo-1.png" || files[0].SHA256 != "aa" {
		t.Errorf("files %+v: the cover and the body's image are one file", files)
	}
}
