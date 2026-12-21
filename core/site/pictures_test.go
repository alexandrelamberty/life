package site

import (
	"bytes"
	"encoding/binary"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"life/core/exportfmt"
	"life/core/items"
	"life/core/model"
)

// A gallery's photo lines become one grid per run of photos, text between
// them stays; code and missing files are left alone (decision 0132).
func TestGalleryBody(t *testing.T) {
	ts := model.Timestamp{Time: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	body := strings.Join([]string{
		"Summer at the lake.",
		"",
		"![The `dock` {{at}} dusk](attachment:" + attI + ")",
		"",
		"![](attachment:" + attI2 + ")",
		"Then the hills:",
		"![gone](attachment:" + attX + ")",
		"```",
		"![code](attachment:" + attI + ")",
		"```",
		"    ![indented](attachment:" + attI + ")",
		"![Hills](attachment:" + attI + ")",
	}, "\n")
	it := &model.Item{ID: idA, Type: model.TypeGallery, Title: "Summer", Body: body,
		Meta: &model.GalleryMeta{WebFields: model.WebFields{Status: model.WebPublished, Published: "2026-08-01"}}, Extra: map[string]any{},
		Created: ts, Updated: ts}
	b, files, err := RenderPage(Page{Item: it, Section: "galleries", Slug: "summer"}, testLookup())
	if err != nil {
		t.Fatal(err)
	}
	want := `---
title: Summer
date: "2026-08-01"
lastmod: "2026-01-02T03:04:05Z"
params:
    cover: Photo-1.png
    life_id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1A
    life_type: gallery
---
Summer at the lake.

{{< life-gallery >}}
{{< life-photo src=` + "`Photo-1.png`" + ` caption=` + "`The dock { {at} } dusk`" + ` >}}

{{< life-photo src=` + "`01jd8k2q7xg4m9t3v5w8y0zba4-Photo-1.png`" + ` >}}
{{< /life-gallery >}}
Then the hills:
![gone](#missing-attachment)
` + "```" + `
![code](attachment:` + attI + `)
` + "```" + `
    ![indented](Photo-1.png)
{{< life-gallery >}}
{{< life-photo src=` + "`Photo-1.png`" + ` caption=` + "`Hills`" + ` >}}
{{< /life-gallery >}}
`
	if string(b) != want {
		t.Errorf("got:\n%s\nwant:\n%s", b, want)
	}
	if len(files) != 2 {
		t.Errorf("files %+v", files)
	}
}

// A whiteboard's picture becomes the board viewer, its cover by default.
func TestBoardBody(t *testing.T) {
	const svg = "01JD8K2Q7XG4M9T3V5W8Y0ZBB1"
	l := testLookup()
	att := l.Attachment
	l.Attachment = func(id string) (*model.Attachment, bool) {
		if id == svg {
			return &model.Attachment{ID: svg, Filename: items.BoardFile, MIME: "image/svg+xml", SHA256: "99"}, true
		}
		return att(id)
	}
	ts := model.Timestamp{Time: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	it := &model.Item{ID: idA, Type: model.TypeNote, Title: "Plan", Meta: &model.NoteMeta{},
		Extra: map[string]any{items.BoardKey: true, PublishKey: true},
		Body:  "{{< attachment " + svg + " >}}\n\nNotes.\n\n![photo](attachment:" + attI + ")", Created: ts, Updated: ts}
	b, _, err := RenderPage(Page{Item: it, Section: "whiteboards", Slug: "plan"}, l)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"cover: board.svg", "{{< life-board src=`board.svg` title=`Plan` >}}\n\nNotes.\n\n![photo](Photo-1.png)\n"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("lacks %q:\n%s", want, b)
		}
	}
}

func TestPictureSectionStarter(t *testing.T) {
	for _, c := range []struct {
		s    Section
		want bool
	}{
		{Section{Name: "galleries", Types: []string{"gallery"}}, true},
		{Section{Name: "whiteboards", Types: []string{"whiteboard"}}, true},
		{Section{Name: "pictures", Types: []string{"gallery", "whiteboard"}}, true},
		{Section{Name: "notes", Types: []string{"note"}}, false},
		{Section{Name: "all"}, false},
	} {
		if got := strings.Contains(PageStarter(c.s), "{{< life-thumbs >}}"); got != c.want {
			t.Errorf("%s: %v", c.s.Name, got)
		}
	}
}

// A build copies a photo without its GPS data; the attachment keeps it,
// and a second build writes nothing (decision 0132).
func TestGenerateGalleryStripsGPS(t *testing.T) {
	f := newFixture(t)
	site := t.TempDir()
	g, _ := f.svc.NewItem(model.TypeGallery)
	g.Title = "Summer"
	if _, err := items.SetWebStatus(g, model.WebPublished, "2026-01-01", "2026-12-21"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Save(ctx, g, "garden"); err != nil {
		t.Fatal(err)
	}
	var enc bytes.Buffer
	if err := jpeg.Encode(&enc, testImage(), nil); err != nil {
		t.Fatal(err)
	}
	tiff := tiffWithGPS(binary.LittleEndian)
	photo := append(append([]byte{0xFF, 0xD8}, jpegSegment(0xE1, append(bytes.Clone(exifHeader), tiff...))...), enc.Bytes()[2:]...)
	a, err := f.svc.Attach(ctx, g.ID, "lake.jpg", bytes.NewReader(photo), false)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Sections: []Section{{Name: "galleries", Types: []string{"gallery"}}}, Today: "2026-12-21"}
	if _, err := Generate(ctx, f.db, site, cfg, exportfmt.Files{Blobs: f.bs}, false); err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(filepath.Join(site, "content/galleries/summer/lake.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if len(copied) != len(photo) || bytes.Equal(copied, photo) || bytes.Contains(copied, []byte{50, 0, 0, 0, 1, 0, 0, 0, 51}) {
		t.Error("the copy still has its GPS data")
	}
	if err := f.bs.Verify(a.SHA256); err != nil {
		t.Errorf("the attachment changed: %v", err)
	}
	index, _ := os.ReadFile(filepath.Join(site, "content/galleries/summer/index.md"))
	if !strings.Contains(string(index), "{{< life-photo src=`lake.jpg` >}}") {
		t.Errorf("index.md:\n%s", index)
	}
	section, _ := os.ReadFile(filepath.Join(site, "content/galleries/_index.md"))
	if !strings.Contains(string(section), "{{< life-thumbs >}}") {
		t.Errorf("_index.md:\n%s", section)
	}
	res, err := Generate(ctx, f.db, site, cfg, exportfmt.Files{Blobs: f.bs}, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Written != 0 {
		t.Errorf("second build wrote %d files", res.Written)
	}
}
