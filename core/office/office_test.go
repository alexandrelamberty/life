package office

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"life/core/render"
)

func zipOf(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range parts {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// png is a 1×1 PNG.
const png = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82"

const wNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
 xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
 xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
 xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
 xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"`

func docxFile(t *testing.T, body string) []byte {
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types/>`,
		"word/document.xml":   `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document ` + wNS + `><w:body>` + body + `<w:sectPr/></w:body></w:document>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId5" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.org/a?b=1&amp;c=2" TargetMode="External"/>
<Relationship Id="rId6" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="javascript:alert(1)" TargetMode="External"/>
<Relationship Id="rId7" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/>
<Relationship Id="rId8" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image2.emf"/>
</Relationships>`,
		"word/styles.xml": `<w:styles ` + wNS + `>
<w:style w:type="paragraph" w:styleId="Titre1"><w:name w:val="heading 1"/></w:style>
<w:style w:type="paragraph" w:styleId="Heading3"><w:name w:val="heading 3"/></w:style>
<w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/></w:style>
<w:style w:type="paragraph" w:styleId="Outline"><w:name w:val="My outline"/><w:pPr><w:outlineLvl w:val="1"/></w:pPr></w:style>
<w:style w:type="paragraph" w:styleId="ListBullet"><w:name w:val="List Bullet"/><w:pPr><w:numPr><w:numId w:val="1"/></w:numPr></w:pPr></w:style>
</w:styles>`,
		"word/numbering.xml": `<w:numbering ` + wNS + `>
<w:abstractNum w:abstractNumId="0"><w:lvl w:ilvl="0"><w:numFmt w:val="bullet"/></w:lvl><w:lvl w:ilvl="1"><w:numFmt w:val="decimal"/></w:lvl></w:abstractNum>
<w:abstractNum w:abstractNumId="1"><w:lvl w:ilvl="0"><w:numFmt w:val="decimal"/></w:lvl></w:abstractNum>
<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>
<w:num w:numId="2"><w:abstractNumId w:val="1"/></w:num>
</w:numbering>`,
		"word/media/image1.png": png,
		"word/media/image2.emf": "EMF",
	})
}

func p(style, runs string) string {
	pr := ""
	if style != "" {
		pr = `<w:pPr><w:pStyle w:val="` + style + `"/></w:pPr>`
	}
	return `<w:p>` + pr + runs + `</w:p>`
}

func r(props, text string) string {
	if props != "" {
		props = "<w:rPr>" + props + "</w:rPr>"
	}
	return `<w:r>` + props + `<w:t xml:space="preserve">` + text + `</w:t></w:r>`
}

func li(num, lvl, text string) string {
	return `<w:p><w:pPr><w:numPr><w:ilvl w:val="` + lvl + `"/><w:numId w:val="` + num + `"/></w:numPr></w:pPr>` + r("", text) + `</w:p>`
}

func TestDOCX(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"paragraph", p("", r("", "Hello ")+r("<w:b/>", "bold")+r("<w:b w:val=\"0\"/>", " plain")), "<p>Hello <strong>bold</strong> plain</p>\n"},
		{"formats", p("", r("<w:i/><w:u w:val=\"single\"/>", "iu")+r("<w:strike/>", "s")+r("<w:vertAlign w:val=\"superscript\"/>", "2")+r("<w:u w:val=\"none\"/>", "n")),
			"<p><em><u>iu</u></em><s>s</s><sup>2</sup>n</p>\n"},
		{"escaped", p("", r("", "a &lt; b &amp; &lt;script&gt;")), "<p>a &lt; b &amp; &lt;script&gt;</p>\n"},
		{"headings by style name, localised ID", p("Titre1", r("", "One")) + p("Heading3", r("", "Three")) + p("Title", r("", "T")) + p("Outline", r("", "O")),
			"<h1>One</h1>\n<h3>Three</h3>\n<h1>T</h1>\n<h2>O</h2>\n"},
		{"empty paragraphs dropped", p("", "") + p("", r("", "x")) + p("", r("", "  ")), "<p>x</p>\n"},
		{"tab and breaks", p("", `<w:r><w:t>a</w:t><w:tab/><w:t>b</w:t><w:br/><w:t>c</w:t><w:br w:type="page"/></w:r>`), "<p>a\tb<br>c</p>\n"},
		{"link", p("", `<w:hyperlink r:id="rId5">`+r("", "site")+`</w:hyperlink>`), `<p><a href="https://example.org/a?b=1&amp;c=2">site</a></p>` + "\n"},
		{"internal anchor is text", p("", `<w:hyperlink w:anchor="x">`+r("", "here")+`</w:hyperlink>`), "<p>here</p>\n"},
		{"bullets, nested numbers, then a numbered list",
			li("1", "0", "a") + li("1", "1", "a1") + li("1", "1", "a2") + li("1", "0", "b") + li("2", "0", "one") + p("", r("", "after")),
			"<ul>\n<li>a<ol>\n<li>a1</li>\n<li>a2</li></ol>\n</li>\n<li>b</li></ul>\n<ol>\n<li>one</li></ol>\n<p>after</p>\n"},
		{"list from the style", p("ListBullet", r("", "x")), "<ul>\n<li>x</li></ul>\n"},
		{"numId 0 is no list", `<w:p><w:pPr><w:numPr><w:numId w:val="0"/></w:numPr></w:pPr>` + r("", "x") + `</w:p>`, "<p>x</p>\n"},
		{"table with a span", `<w:tbl><w:tr><w:tc><w:tcPr><w:gridSpan w:val="2"/></w:tcPr>` + p("", r("", "wide")) + `</w:tc></w:tr><w:tr><w:tc>` + p("", r("", "a")) + `</w:tc><w:tc>` + p("", r("", "b")) + `</w:tc></w:tr></w:tbl>`,
			"<table>\n<tr><td colspan=\"2\"><p>wide</p>\n</td></tr>\n<tr><td><p>a</p>\n</td><td><p>b</p>\n</td></tr>\n</table>\n"},
		{"deleted text left out, inserted kept", p("", `<w:del><w:r><w:delText>old</w:delText></w:r></w:del><w:ins>`+r("", "new")+`</w:ins>`), "<p>new</p>\n"},
		{"content control", `<w:sdt><w:sdtContent>` + p("", r("", "in")) + `</w:sdtContent></w:sdt>`, "<p>in</p>\n"},
		{"image", p("", `<w:r><w:drawing><wp:inline><wp:docPr id="1" name="P" descr="A dot"/><a:graphic><a:graphicData><a:blip r:embed="rId7"/></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`),
			`<img src="data:image/png;base64,`},
		{"EMF left out", p("", `<w:r><w:drawing><a:blip r:embed="rId8"/></w:drawing></w:r>`), "(an image is left out)"},
		{"alternate content: the choice only", p("", `<w:r><mc:AlternateContent><mc:Choice Requires="wps"><w:drawing><a:blip r:embed="rId7"/></w:drawing></mc:Choice><mc:Fallback><w:t>fallback</w:t></mc:Fallback></mc:AlternateContent></w:r>`),
			`<img src="data:image/png`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, err := Read(docxFile(t, c.body), DOCX, "x.docx")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(d.HTML, c.want) || (!strings.HasPrefix(c.want, "<img") && !strings.Contains(c.want, "left out") && d.HTML != c.want) {
				t.Errorf("got\n%q\nwant\n%q", d.HTML, c.want)
			}
			if strings.Contains(d.HTML, "fallback") {
				t.Errorf("fallback written: %q", d.HTML)
			}
		})
	}
}

// A javascript: link is written as it is and taken out by the sanitiser.
func TestDOCXSanitised(t *testing.T) {
	d, err := Read(docxFile(t, p("", `<w:hyperlink r:id="rId6">`+r("", "x")+`</w:hyperlink>`)+p("", `<w:r><w:drawing><a:blip r:embed="rId7"/></w:drawing></w:r>`)), DOCX, "")
	if err != nil {
		t.Fatal(err)
	}
	out := render.New().SanitizeDocument(d.HTML)
	if strings.Contains(out, "javascript") || !strings.Contains(out, `<img src="data:image/png;base64,`) {
		t.Errorf("sanitised: %s", out)
	}
	if d.Words != 1 {
		t.Errorf("words %d", d.Words)
	}
}

const odfNS = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
 xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
 xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
 xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
 xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
 xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
 xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
 xmlns:xlink="http://www.w3.org/1999/xlink"`

func odtFile(t *testing.T, body string) []byte {
	return zipOf(t, map[string]string{
		"mimetype": ODT,
		"styles.xml": `<office:document-styles ` + odfNS + `><office:styles>
<style:style style:name="Strong_20_Emphasis" style:family="text"><style:text-properties fo:font-weight="bold"/></style:style>
</office:styles></office:document-styles>`,
		"content.xml": `<?xml version="1.0" encoding="UTF-8"?><office:document-content ` + odfNS + `><office:automatic-styles>
<style:style style:name="T1" style:family="text"><style:text-properties fo:font-style="italic"/></style:style>
<style:style style:name="T2" style:family="text" style:parent-style-name="Strong_20_Emphasis"><style:text-properties style:text-underline-style="solid"/></style:style>
<style:style style:name="T3" style:family="text"><style:text-properties style:text-position="super 58%"/></style:style>
<text:list-style style:name="L1"><text:list-level-style-bullet text:level="1"/><text:list-level-style-number text:level="2"/></text:list-style>
<text:list-style style:name="L2"><text:list-level-style-number text:level="1"/></text:list-style>
</office:automatic-styles><office:body><office:text>` + body + `</office:text></office:body></office:document-content>`,
		"Pictures/dot.png": png,
	})
}

func TestODT(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"heading and paragraph", `<text:h text:outline-level="2">Title</text:h><text:p>Hello <text:span text:style-name="T1">you</text:span></text:p>`,
			"<h2>Title</h2>\n<p>Hello <em>you</em></p>\n"},
		{"named and parent styles", `<text:p><text:span text:style-name="Strong_20_Emphasis">b</text:span><text:span text:style-name="T2">bu</text:span><text:span text:style-name="T3">2</text:span></text:p>`,
			"<p><strong>b</strong><strong><u>bu</u></strong><sup>2</sup></p>\n"},
		{"spaces, tabs, breaks", `<text:p>a<text:s text:c="2"/>b<text:tab/>c<text:line-break/>d</text:p>`, "<p>a  b\tc<br>d</p>\n"},
		{"escaped", `<text:p>a &lt; b &amp;</text:p>`, "<p>a &lt; b &amp;</p>\n"},
		{"empty paragraph dropped", `<text:p/><text:p> </text:p><text:p>x</text:p>`, "<p>x</p>\n"},
		{"link", `<text:p><text:a xlink:href="https://example.org/">site</text:a> <text:a xlink:href="javascript:x">js</text:a></text:p>`,
			`<p><a href="https://example.org/">site</a> js</p>` + "\n"},
		{"lists: bullets with numbers inside", `<text:list text:style-name="L1"><text:list-item><text:p>a</text:p><text:list><text:list-item><text:p>a1</text:p></text:list-item></text:list></text:list-item><text:list-item><text:p>b</text:p></text:list-item></text:list><text:list text:style-name="L2"><text:list-item><text:p>one</text:p></text:list-item></text:list>`,
			"<ul>\n<li>a<ol>\n<li>a1</li>\n</ol>\n</li>\n<li>b</li>\n</ul>\n<ol>\n<li>one</li>\n</ol>\n"},
		{"table", `<table:table><table:table-header-rows><table:table-row><table:table-cell table:number-columns-spanned="2"><text:p>H</text:p></table:table-cell><table:covered-table-cell/></table:table-row></table:table-header-rows><table:table-row><table:table-cell><text:p>a</text:p></table:table-cell><table:table-cell><text:p>b</text:p></table:table-cell></table:table-row></table:table>`,
			"<table>\n<tr><td colspan=\"2\"><p>H</p>\n</td></tr>\n<tr><td><p>a</p>\n</td><td><p>b</p>\n</td></tr>\n</table>\n"},
		{"notes and annotations left out", `<text:p>x<text:note><text:note-body><text:p>fn</text:p></text:note-body></text:note><office:annotation><text:p>c</text:p></office:annotation></text:p>`, "<p>x</p>\n"},
		{"section", `<text:section><text:p>in</text:p></text:section>`, "<p>in</p>\n"},
		{"image", `<text:p><draw:frame><draw:image xlink:href="Pictures/dot.png"/><svg:title>A dot</svg:title></draw:frame></text:p>`, `<img src="data:image/png;base64,`},
		{"missing image", `<text:p><draw:frame><draw:image xlink:href="Pictures/none.png"/></draw:frame></text:p>`, "(an image is left out)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, err := Read(odtFile(t, c.body), ODT, "x.odt")
			if err != nil {
				t.Fatal(err)
			}
			exact := !strings.HasPrefix(c.want, "<img") && !strings.Contains(c.want, "left out")
			if !strings.Contains(d.HTML, c.want) || (exact && d.HTML != c.want) {
				t.Errorf("got\n%q\nwant\n%q", d.HTML, c.want)
			}
		})
	}
}

func TestReadErrors(t *testing.T) {
	cases := []struct {
		name     string
		data     []byte
		mt, file string
		want     string
	}{
		{"other type", []byte("x"), "application/pdf", "a.pdf", "not a document"},
		{"by extension", docxFile(t, p("", r("", "x"))), "application/octet-stream", "A.DOCX", ""},
		{"not a zip", []byte("nope"), DOCX, "", "DOCX:"},
		{"no document part", zipOf(t, map[string]string{"x": "y"}), DOCX, "", "no word/document.xml"},
		{"no text body", zipOf(t, map[string]string{"content.xml": "<a/>"}), ODT, "", "no text body"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Read(c.data, c.mt, c.file)
			if c.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err %v, want %q", err, c.want)
			}
		})
	}
}

// A long document is cut, and says so.
func TestCut(t *testing.T) {
	big := strings.Repeat(p("", r("", strings.Repeat("word ", 2000))), 500) // ~5 MB of text
	d, err := Read(docxFile(t, big), DOCX, "")
	if err != nil {
		t.Fatal(err)
	}
	if !d.Cut || len(d.HTML) > maxHTML {
		t.Errorf("cut %v, %d bytes", d.Cut, len(d.HTML))
	}
}
