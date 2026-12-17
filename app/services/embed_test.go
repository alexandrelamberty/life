package services

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"life/core/model"
	"life/core/office"
	"life/core/sheet"
	"life/core/store"
)

// Shortcodes in a preview are filled from the attachments table, and audio
// is served for playing, with ranges (decision 0037).
func TestEmbedShortcodes(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	it := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Talk"}))
	p := filepath.Join(t.TempDir(), "talk.mp3")
	os.WriteFile(p, []byte("ID3 some audio bytes"), 0o600)
	mp3 := must[*Attachment](t)(a.Items.Attach(it.ID, p, false))
	if mp3.Reference != "{{< attachment "+mp3.ID+" >}}" || !mp3.Inline {
		t.Fatalf("attach: %+v", mp3)
	}

	html := must[*Rendered](t)(a.Items.Preview("Listen:\n\n" + mp3.Reference + "\n\n{{< audio 01ARZ3NDEKTSV4RRFFQ69G5FAV >}}\n")).HTML
	for _, want := range []string{
		`<div class="life-embed" data-kind="audio" data-id="` + mp3.ID + `" data-mime="audio/mpeg" data-size="20">` +
			`<a href="/attachment/` + mp3.ID + `" class="life-file" data-mime="audio/mpeg" data-size="20">talk.mp3</a></div>`,
		"Missing attachment 01ARZ3NDEKTSV4RRFFQ69G5FAV",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("preview lacks %q:\n%s", want, html)
		}
	}

	res := get(t, a.AttachmentHandler(), "GET", "/attachment/"+mp3.ID)
	if res.Header.Get("Content-Type") != "audio/mpeg" || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "inline") {
		t.Fatalf("served as %q, %q", res.Header.Get("Content-Type"), res.Header.Get("Content-Disposition"))
	}
	if res.Header.Get("Accept-Ranges") != "bytes" {
		t.Errorf("no ranges: %v", res.Header)
	}
}

func TestSheet(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	it := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Budget"}))
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "budget.csv")
	os.WriteFile(csvPath, []byte("item;cost\nrent;900\n"), 0o600)
	att := must[*Attachment](t)(a.Items.Attach(it.ID, csvPath, false))
	b := must[*sheet.Book](t)(a.Items.Sheet(att.ID, ""))
	if len(b.Rows) != 2 || b.Rows[1][1] != "900" {
		t.Fatalf("sheet %+v", b)
	}
	zipPath := filepath.Join(dir, "x.zip")
	os.WriteFile(zipPath, []byte("PK\x03\x04"), 0o600)
	z := must[*Attachment](t)(a.Items.Attach(it.ID, zipPath, false))
	if _, err := a.Items.Sheet(z.ID, ""); !errors.Is(err, sheet.ErrNotSheet) {
		t.Fatalf("zip as sheet: %v", err)
	}
}

// A DOCX attachment reads as sanitised HTML and is inserted as a shortcode
// (decision 0057); another file is refused.
func TestDocument(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	it := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Report"}))
	dir := t.TempDir()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, _ := z.Create("word/document.xml")
	w.Write([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		`<w:p><w:r><w:t>Hello &lt;script&gt;</w:t></w:r></w:p></w:body></w:document>`))
	z.Close()
	p := filepath.Join(dir, "report.docx")
	os.WriteFile(p, buf.Bytes(), 0o600)
	att := must[*Attachment](t)(a.Items.Attach(it.ID, p, false))
	if att.Reference != "{{< attachment "+att.ID+" >}}" {
		t.Errorf("reference %q", att.Reference)
	}
	d := must[*office.Document](t)(a.Items.Document(att.ID))
	if d.HTML != "<p>Hello &lt;script&gt;</p>\n" || d.Words != 2 {
		t.Errorf("document %+v", d)
	}
	html := must[*Rendered](t)(a.Items.Preview(att.Reference)).HTML
	if !strings.Contains(html, `data-kind="doc"`) {
		t.Errorf("preview: %s", html)
	}
	txt := filepath.Join(dir, "a.txt")
	os.WriteFile(txt, []byte("x"), 0o600)
	tx := must[*Attachment](t)(a.Items.Attach(it.ID, txt, false))
	if _, err := a.Items.Document(tx.ID); !errors.Is(err, office.ErrNotDocument) {
		t.Errorf("text as document: %v", err)
	}
}

// Attached HTML, SVG and Markdown render (decision 0058); other files do not.
func TestRenderFile(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	it := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Pages"}))
	dir := t.TempDir()
	attach := func(name, body string) *Attachment {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(body), 0o600)
		return must[*Attachment](t)(a.Items.Attach(it.ID, p, false))
	}
	page := attach("page.html", `<h2>Hi</h2><script>x()</script></div>`)
	logo := attach("logo.svg", `<svg xmlns="http://www.w3.org/2000/svg"/>`)
	notes := attach("notes.md", "- [ ] [["+it.ID+"]]\n")
	if page.Reference != "{{< attachment "+page.ID+" >}}" || logo.Reference != "{{< attachment "+logo.ID+" >}}" {
		t.Errorf("references %q %q", page.Reference, logo.Reference)
	}
	if h := must[*Rendered](t)(a.Items.RenderFile(page.ID)).HTML; h != "<h2>Hi</h2>" {
		t.Errorf("html: %q", h)
	}
	if h := must[*Rendered](t)(a.Items.RenderFile(logo.ID)).HTML; !strings.HasPrefix(h, `<img class="life-svg" alt="" src="data:image/svg+xml;base64,`) {
		t.Errorf("svg: %q", h)
	}
	if h := must[*Rendered](t)(a.Items.RenderFile(notes.ID)).HTML; !strings.Contains(h, `>Pages</a>`) || strings.Contains(h, "data-task") {
		t.Errorf("markdown: %q", h)
	}
	if html := must[*Rendered](t)(a.Items.Preview(page.Reference)).HTML; !strings.Contains(html, `data-kind="render"`) {
		t.Errorf("preview: %s", html)
	}
	txt := attach("a.txt", "x")
	if _, err := a.Items.RenderFile(txt.ID); err == nil {
		t.Error("text file rendered")
	}
}

// An edited sketch replaces the old attachment in the body (decision 0059).
func TestReplaceAttachment(t *testing.T) {
	a, rec := newApp(t, newEnv(t), nil)
	it := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Drawings"}))
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	old := must[*Attachment](t)(a.Items.AttachData(it.ID, "sketch.svg", b64(`<svg xmlns="http://www.w3.org/2000/svg"/>`), true))
	if old.Reference != "{{< attachment "+old.ID+" >}}" {
		t.Fatalf("reference %q", old.Reference)
	}
	before := rec.count(EventDataChanged)
	n := must[*Attachment](t)(a.Items.ReplaceAttachment(old.ID, "sketch.svg", b64(`<svg xmlns="http://www.w3.org/2000/svg"><path/></svg>`)))
	if n.ID == old.ID || n.OwnerID != it.ID || rec.count(EventDataChanged) != before+1 {
		t.Fatalf("new %+v", n)
	}
	if body := must[*Item](t)(a.Items.Get(it.ID)).Body; body != n.Reference {
		t.Errorf("body %q", body)
	}
	if _, err := a.Items.ReplaceAttachment(n.ID, "x.svg", "%%%"); err == nil {
		t.Error("bad base64 accepted")
	}
}

// An XLS attachment is a sheet (decision 0057), also one attached before
// .xls had its type (stored as application/octet-stream).
func TestSheetXLS(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	it := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Old sheets"}))
	data, err := os.ReadFile(filepath.Join("..", "..", "core", "sheet", "testdata", "negatives.xls"))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "accounts.xls")
	os.WriteFile(p, data, 0o600)
	att := must[*Attachment](t)(a.Items.Attach(it.ID, p, false))
	if att.MIME != "application/vnd.ms-excel" || att.Reference != "{{< attachment "+att.ID+" >}}" {
		t.Fatalf("attachment %+v", att)
	}
	b := must[*sheet.Book](t)(a.Items.Sheet(att.ID, ""))
	if len(b.Rows) < 4 || b.Rows[3][1] != "-1184955.00 " {
		t.Fatalf("sheet %q", b.Rows)
	}
	// An older attachment with the generic type reads the same.
	old, _ := a.c.DB.Attachment(ctx, att.ID)
	old.ID, old.Filename, old.MIME = model.NewID(), "old.xls", "application/octet-stream"
	if err := a.c.DB.Update(ctx, func(tx *store.Tx) error { return tx.PutAttachment(old) }); err != nil {
		t.Fatal(err)
	}
	if b := must[*sheet.Book](t)(a.Items.Sheet(old.ID, "")); len(b.Rows) < 4 || b.Rows[3][1] != "-1184955.00 " {
		t.Fatalf("generic type: %q", b.Rows)
	}
	if html := must[*Rendered](t)(a.Items.Preview("{{< attachment " + old.ID + " >}}")).HTML; !strings.Contains(html, `data-kind="sheet"`) {
		t.Errorf("generic type preview: %s", html)
	}
	if html := must[*Rendered](t)(a.Items.Preview(att.Reference)).HTML; !strings.Contains(html, `data-kind="sheet"`) {
		t.Errorf("preview: %s", html)
	}
}

// A whiteboard is a note marked board: true; Notes leaves it out, the
// Whiteboards list holds only boards (decision 0089).
func TestBoards(t *testing.T) {
	a, rec := newApp(t, newEnv(t), nil)
	b := must[*Item](t)(a.Items.NewBoard("Sprint", ""))
	if !b.Board || b.Type != "note" || b.Title != "Sprint" {
		t.Fatalf("board %+v", b)
	}
	must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Plain"}))
	if pic := must[*Attachment](t)(a.Items.BoardPicture(b.ID)); pic != nil {
		t.Fatalf("picture before a save: %+v", pic)
	}
	titles := func(f ItemFilter) []string {
		var out []string
		for _, s := range must[[]ItemSummary](t)(a.Items.List(f)) {
			out = append(out, s.Title)
		}
		return out
	}
	if got := titles(ItemFilter{Type: "note", Boards: "exclude"}); len(got) != 1 || got[0] != "Plain" {
		t.Errorf("notes: %v", got)
	}
	if got := titles(ItemFilter{Boards: "only"}); len(got) != 1 || got[0] != "Sprint" {
		t.Errorf("boards: %v", got)
	}

	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	before := rec.count(EventDataChanged)
	pic := must[*Attachment](t)(a.Items.SaveBoard(b.ID, b64(`<svg xmlns="http://www.w3.org/2000/svg"/>`), ""))
	if pic.Filename != "board.svg" || rec.count(EventDataChanged) != before+1 {
		t.Fatalf("picture %+v", pic)
	}
	got := must[*Item](t)(a.Items.Get(b.ID))
	if got.Body != pic.Reference || !got.Board {
		t.Errorf("board after save: %+v", got)
	}
	for _, s := range must[[]ItemSummary](t)(a.Items.List(ItemFilter{Boards: "only"})) {
		if !s.Board || s.Excerpt != "" || s.Picture != pic.ID {
			t.Errorf("summary %+v", s)
		}
	}
	// The words on the board make its excerpt and find it (decision 0108).
	pic = must[*Attachment](t)(a.Items.SaveBoard(b.ID, b64(`<svg xmlns="http://www.w3.org/2000/svg"/>`), "Today view\nDetail drawer"))
	found := must[[]ItemSummary](t)(a.Items.List(ItemFilter{Boards: "only", Text: "drawer"}))
	if len(found) != 1 || found[0].Excerpt != "Today view Detail drawer" || found[0].Picture != pic.ID {
		t.Errorf("found by board text: %+v", found)
	}
	if again := must[*Attachment](t)(a.Items.BoardPicture(b.ID)); again == nil || again.ID != pic.ID {
		t.Errorf("picture %+v", again)
	}
	if _, err := a.Items.SaveBoard(b.ID, "%%%", ""); err == nil {
		t.Error("bad base64 accepted")
	}
}
