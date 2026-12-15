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

	"life/core/shares"
	"life/core/sheet"
)

// filesApp is an app with a folder share "disk".
func filesApp(t *testing.T, mod func(*Options)) (*App, string) {
	t.Helper()
	e := newEnv(t)
	app, _ := newApp(t, e, func(o *Options) {
		o.Secrets = shares.Memory{}
		if mod != nil {
			mod(o)
		}
	})
	disk := t.TempDir()
	must[*SaveResult](t)(app.Shares.Save(shares.Share{Name: "disk", URL: disk}, "", false))
	return app, disk
}

func names(l *FileListing) string {
	var b []string
	for _, e := range l.Entries {
		n := e.Name
		if e.Dir {
			n += "/"
		}
		b = append(b, n)
	}
	return strings.Join(b, " ")
}

func TestFileService(t *testing.T) {
	app, disk := filesApp(t, nil)
	os.WriteFile(filepath.Join(disk, "b.txt"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(disk, "a.png"), []byte("\x89PNG"), 0o644)
	os.WriteFile(filepath.Join(disk, "z.xlsx"), []byte("sheet"), 0o644)
	os.WriteFile(filepath.Join(disk, "C.csv"), []byte("a,b"), 0o644)
	os.Mkdir(filepath.Join(disk, "photos"), 0o755)
	os.Mkdir(filepath.Join(disk, "Scans"), 0o755)

	l := must[*FileListing](t)(app.Files.List("disk", ""))
	if got := names(l); got != "photos/ Scans/ a.png b.txt C.csv z.xlsx" {
		t.Fatalf("list %q", got)
	}
	byName := map[string]FileEntry{}
	for _, e := range l.Entries {
		byName[e.Name] = e
	}
	if e := byName["a.png"]; e.Viewer != "image" || e.MIME != "image/png" || e.URL != "/sharefile/disk/a.png" || e.Path != "a.png" {
		t.Errorf("a.png %+v", e)
	}
	if e := byName["b.txt"]; e.Viewer != "text" || e.Size != 5 || e.Modified == "" {
		t.Errorf("b.txt %+v", e)
	}
	if e := byName["z.xlsx"]; e.Viewer != "sheet" {
		t.Errorf("z.xlsx %+v", e)
	}
	if e := byName["C.csv"]; e.Viewer != "sheet" || e.MIME != "text/csv" {
		t.Errorf("C.csv %+v", e)
	}
	if e := byName["photos"]; !e.Dir || e.URL != "" || e.Viewer != "" {
		t.Errorf("photos %+v", e)
	}

	if _, err := app.Files.List("disk", "../etc"); err == nil {
		t.Error("listed ..")
	}
	if _, err := app.Files.List("nas", ""); err == nil {
		t.Error("listed a share that is not there")
	}

	// Folders, names, uploads.
	must[*FileEntry](t)(app.Files.Mkdir("disk", "photos", "2026"))
	if _, err := app.Files.Mkdir("disk", "photos", "2026"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("mkdir twice: %v", err)
	}
	if _, err := app.Files.Mkdir("disk", "", "a/b"); err == nil {
		t.Error("made a folder with a slash in its name")
	}
	data := base64.StdEncoding.EncodeToString([]byte("sun"))
	up := must[*FileEntry](t)(app.Files.UploadData("disk", "photos/2026", "sun.jpg", data))
	if up.Path != "photos/2026/sun.jpg" || up.Size != 3 {
		t.Errorf("upload %+v", up)
	}
	up = must[*FileEntry](t)(app.Files.UploadData("disk", "photos/2026", "sun.jpg", data))
	if up.Name != "sun (2).jpg" {
		t.Errorf("second upload named %q", up.Name)
	}
	local := filepath.Join(t.TempDir(), "notes.md")
	os.WriteFile(local, []byte("# notes"), 0o644)
	ups := must[[]FileEntry](t)(app.Files.Upload("disk", "", []string{local}))
	if len(ups) != 1 || ups[0].Path != "notes.md" {
		t.Errorf("upload paths %+v", ups)
	}

	if _, err := app.Files.Rename("disk", "b.txt", "a.png"); err == nil {
		t.Error("renamed over a file")
	}
	ren := must[*FileEntry](t)(app.Files.Rename("disk", "b.txt", "c.txt"))
	if ren.Path != "c.txt" {
		t.Errorf("rename %+v", ren)
	}
	if _, err := os.Stat(filepath.Join(disk, "c.txt")); err != nil {
		t.Error(err)
	}

	// Save elsewhere and attach to an item.
	dest := filepath.Join(t.TempDir(), "out", "c.txt")
	if err := app.Files.Save("disk", "c.txt", dest); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "hello" {
		t.Errorf("saved %q", b)
	}
	if err := app.Files.Save("disk", "photos", dest); err == nil {
		t.Error("saved a folder")
	}
	it := must[*Item](t)(app.Items.Create(NewItem{Type: "memo", Title: "holiday"}))
	at := must[*Attachment](t)(app.Files.AttachTo(it.ID, "disk", "photos/2026/sun.jpg"))
	if at.Filename != "sun.jpg" || at.Size != 3 {
		t.Errorf("attached %+v", at)
	}
	got := must[*Item](t)(app.Items.Get(it.ID))
	if !strings.Contains(got.Body, at.ID) {
		t.Errorf("body without the reference: %q", got.Body)
	}

	// Delete a folder and all it holds.
	if err := app.Files.Remove("disk", ""); err == nil {
		t.Error("deleted the root")
	}
	if err := app.Files.Remove("disk", "photos"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(disk, "photos")); !os.IsNotExist(err) {
		t.Errorf("photos still there: %v", err)
	}
	if err := app.Files.Remove("disk", "photos"); err == nil {
		t.Error("deleted what was not there")
	}

	// A share saved again or forgotten drops its connection.
	if len(app.Files.conns) != 1 {
		t.Errorf("%d connections", len(app.Files.conns))
	}
	must[*SaveResult](t)(app.Shares.Save(shares.Share{Name: "disk", URL: disk}, "", true))
	if len(app.Files.conns) != 0 {
		t.Error("connection kept after the share changed")
	}
}

func TestFileServiceOpen(t *testing.T) {
	var opened string
	app, disk := filesApp(t, func(o *Options) {
		o.OpenFile = func(p string) error {
			opened = p
			return nil
		}
	})
	os.WriteFile(filepath.Join(disk, "plan.odt"), []byte("v1"), 0o644)
	if err := app.Files.Open("disk", "plan.odt"); err != nil {
		t.Fatal(err)
	}
	if filepath.Base(opened) != "plan.odt" {
		t.Fatalf("opened %q", opened)
	}
	// Opened again, it is copied again: the file may have changed.
	os.WriteFile(filepath.Join(disk, "plan.odt"), []byte("v2"), 0o644)
	if err := app.Files.Open("disk", "plan.odt"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(opened); string(b) != "v2" {
		t.Errorf("open copy %q", b)
	}

	phone, _ := filesApp(t, func(o *Options) { o.Platform = AndroidPlatform })
	if err := phone.Files.Open("disk", "plan.odt"); err != ErrNotOnPlatform {
		t.Errorf("phone open: %v", err)
	}
}

func TestShareFileHandler(t *testing.T) {
	app, disk := filesApp(t, nil)
	os.MkdirAll(filepath.Join(disk, "my photos"), 0o755)
	os.WriteFile(filepath.Join(disk, "my photos", "a b.png"), []byte("\x89PNG"), 0o644)
	os.WriteFile(filepath.Join(disk, "page.html"), []byte("<script>alert(1)</script>"), 0o644)
	h := app.ShareFileHandler()
	get := func(target string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
		return w
	}

	w := get(ShareFileURL("disk", "my photos/a b.png"))
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Body.String() != "\x89PNG" {
		t.Errorf("png: %d %q %q", w.Code, w.Header().Get("Content-Type"), w.Body.String())
	}
	if w.Header().Get("Content-Disposition") != "" || !strings.HasPrefix(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("png headers %v", w.Header())
	}
	// HTML could run script with the app's rights: a download.
	w = get("/sharefile/disk/page.html")
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/octet-stream" ||
		!strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("html: %d %v", w.Code, w.Header())
	}
	for _, bad := range []string{"/sharefile/disk/nothing.png", "/sharefile/nas/a.png", "/sharefile/disk/", "/sharefile/disk/%2e%2e/x"} {
		if w := get(bad); w.Code != http.StatusNotFound && w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	if w := get("/sharefile/disk/my%20photos"); w.Code != http.StatusBadRequest {
		t.Errorf("folder: %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/sharefile/disk/page.html", io.NopCloser(strings.NewReader(""))))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("post: %d", w.Code)
	}
}

func TestFileServiceViewers(t *testing.T) {
	app, disk := filesApp(t, nil)
	os.WriteFile(filepath.Join(disk, "plan.md"), []byte("# Plan\n\nSome **notes**.\n"), 0o644)
	os.WriteFile(filepath.Join(disk, "data.csv"), []byte("a,b\n1,2\n"), 0o644)
	os.WriteFile(filepath.Join(disk, "page.html"), []byte("<p>hi</p><script>alert(1)</script>"), 0o644)
	os.WriteFile(filepath.Join(disk, "notes.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(disk, "a.zip"), []byte("PK"), 0o644)

	byName := map[string]FileEntry{}
	for _, e := range must[*FileListing](t)(app.Files.List("disk", "")).Entries {
		byName[e.Name] = e
	}
	for name, want := range map[string]string{"plan.md": "render", "data.csv": "sheet", "page.html": "render", "notes.txt": "text", "a.zip": "file"} {
		if got := byName[name].Viewer; got != want {
			t.Errorf("%s: viewer %q, want %q", name, got, want)
		}
	}

	r := must[*Rendered](t)(app.Files.RenderFile("disk", "plan.md"))
	if !strings.Contains(r.HTML, "<strong>notes</strong>") || !strings.Contains(r.HTML, "Plan") {
		t.Errorf("markdown %q", r.HTML)
	}
	r = must[*Rendered](t)(app.Files.RenderFile("disk", "page.html"))
	if strings.Contains(r.HTML, "<script") || !strings.Contains(r.HTML, "hi") {
		t.Errorf("html %q", r.HTML)
	}
	if _, err := app.Files.RenderFile("disk", "notes.txt"); err == nil {
		t.Error("rendered a text file")
	}
	b := must[*sheet.Book](t)(app.Files.Sheet("disk", "data.csv", ""))
	if len(b.Rows) != 2 || b.Rows[1][1] != "2" {
		t.Errorf("sheet %+v", b.Rows)
	}
	if _, err := app.Files.Document("disk", "notes.txt"); err == nil {
		t.Error("read a text file as a document")
	}
	if _, err := app.Files.Sheet("disk", "nothing.csv", ""); err == nil {
		t.Error("read a file that is not there")
	}
}

// Moving inside a share (decision 0086).
func TestFileServiceMove(t *testing.T) {
	app, disk := filesApp(t, nil)
	os.MkdirAll(filepath.Join(disk, "docs", "old"), 0o755)
	os.MkdirAll(filepath.Join(disk, "photos"), 0o755)
	os.WriteFile(filepath.Join(disk, "a.txt"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(disk, "b.txt"), []byte("b"), 0o644)
	os.WriteFile(filepath.Join(disk, "docs", "b.txt"), []byte("other b"), 0o644)
	os.WriteFile(filepath.Join(disk, "photos", "sun.jpg"), []byte("sun"), 0o644)

	res := must[*MoveResult](t)(app.Files.Move("disk", []string{"a.txt", "b.txt", "photos", "docs/old", "a.txt"}, "docs"))
	if res.Moved != 2 || res.There != 1 || len(res.Exists) != 1 || res.Exists[0] != "b.txt" || len(res.Failed) != 0 {
		t.Fatalf("move %+v", res)
	}
	if len(res.Entries) != 2 || res.Entries[0].Path != "docs/a.txt" || res.Entries[1].Path != "docs/photos" || !res.Entries[1].Dir {
		t.Errorf("entries %+v", res.Entries)
	}
	if got, _ := os.ReadFile(filepath.Join(disk, "docs", "photos", "sun.jpg")); string(got) != "sun" {
		t.Error("the folder did not move with what it holds")
	}
	if got, _ := os.ReadFile(filepath.Join(disk, "docs", "b.txt")); string(got) != "other b" {
		t.Error("a file was replaced")
	}
	if _, err := os.Stat(filepath.Join(disk, "b.txt")); err != nil {
		t.Error("a file that could not move is gone")
	}

	// Into itself, the root, outside the share, a file as the folder, a missing one.
	for _, c := range []struct {
		paths []string
		to    string
	}{
		{[]string{"docs"}, "docs/old"},
		{[]string{"docs"}, "docs"},
		{[]string{""}, "docs"},
		{[]string{"b.txt"}, "../x"},
		{[]string{"b.txt"}, "docs/a.txt"},
		{[]string{"b.txt"}, "nowhere"},
	} {
		if _, err := app.Files.Move("disk", c.paths, c.to); err == nil {
			t.Errorf("moved %v to %q", c.paths, c.to)
		}
	}
	res = must[*MoveResult](t)(app.Files.Move("disk", []string{"gone.txt"}, "docs"))
	if res.Moved != 0 || len(res.Failed) != 1 || res.Failed[0].Path != "gone.txt" {
		t.Errorf("missing file %+v", res)
	}
	// Up to the root.
	res = must[*MoveResult](t)(app.Files.Move("disk", []string{"docs/old"}, ""))
	if res.Moved != 1 || res.Entries[0].Path != "old" {
		t.Errorf("to the root %+v", res)
	}
}
