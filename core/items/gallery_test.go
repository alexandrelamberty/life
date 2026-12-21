package items

import (
	"bytes"
	"strings"
	"testing"

	"life/core/model"
)

func TestPhotoLine(t *testing.T) {
	const id = "01JD8K2Q7XG4M9T3V5W8Y0ZB1A"
	for _, c := range []struct {
		line, caption string
		ok            bool
	}{
		{"![](attachment:" + id + ")", "", true},
		{"  ![At the \\[lake\\]](attachment:" + id + ")  ", "At the [lake]", true},
		{"![x](attachment:" + id + ") and text", "", false},
		{"text ![x](attachment:" + id + ")", "", false},
		{"![x](https://example.org/a.png)", "", false},
		{"[x](attachment:" + id + ")", "", false},
		{"![x](attachment:01JD8K2Q7XG4M9T3V5W8Y0ZB1)", "", false},
	} {
		caption, got, ok := PhotoLine(c.line)
		if ok != c.ok || ok && (caption != c.caption || got != id) {
			t.Errorf("%q: %q %q %v", c.line, caption, got, ok)
		}
	}
}

func TestAppendPhoto(t *testing.T) {
	a := &model.Attachment{ID: "01JD8K2Q7XG4M9T3V5W8Y0ZB1A"}
	line := "![](attachment:" + a.ID + ")"
	for in, want := range map[string]string{
		"":          line,
		"\n\n":      line,
		"Summer.\n": "Summer.\n\n" + line,
		"Intro\n\n![a](attachment:01JD8K2Q7XG4M9T3V5W8Y0ZB1B)\n": "Intro\n\n![a](attachment:01JD8K2Q7XG4M9T3V5W8Y0ZB1B)\n" + line,
	} {
		if got := AppendPhoto(in, a); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// A photo attached to a gallery joins its list, with or without insert;
// other files and other items follow insert (decision 0132).
func TestAttachToGallery(t *testing.T) {
	s := withBlobs(t, newService(t), 0)
	g, _ := s.NewItem(model.TypeGallery)
	g.Title = "Summer"
	if err := s.Save(ctx, g, ""); err != nil {
		t.Fatal(err)
	}
	png := []byte("\x89PNG\r\n\x1a\n rest of the image")
	var ids []string
	for _, name := range []string{"a.png", "b.png"} {
		a, err := s.Attach(ctx, g.ID, name, bytes.NewReader(png), false)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}
	if _, err := s.Attach(ctx, g.ID, "notes.zip", strings.NewReader("PK\x03\x04"), false); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(ctx, g.ID)
	if want := "![](attachment:" + ids[0] + ")\n![](attachment:" + ids[1] + ")"; got.Body != want {
		t.Errorf("body %q, want %q", got.Body, want)
	}
	note := create(t, s, model.TypeNote, "Trip")
	if _, err := s.Attach(ctx, note.ID, "a.png", bytes.NewReader(png), false); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, note.ID); got.Body != "" {
		t.Errorf("a note's body changed: %q", got.Body)
	}
}
