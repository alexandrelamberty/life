package items

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"life/core/blobs"
	"life/core/model"
	"life/core/store"
)

func withBlobs(t *testing.T, s *Service, limit int64) *Service {
	s.Blobs = blobs.New(filepath.Join(t.TempDir(), "blobs"), limit)
	return s
}

func TestAttach(t *testing.T) {
	s := withBlobs(t, newService(t), 0)
	it := create(t, s, model.TypeNote, "Trip")
	png := []byte("\x89PNG\r\n\x1a\n rest of the image")
	a, err := s.Attach(ctx, it.ID, "map.png", bytes.NewReader(png), false)
	if err != nil {
		t.Fatal(err)
	}
	if a.OwnerID != it.ID || a.MIME != "image/png" || a.Size != int64(len(png)) || a.SHA256 != blobs.Sum(png) {
		t.Fatalf("attachment %+v", a)
	}
	if err := s.Blobs.Verify(a.SHA256); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, it.ID)
	if err != nil || got.Body != "" {
		t.Fatalf("body changed without insert: %q", got.Body)
	}

	b, err := s.Attach(ctx, it.ID, "/home/me/Notes [2026].zip", strings.NewReader("PK\x03\x04"), true)
	if err != nil {
		t.Fatal(err)
	}
	got, _ = s.Get(ctx, it.ID)
	if want := `[Notes \[2026\].zip](attachment:` + b.ID + `)`; got.Body != want {
		t.Fatalf("body %q, want %q", got.Body, want)
	}
	if b.Filename != "Notes [2026].zip" {
		t.Fatalf("filename %q", b.Filename)
	}
	list, err := s.Attachments(ctx, it.ID)
	if err != nil || len(list) != 2 || list[0].ID != a.ID {
		t.Fatalf("Attachments = %v, %v", list, err)
	}
	if err := s.RemoveAttachment(ctx, a.ID, false); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.Attachments(ctx, it.ID); len(list) != 1 {
		t.Fatalf("after remove: %d", len(list))
	}
}

func TestAttachRefusals(t *testing.T) {
	s := withBlobs(t, newService(t), 10)
	it := create(t, s, model.TypeNote, "Trip")
	cases := []struct {
		name   string
		svc    *Service
		item   string
		file   string
		data   string
		target any
	}{
		{"too large", s, it.ID, "big.bin", "01234567890", new(*TooLargeError)},
		{"no item", s, model.NewID(), "a.png", "x", &store.ErrNotFound},
		{"bad name", s, it.ID, "..", "x", new(*model.ValidationError)},
		{"no blob store", newService(t), it.ID, "a.png", "x", &ErrNoBlobStore},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := c.svc.Attach(ctx, c.item, c.file, strings.NewReader(c.data), true)
			ok := false
			switch tgt := c.target.(type) {
			case *error:
				ok = errors.Is(err, *tgt)
			default:
				ok = errors.As(err, tgt)
			}
			if !ok {
				t.Fatalf("Attach = %v", err)
			}
		})
	}
	if n, _ := s.DB.Attachments(ctx); len(n) != 0 {
		t.Fatalf("%d attachments written", len(n))
	}
	got, _ := s.Get(ctx, it.ID)
	if got.Body != "" {
		t.Fatalf("body changed: %q", got.Body)
	}
}

func TestAttachFile(t *testing.T) {
	s := withBlobs(t, newService(t), 0)
	it := create(t, s, model.TypeNote, "Trip")
	p := filepath.Join(t.TempDir(), "photo.JPG")
	os.WriteFile(p, []byte("jpeg"), 0o600)
	a, err := s.AttachFile(ctx, it.ID, p, true)
	if err != nil || a.Filename != "photo.JPG" || a.MIME != "image/jpeg" {
		t.Fatalf("AttachFile = %+v, %v", a, err)
	}
	got, _ := s.Get(ctx, it.ID)
	if got.Body != "![photo.JPG](attachment:"+a.ID+")" {
		t.Fatalf("body %q", got.Body)
	}
	if _, err := s.AttachFile(ctx, it.ID, t.TempDir(), false); err == nil {
		t.Fatal("attached a directory")
	}
}

func TestResolveAttachment(t *testing.T) {
	s := withBlobs(t, newService(t), 0)
	it := create(t, s, model.TypeNote, "Trip")
	a, _ := s.Attach(ctx, it.ID, "a.txt", strings.NewReader("a"), false)
	b, _ := s.Attach(ctx, it.ID, "b.txt", strings.NewReader("b"), false)
	common := 0
	for common < len(a.ID) && a.ID[common] == b.ID[common] {
		common++
	}
	cases := []struct {
		ref  string
		want string
		err  any
	}{
		{a.ID, a.ID, nil},
		{strings.ToLower(a.ID), a.ID, nil},
		{a.ID[:common+1], a.ID, nil},
		{a.ID[:max(common, 4)], "", new(*AmbiguousAttachmentError)},
		{"abc", "", &ErrNotFound},
		{"ZZZZZZ", "", &ErrNotFound},
	}
	for _, c := range cases {
		got, err := s.ResolveAttachment(ctx, c.ref)
		switch tgt := c.err.(type) {
		case nil:
			if err != nil || got.ID != c.want {
				t.Errorf("%q: %v, %v", c.ref, got, err)
			}
		case *error:
			if !errors.Is(err, *tgt) {
				t.Errorf("%q: %v", c.ref, err)
			}
		default:
			if !errors.As(err, tgt) {
				t.Errorf("%q: %v", c.ref, err)
			}
		}
	}
}

func TestDetectMIME(t *testing.T) {
	cases := []struct{ name, head, want string }{
		{"a.PNG", "", "image/png"},
		{"a.svg", "", "image/svg+xml"},
		{"recording.weba", "", "audio/webm"},
		{"part.STL", "solid part", "model/stl"},
		{"noext", "%PDF-1.7", "application/pdf"},
		{"noext", "\x89PNG\r\n\x1a\n", "image/png"},
		{"a.unknown", "hello", "text/plain; charset=utf-8"},
		{"a.unknown", "\x00\x01\x02", "application/octet-stream"},
	}
	for _, c := range cases {
		if got := DetectMIME(c.name, []byte(c.head)); got != c.want {
			t.Errorf("DetectMIME(%q, %q) = %q, want %q", c.name, c.head, got, c.want)
		}
	}
}

func TestReference(t *testing.T) {
	a := &model.Attachment{ID: "01ABC", Filename: "a_b*c.png", MIME: "image/png"}
	if got := Reference(a); got != `![a\_b\*c.png](attachment:01ABC)` {
		t.Errorf("Reference = %q", got)
	}
	for mt, want := range map[string]string{
		"audio/mpeg":                              "{{< attachment 01ABC >}}",
		"video/webm":                              "{{< attachment 01ABC >}}",
		"application/pdf":                         "{{< attachment 01ABC >}}",
		"text/csv; charset=utf-8":                 "{{< attachment 01ABC >}}",
		"text/plain; charset=utf-8":               "{{< attachment 01ABC >}}",
		"application/zip":                         "[x](attachment:01ABC)",
		"application/vnd.oasis.opendocument.text": "{{< attachment 01ABC >}}", // decision 0057
		"application/msword":                      "[x](attachment:01ABC)",    // .doc: not read
		"application/vnd.ms-excel":                "{{< attachment 01ABC >}}", // .xls: a sheet
		"image/svg+xml":                           "{{< attachment 01ABC >}}", // rendered as an image (decision 0058)
		"text/html":                               "{{< attachment 01ABC >}}",
	} {
		if got := Reference(&model.Attachment{ID: "01ABC", Filename: "x", MIME: mt}); got != want {
			t.Errorf("Reference(%s) = %q, want %q", mt, got, want)
		}
	}
	// 3D models get the model viewer, also when stored with a generic type.
	for _, a := range []*model.Attachment{
		{ID: "01ABC", Filename: "bracket.stl", MIME: "model/stl"},
		{ID: "01ABC", Filename: "gear.STL", MIME: "application/octet-stream"},
	} {
		if got := Reference(a); got != "{{< attachment 01ABC >}}" {
			t.Errorf("Reference(%s, %s) = %q", a.Filename, a.MIME, got)
		}
	}
	cases := []struct{ body, want string }{
		{"", "[x](attachment:01ABC)"},
		{"text\n\n\n", "text\n\n[x](attachment:01ABC)"},
	}
	for _, c := range cases {
		got := AppendReference(c.body, &model.Attachment{ID: "01ABC", Filename: "x", MIME: "application/zip"})
		if got != c.want {
			t.Errorf("AppendReference(%q) = %q, want %q", c.body, got, c.want)
		}
	}
}

// An edited sketch takes the old one's place (decision 0059): a new
// attachment, its ID in the body where the old one was, the old one gone,
// in one transaction.
func TestReplaceAttachment(t *testing.T) {
	s := withBlobs(t, newService(t), 0)
	it := create(t, s, model.TypeNote, "Drawings")
	old, err := s.Attach(ctx, it.ID, "sketch.svg", strings.NewReader("<svg>1</svg>"), true)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := s.Attach(ctx, it.ID, "other.svg", strings.NewReader("<svg>2</svg>"), true)
	n, err := s.ReplaceAttachment(ctx, old.ID, "sketch.svg", strings.NewReader("<svg>1b</svg>"))
	if err != nil {
		t.Fatal(err)
	}
	if n.ID == old.ID || n.OwnerID != it.ID || n.MIME != "image/svg+xml" || n.SHA256 != blobs.Sum([]byte("<svg>1b</svg>")) {
		t.Fatalf("new %+v", n)
	}
	got, _ := s.Get(ctx, it.ID)
	want := "{{< attachment " + n.ID + " >}}\n\n{{< attachment " + other.ID + " >}}"
	if got.Body != want {
		t.Fatalf("body %q, want %q", got.Body, want)
	}
	if _, err := s.DB.Attachment(ctx, old.ID); err == nil {
		t.Error("old attachment still there")
	}
	list, _ := s.Attachments(ctx, it.ID)
	if len(list) != 2 {
		t.Errorf("attachments %d", len(list))
	}

	// Not referenced in the body: replaced all the same, body unchanged.
	loose, _ := s.Attach(ctx, it.ID, "loose.svg", strings.NewReader("<svg>3</svg>"), false)
	before, _ := s.Get(ctx, it.ID)
	if _, err := s.ReplaceAttachment(ctx, loose.ID, "loose.svg", strings.NewReader("<svg>3b</svg>")); err != nil {
		t.Fatal(err)
	}
	if after, _ := s.Get(ctx, it.ID); after.Body != before.Body {
		t.Errorf("body changed: %q", after.Body)
	}

	if _, err := s.ReplaceAttachment(ctx, old.ID, "x.svg", strings.NewReader("x")); err == nil {
		t.Error("replaced a deleted attachment")
	}
	if _, err := s.ReplaceAttachment(ctx, n.ID, " ", strings.NewReader("x")); err == nil {
		t.Error("empty name accepted")
	}
}

func TestRemoveAttachmentUnref(t *testing.T) {
	s := withBlobs(t, newService(t), 0)
	it := create(t, s, model.TypeNote, "Trip")
	var ids []string
	for _, name := range []string{"a.png", "b.png"} {
		a, err := s.Attach(ctx, it.ID, name, strings.NewReader("\x89PNG\r\n\x1a\n "+name), true)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}
	if err := s.RemoveAttachment(ctx, ids[0], true); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(ctx, it.ID)
	if want := "![b.png](attachment:" + ids[1] + ")"; got.Body != want {
		t.Fatalf("body %q, want %q", got.Body, want)
	}
	// Without unref the reference stays, as life attachment rm leaves it.
	if err := s.RemoveAttachment(ctx, ids[1], false); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, it.ID); !strings.Contains(got.Body, ids[1]) {
		t.Fatalf("body %q", got.Body)
	}
}

// Replacing an attachment changes every place that names it: links in other
// items, code, and cover pictures (decision 0144).
func TestReplaceAttachmentEverywhere(t *testing.T) {
	s := withBlobs(t, newService(t), 0)
	owner := create(t, s, model.TypeArticle, "Owner")
	a, err := s.Attach(ctx, owner.ID, "a.png", strings.NewReader("\x89PNG\r\n\x1a\n1"), true)
	if err != nil {
		t.Fatal(err)
	}
	owner, _ = s.Get(ctx, owner.ID)
	owner.Meta.(model.WebMeta).Web().Cover = a.ID
	if err := s.Save(ctx, owner, ""); err != nil {
		t.Fatal(err)
	}
	other := create(t, s, model.TypeNote, "Other")
	other.Body = "[a](attachment:" + a.ID + ")\n\n{{< image " + a.ID + " >}}\n\n`" + a.ID + "`\n"
	if err := s.Save(ctx, other, ""); err != nil {
		t.Fatal(err)
	}
	plain := create(t, s, model.TypeNote, "Plain")

	n, err := s.ReplaceAttachment(ctx, a.ID, "a.png", strings.NewReader("\x89PNG\r\n\x1a\n2"))
	if err != nil {
		t.Fatal(err)
	}
	owner, _ = s.Get(ctx, owner.ID)
	got, _ := s.Get(ctx, other.ID)
	if c := owner.Meta.(model.WebMeta).Web().Cover; c != n.ID {
		t.Errorf("cover %s, want %s", c, n.ID)
	}
	if strings.Contains(owner.Body, a.ID) || strings.Count(got.Body, n.ID) != 3 || strings.Contains(got.Body, a.ID) {
		t.Errorf("bodies %q, %q", owner.Body, got.Body)
	}
	if p, _ := s.Get(ctx, plain.ID); !p.Updated.Equal(plain.Updated.Time) {
		t.Error("changed an item that does not name it")
	}

	// Deleting it with its references clears the owner's cover too.
	if err := s.RemoveAttachment(ctx, n.ID, true); err != nil {
		t.Fatal(err)
	}
	owner, _ = s.Get(ctx, owner.ID)
	if owner.Meta.(model.WebMeta).Web().Cover != "" || strings.Contains(owner.Body, n.ID) {
		t.Errorf("after delete: %+v %q", owner.Meta, owner.Body)
	}
}

func TestReferenced(t *testing.T) {
	s := withBlobs(t, newService(t), 0)
	it := create(t, s, model.TypeArticle, "One")
	other := create(t, s, model.TypeNote, "Two")
	var list []*model.Attachment
	for _, name := range []string{"linked", "cover", "other", "code", "loose"} {
		a, err := s.Attach(ctx, it.ID, name+".txt", strings.NewReader(name), false)
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, a)
	}
	it, _ = s.Get(ctx, it.ID)
	it.Body = "{{< attachment " + list[0].ID + " >}}\n\n`attachment:" + list[3].ID + "`\n"
	it.Meta.(model.WebMeta).Web().Cover = list[1].ID
	other.Body = "[x](attachment:" + list[2].ID + ")"
	for _, x := range []*model.Item{it, other} {
		if err := s.Save(ctx, x, ""); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Referenced(ctx, list)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, true, true, false, false} {
		if got[list[i].ID] != want {
			t.Errorf("%s referenced = %v, want %v", list[i].Filename, got[list[i].ID], want)
		}
	}
}
