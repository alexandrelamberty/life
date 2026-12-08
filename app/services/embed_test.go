package services

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"life/core/sheet"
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
