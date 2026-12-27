package services

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pngBytes = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"

func get(t *testing.T, h http.Handler, method, path string) *http.Response {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec.Result()
}

func TestAttachmentServices(t *testing.T) {
	var opened []string
	a, _ := newApp(t, newEnv(t), func(o *Options) {
		o.OpenFile = func(p string) error { opened = append(opened, p); return nil }
	})
	it := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Trip"}))
	dir := t.TempDir()
	p := filepath.Join(dir, "plan.pdf")
	os.WriteFile(p, []byte("%PDF-1.7 plan"), 0o600)

	before := outboxSeq(t, a)
	pdf := must[*Attachment](t)(a.Items.Attach(it.ID, p, true))
	if pdf.MIME != "application/pdf" || !pdf.Inline || !pdf.Local || pdf.URL != "/attachment/"+pdf.ID {
		t.Fatalf("attach: %+v", pdf)
	}
	if outboxSeq(t, a) <= before {
		t.Fatal("no outbox row")
	}
	got := must[*Item](t)(a.Items.Get(it.ID))
	if !strings.Contains(got.Body, pdf.Reference) {
		t.Fatalf("body %q lacks %q", got.Body, pdf.Reference)
	}

	img := must[*Attachment](t)(a.Items.AttachData(it.ID, "", base64.StdEncoding.EncodeToString([]byte(pngBytes)), false))
	if img.Filename != "pasted.png" || img.MIME != "image/png" || !strings.HasPrefix(img.Reference, "![pasted.png]") {
		t.Fatalf("paste: %+v", img)
	}
	if _, err := a.Items.AttachData(it.ID, "x.png", "not base64!", false); err == nil {
		t.Fatal("bad base64 accepted")
	}
	if got := must[*Item](t)(a.Items.Get(it.ID)); strings.Contains(got.Body, img.Reference) {
		t.Fatalf("pasted reference added to the body %q", got.Body)
	}
	// Picked on the phone: the reference goes at the end of the body.
	picked := must[*Attachment](t)(a.Items.AttachData(it.ID, "photo.png", base64.StdEncoding.EncodeToString([]byte(pngBytes+"p")), true))
	if got := must[*Item](t)(a.Items.Get(it.ID)); !strings.HasSuffix(strings.TrimSpace(got.Body), picked.Reference) {
		t.Fatalf("body %q does not end with %q", got.Body, picked.Reference)
	}
	if err := a.Items.RemoveAttachment(picked.ID); err != nil {
		t.Fatal(err)
	}
	if got := must[*Item](t)(a.Items.Get(it.ID)); got.Body != pdf.Reference {
		t.Fatalf("after remove: body %q, want %q", got.Body, pdf.Reference)
	}
	if got := a.Items.WithoutAttachment("a\n\n"+picked.Reference+"\n\nb\n", picked.ID); got != "a\n\nb\n" {
		t.Fatalf("WithoutAttachment: %q", got)
	}
	list := must[[]Attachment](t)(a.Items.Attachments(it.ID))
	if len(list) != 2 || list[0].ID != pdf.ID {
		t.Fatalf("list %+v", list)
	}

	if err := a.Items.OpenAttachment(img.ID); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || filepath.Base(opened[0]) != "pasted.png" {
		t.Fatalf("opened %v", opened)
	}
	dest := filepath.Join(dir, "saved.png")
	if err := a.Items.SaveAttachment(img.ID, dest); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); string(b) != pngBytes {
		t.Fatalf("saved %q", b)
	}

	must[struct{}](t)(struct{}{}, a.Items.RemoveAttachment(pdf.ID))
	if list := must[[]Attachment](t)(a.Items.Attachments(it.ID)); len(list) != 1 {
		t.Fatalf("after remove: %+v", list)
	}
}

func TestAttachmentHandler(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	it := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Trip"}))
	png := must[*Attachment](t)(a.Items.AttachData(it.ID, "map.png", base64.StdEncoding.EncodeToString([]byte(pngBytes)), false))
	svg := must[*Attachment](t)(a.Items.AttachData(it.ID, "x.svg", base64.StdEncoding.EncodeToString([]byte(`<svg onload="alert(1)"/>`)), false))
	html := must[*Attachment](t)(a.Items.AttachData(it.ID, "page.html", base64.StdEncoding.EncodeToString([]byte(`<script>x</script>`)), false))
	gone := must[*Attachment](t)(a.Items.AttachData(it.ID, "gone.png", base64.StdEncoding.EncodeToString([]byte(pngBytes+"x")), false))
	must[struct{}](t)(struct{}{}, a.Items.RemoveAttachment(gone.ID))
	h := a.AttachmentHandler()

	cases := []struct {
		name, method, path string
		status             int
		ctype, disposition string
	}{
		{"image inline", "GET", png.URL, 200, "image/png", "inline; filename*=UTF-8''map.png"},
		{"head", "HEAD", png.URL, 200, "image/png", "inline"},
		{"svg is a download", "GET", svg.URL, 200, "application/octet-stream", "attachment; filename*=UTF-8''x.svg"},
		{"html is a download", "GET", html.URL, 200, "application/octet-stream", "attachment"},
		{"deleted", "GET", gone.URL, 404, "", ""},
		{"not an id", "GET", "/attachment/../../etc/passwd", 404, "", ""},
		{"unknown", "GET", "/attachment/01JD7Q00000000000000000000", 404, "", ""},
		{"post", "POST", png.URL, 405, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := get(t, h, c.method, c.path)
			if r.StatusCode != c.status {
				t.Fatalf("status %d, want %d", r.StatusCode, c.status)
			}
			if r.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(r.Header.Get("Content-Security-Policy"), "sandbox") {
				t.Fatalf("missing safety headers: %v", r.Header)
			}
			if c.status != 200 {
				return
			}
			if got := r.Header.Get("Content-Type"); got != c.ctype {
				t.Errorf("Content-Type %q, want %q", got, c.ctype)
			}
			if got := r.Header.Get("Content-Disposition"); !strings.HasPrefix(got, c.disposition) {
				t.Errorf("Content-Disposition %q, want %q…", got, c.disposition)
			}
		})
	}
	b, _ := io.ReadAll(get(t, h, "GET", png.URL).Body)
	if string(b) != pngBytes {
		t.Fatalf("body %q", b)
	}
}

// A file attached on another device is downloaded when first shown; without
// a server it cannot be.
func TestAttachmentDownloadedWhenShown(t *testing.T) {
	srv := newServer(t)
	a, _ := newApp(t, newEnv(t), srv.withServer)
	b, _ := newApp(t, newEnv(t), srv.withServer)
	must[*SyncResult](t)(a.Settings.Pair(srv.srv.URL, srv.code(t), "laptop"))
	must[*SyncResult](t)(b.Settings.Pair(srv.srv.URL, srv.code(t), "desk"))
	it := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Trip"}))
	att := must[*Attachment](t)(a.Items.AttachData(it.ID, "map.png", base64.StdEncoding.EncodeToString([]byte(pngBytes)), false))
	if res := must[*SyncResult](t)(a.Sync.SyncNow(false)); res.State != StateIdle {
		t.Fatalf("a: %+v", res)
	}
	must[*SyncResult](t)(b.Sync.SyncNow(false))
	list := must[[]Attachment](t)(b.Items.Attachments(it.ID))
	if len(list) != 1 || list[0].Local {
		t.Fatalf("b before showing: %+v", list)
	}
	r := get(t, b.AttachmentHandler(), "GET", att.URL)
	if body, _ := io.ReadAll(r.Body); r.StatusCode != 200 || string(body) != pngBytes {
		t.Fatalf("b: %d %q", r.StatusCode, body)
	}
	if list := must[[]Attachment](t)(b.Items.Attachments(it.ID)); !list[0].Local {
		t.Fatal("not kept after download")
	}

	// Unpaired, with the file gone: a clear 404.
	must[int](t)(b.Settings.Unpair())
	os.Remove(b.c.Blobs.Path(must[string](t)(sumOf(b, att.ID))))
	r = get(t, b.AttachmentHandler(), "GET", att.URL)
	if body, _ := io.ReadAll(r.Body); r.StatusCode != 404 || !strings.Contains(string(body), "not paired") {
		t.Fatalf("unpaired: %d %q", r.StatusCode, body)
	}
	if err := b.Items.OpenAttachment(att.ID); err == nil || !strings.Contains(err.Error(), "not paired") {
		t.Fatalf("open unpaired: %v", err)
	}
}

func sumOf(a *App, id string) (string, error) {
	m, err := a.c.DB.Attachment(ctx, id)
	if err != nil {
		return "", err
	}
	return m.SHA256, nil
}

func TestFileView(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	it := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Trip"}))
	dir := t.TempDir()
	write := func(name, data string) string {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(data), 0o600)
		return p
	}
	cases := []struct {
		name, data, viewer string
	}{
		{"plan.pdf", "%PDF-1.7 plan", "pdf"},
		{"budget.csv", "a,b\n1,2\n", "sheet"},
		{"notes.txt", "hello", "text"},
		{"backup.zip", "PK\x03\x04zip", "file"},
	}
	for _, c := range cases {
		att := must[*Attachment](t)(a.Items.Attach(it.ID, write(c.name, c.data), false))
		v := must[*FileView](t)(a.Items.FileView(att.ID))
		if v.ID != att.ID || v.Filename != c.name || v.Viewer != c.viewer {
			t.Errorf("%s: %+v, want viewer %s", c.name, v, c.viewer)
		}
		// The same placeholder a body shows, with the file's link inside.
		if !strings.Contains(v.HTML, att.ID) || (c.viewer != "file" && (!strings.Contains(v.HTML, `data-kind="`+c.viewer+`"`) ||
			!strings.Contains(v.HTML, `data-args="height=100%25"`))) {
			t.Errorf("%s: html %s", c.name, v.HTML)
		}
	}
	if _, err := a.Items.FileView("01ARZ3NDEKTSV4RRFFQ69G5FAV"); err == nil {
		t.Error("unknown attachment shown")
	}
}
