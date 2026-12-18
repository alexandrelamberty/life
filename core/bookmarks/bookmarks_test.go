package bookmarks

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/oklog/ulid/v2"

	"life/core/items"
	"life/core/model"
	"life/core/store"
)

var ctx = context.Background()

type got struct {
	Title, URL, Folder, Tags, Desc string
}

func summary(bms []Bookmark) []got {
	var out []got
	for _, b := range bms {
		out = append(out, got{b.Title, b.URL, strings.Join(b.Folder, " > "), strings.Join(b.Tags, ","), b.Description})
	}
	return out
}

func check(t *testing.T, name string, bms []Bookmark, want []got) {
	t.Helper()
	if g := summary(bms); !reflect.DeepEqual(g, want) {
		t.Errorf("%s:\n got %+v\nwant %+v", name, g, want)
	}
}

const chromiumFile = `{
  "checksum": "x", "version": 1,
  "roots": {
    "bookmark_bar": {"type": "folder", "name": "Bookmarks bar", "children": [
      {"type": "url", "name": "Go", "url": "https://go.dev/", "date_added": "13379000000000000"},
      {"type": "folder", "name": "Dev / Tools", "children": [
        {"type": "url", "name": "Delve", "url": "https://github.com/go-delve/delve", "date_added": "0"}
      ]}
    ]},
    "other": {"type": "folder", "name": "Autres favoris", "children": [
      {"type": "url", "name": "LWN", "url": "https://lwn.net/"}
    ]},
    "synced": {"type": "folder", "name": "Mobile bookmarks", "children": [
      {"type": "url", "name": "Smart", "url": "place:sort=8"}
    ]}
  }
}`

func TestReadChromium(t *testing.T) {
	bms, err := ReadChromium(strings.NewReader(chromiumFile))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "chromium", bms, []got{
		{"Go", "https://go.dev/", "Toolbar", "", ""},
		{"Delve", "https://github.com/go-delve/delve", "Toolbar > Dev - Tools", "", ""},
		{"LWN", "https://lwn.net/", "Other", "", ""},
	})
	if want := time.Date(2024, 12, 18, 12, 53, 20, 0, time.UTC); !bms[0].Added.Equal(want) {
		t.Errorf("added %v, want %v", bms[0].Added, want)
	}
	if !bms[1].Added.IsZero() {
		t.Errorf("date 0 gave %v", bms[1].Added)
	}
	for _, bad := range []string{`{}`, `not json`, `{"roots": {"bookmark_bar": 3}}`} {
		if _, err := ReadChromium(strings.NewReader(bad)); err == nil {
			t.Errorf("%s read", bad)
		}
	}
}

// makePlaces writes a places.sqlite with Firefox's roots, a folder, tags, a
// separator and a place: query, in WAL mode and still open, so its newest
// rows are only in the -wal file.
func makePlaces(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "places.sqlite")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=wal_autocheckpoint(0)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`CREATE TABLE moz_places (id INTEGER PRIMARY KEY, url LONGVARCHAR, title LONGVARCHAR)`)
	exec(`CREATE TABLE moz_bookmarks (id INTEGER PRIMARY KEY, type INTEGER, fk INTEGER DEFAULT NULL, parent INTEGER,
		position INTEGER, title LONGVARCHAR, keyword_id INTEGER, folder_type TEXT, dateAdded INTEGER, lastModified INTEGER,
		guid TEXT)`)
	places := []struct {
		id  int
		url string
	}{{1, "https://go.dev/"}, {2, "https://pkg.go.dev/"}, {3, "place:sort=8&maxResults=10"}, {4, "javascript:alert(1)"}}
	for _, p := range places {
		exec(`INSERT INTO moz_places (id, url) VALUES (?, ?)`, p.id, p.url)
	}
	const us = 1734000000000000
	rows := []struct {
		id, typ, fk, parent, pos int
		title, guid              string
	}{
		{1, 2, 0, 0, 0, "", ffRoot},
		{2, 2, 0, 1, 0, "Menu des marque-pages", ffMenu},
		{3, 2, 0, 1, 1, "Barre personnelle", ffToolbar},
		{4, 2, 0, 1, 2, "Étiquettes", ffTags},
		{5, 2, 0, 1, 3, "Autres marque-pages", ffOther},
		{6, 2, 0, 1, 4, "Marque-pages mobiles", ffMobile},
		{10, 1, 1, 3, 1, "Go", "g1"},
		{11, 2, 0, 3, 0, "Dev", "d1"},
		{12, 1, 2, 11, 0, "", "g2"},
		{13, 3, 0, 11, 1, "", "s1"},
		{14, 1, 3, 2, 0, "Most visited", "q1"},
		{15, 1, 4, 5, 0, "Title", "j1"},
		{20, 2, 0, 4, 0, "go", "t1"},
		{21, 1, 1, 20, 0, "", "t2"},
		{22, 2, 0, 4, 1, "Lang", "t3"},
		{23, 1, 1, 22, 0, "", "t4"},
	}
	for _, r := range rows {
		var fk any
		if r.fk != 0 {
			fk = r.fk
		}
		exec(`INSERT INTO moz_bookmarks (id, type, fk, parent, position, title, dateAdded, lastModified, guid)
			VALUES (?,?,?,?,?,?,?,?,?)`, r.id, r.typ, fk, r.parent, r.pos, r.title, us, us+1000000, r.guid)
	}
	if _, err := os.Stat(path + "-wal"); err != nil {
		t.Fatalf("no -wal file: %v", err)
	}
	return path
}

func TestReadFirefox(t *testing.T) {
	path := makePlaces(t, t.TempDir())
	bms, err := ReadFirefox(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	check(t, "firefox", bms, []got{
		{"", "https://pkg.go.dev/", "Toolbar > Dev", "", ""},
		{"Go", "https://go.dev/", "Toolbar", "go,Lang", ""},
		{"Title", "javascript:alert(1)", "Other", "", ""},
	})
	if want := time.UnixMicro(1734000000000000).UTC(); !bms[1].Added.Equal(want) || !bms[1].Modified.Equal(want.Add(time.Second)) {
		t.Errorf("times %v %v", bms[1].Added, bms[1].Modified)
	}
	if _, err := ReadFirefox(ctx, filepath.Join(t.TempDir(), "none.sqlite")); err == nil {
		t.Error("a missing file read")
	}
	// ReadFile tells a places database by its header.
	if bms2, err := ReadFile(ctx, path); err != nil || len(bms2) != 3 {
		t.Errorf("ReadFile: %d, %v", len(bms2), err)
	}
}

const firefoxHTML = `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<!-- This is an automatically generated file. -->
<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'self'">
<TITLE>Bookmarks</TITLE>
<H1>Bookmarks Menu</H1>

<DL><p>
    <DT><A HREF="https://lwn.net/" ADD_DATE="1700000000" LAST_MODIFIED="1700000100" TAGS="news,linux">LWN.net</A>
    <DD>Linux news &amp; more
    <DT><H3 ADD_DATE="1700000000">Recipes</H3>
    <DD>A folder description
    <DL><p>
        <DT><A HREF="https://example.org/bread" ADD_DATE="1700000000000000">Bread</A>
    </DL><p>
    <DT><H3 ADD_DATE="1" PERSONAL_TOOLBAR_FOLDER="true">Bookmarks Toolbar</H3>
    <DL><p>
        <DT><A HREF="https://go.dev/">Go</A>
        <DT><A HREF="place:sort=8">Most Visited</A>
        <HR>
    </DL><p>
    <DT><H3 UNFILED_BOOKMARKS_FOLDER="true">Other Bookmarks</H3>
    <DL><p>
        <DT><A HREF="https://pkg.go.dev/">pkg.go.dev</A>
    </DL><p>
</DL>
`

const handHTML = `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<DL>
<DT><H3>Dev</H3>
<DL><DT><A HREF="https://go.dev/">Go</A></DL>
<DT><A href="https://lwn.net/">LWN</a>
</DL>`

func TestReadHTML(t *testing.T) {
	bms, err := ReadHTML(strings.NewReader(firefoxHTML))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "firefox export", bms, []got{
		{"LWN.net", "https://lwn.net/", "Menu", "news,linux", "Linux news & more"},
		{"Bread", "https://example.org/bread", "Menu > Recipes", "", ""},
		{"Go", "https://go.dev/", "Toolbar", "", ""},
		{"pkg.go.dev", "https://pkg.go.dev/", "Other", "", ""},
	})
	if want := time.Unix(1700000000, 0).UTC(); !bms[0].Added.Equal(want) || !bms[1].Added.Equal(want) {
		t.Errorf("added %v %v (seconds and microseconds)", bms[0].Added, bms[1].Added)
	}
	bms, err = ReadHTML(strings.NewReader(handHTML))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "hand-made", bms, []got{
		{"Go", "https://go.dev/", "Dev", "", ""},
		{"LWN", "https://lwn.net/", "", "", ""},
	})
	if _, err := ReadHTML(strings.NewReader("just text")); err == nil {
		t.Error("plain text read as bookmarks")
	}
}

func TestWriteHTMLRoundTrip(t *testing.T) {
	added := time.Unix(1700000000, 0).UTC()
	in := []Bookmark{
		{Title: "Go <docs>", URL: "https://go.dev/doc?a=1&b=2", Folder: []string{RootToolbar, "Dev"}, Tags: []string{"go", "docs"}, Added: added, Modified: added},
		{Title: "LWN", URL: "https://lwn.net/", Folder: []string{RootMenu}, Description: "News\nweekly", Added: added, Modified: added},
		{Title: "Bread", URL: "https://example.org/bread", Folder: []string{RootMenu, "Recipes"}, Added: added, Modified: added},
		{Title: "pkg", URL: "https://pkg.go.dev/", Folder: []string{RootOther}, Added: added, Modified: added},
		{Title: "Dev 2", URL: "https://go.dev/blog", Folder: []string{RootToolbar, "Dev"}, Added: added, Modified: added},
	}
	var buf bytes.Buffer
	if err := WriteHTML(&buf, in); err != nil {
		t.Fatal(err)
	}
	out, err := ReadHTML(&buf)
	if err != nil {
		t.Fatal(err)
	}
	want := []got{
		{"Go <docs>", "https://go.dev/doc?a=1&b=2", "Toolbar > Dev", "go,docs", ""},
		{"Dev 2", "https://go.dev/blog", "Toolbar > Dev", "", ""},
		{"pkg", "https://pkg.go.dev/", "Other", "", ""},
		{"LWN", "https://lwn.net/", "Menu", "", "News weekly"},
		{"Bread", "https://example.org/bread", "Menu > Recipes", "", ""},
	}
	check(t, "round trip", out, want)
	for _, b := range out {
		if !b.Added.Equal(added) {
			t.Errorf("%s: added %v", b.Title, b.Added)
		}
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProfiles(t *testing.T) {
	home := t.TempDir()
	ff := filepath.Join(home, ".mozilla", "firefox")
	write(t, filepath.Join(ff, "profiles.ini"), `[Profile1]
Name=default
IsRelative=1
Path=abc.default
Default=1

[Profile0]
Name=default-release
IsRelative=1
Path=xyz.default-release

[Profile2]
Name=no places
IsRelative=1
Path=empty.profile

[Install4F96D1932A9F858E]
Default=xyz.default-release
Locked=1
`)
	write(t, filepath.Join(ff, "abc.default", "places.sqlite"), "")
	write(t, filepath.Join(ff, "xyz.default-release", "places.sqlite"), "")
	// The XDG folder is a link to the same profiles: listed once. (Windows
	// needs a privilege for links, and keeps no profiles there anyway.)
	if runtime.GOOS != "windows" {
		if err := os.MkdirAll(filepath.Join(home, ".config", "mozilla"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(ff, filepath.Join(home, ".config", "mozilla", "firefox")); err != nil {
			t.Fatal(err)
		}
	}
	br := filepath.Join(home, ".var", "app", "com.brave.Browser", "config", "BraveSoftware", "Brave-Browser")
	write(t, filepath.Join(br, "Local State"), `{"profile": {"info_cache": {"Default": {"name": "Personal"}, "Profile 2": {"name": "Work"}}, "last_used": "Profile 2"}}`)
	write(t, filepath.Join(br, "Default", "Bookmarks"), chromiumFile)
	write(t, filepath.Join(br, "Profile 2", "Bookmarks"), chromiumFile)
	write(t, filepath.Join(br, "System Profile", "Preferences"), "{}")

	var lines []string
	for _, p := range Profiles(Env{OS: "linux", Home: home}) {
		lines = append(lines, fmt.Sprintf("%s|%s|%v|%s|%s", p.Browser.ID, p.Name, p.Default, p.Install, filepath.Base(p.File)))
	}
	want := []string{
		"firefox|default-release|true|system|places.sqlite",
		"firefox|default|false|system|places.sqlite",
		"brave|Work|true|flatpak|Bookmarks",
		"brave|Personal|false|flatpak|Bookmarks",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("profiles:\n got %q\nwant %q", lines, want)
	}

	// Windows keeps them under %APPDATA% and %LOCALAPPDATA%.
	app, local := filepath.Join(home, "Roaming"), filepath.Join(home, "Local")
	write(t, filepath.Join(app, "Mozilla", "Firefox", "profiles.ini"), "[Profile0]\nName=main\nIsRelative=1\nPath=Profiles/p.main\n")
	write(t, filepath.Join(app, "Mozilla", "Firefox", "Profiles", "p.main", "places.sqlite"), "")
	write(t, filepath.Join(local, "Microsoft", "Edge", "User Data", "Default", "Bookmarks"), chromiumFile)
	lines = nil
	for _, p := range Profiles(Env{OS: "windows", Home: home, AppData: app, LocalAppData: local}) {
		lines = append(lines, fmt.Sprintf("%s|%s|%v", p.Browser.ID, p.Name, p.Default))
	}
	if want := []string{"firefox|main|true", "edge|Default|true"}; !reflect.DeepEqual(lines, want) {
		t.Errorf("windows profiles %q, want %q", lines, want)
	}
	if ps := Profiles(Env{OS: "darwin", Home: home}); len(ps) != 0 {
		t.Errorf("macOS profiles %v", ps)
	}
}

func TestDefaultBrowserNames(t *testing.T) {
	desktop := map[string]string{
		"firefox-esr.desktop\n": "firefox", "org.mozilla.firefox.desktop": "firefox", "google-chrome.desktop": "chrome",
		"com.google.Chrome.desktop": "chrome", "chromium.desktop": "chromium", "org.chromium.Chromium.desktop": "chromium",
		"brave-browser.desktop": "brave", "microsoft-edge.desktop": "edge", "vivaldi-stable.desktop": "vivaldi",
		"org.qutebrowser.qutebrowser.desktop": "", "": "",
	}
	for in, want := range desktop {
		if got := BrowserFromDesktopID(in); got != want {
			t.Errorf("BrowserFromDesktopID(%q) = %q, want %q", in, got, want)
		}
	}
	prog := map[string]string{
		"FirefoxURL-308046B0AF4A39CB": "firefox", "ChromeHTML": "chrome", "ChromiumHTM": "chromium", "BraveHTML": "brave",
		"MSEdgeHTM": "edge", "VivaldiHTM.ABCDEF": "vivaldi", "IE.HTTP": "",
	}
	for in, want := range prog {
		if got := BrowserFromProgID(in); got != want {
			t.Errorf("BrowserFromProgID(%q) = %q, want %q", in, got, want)
		}
	}
	mime := "[Added Associations]\nx-scheme-handler/http=chromium.desktop;\n\n[Default Applications]\ntext/html=firefox-esr.desktop\nx-scheme-handler/http=brave-browser.desktop;firefox-esr.desktop;\n"
	if got := browserFromMimeapps(mime); got != "brave" {
		t.Errorf("mimeapps: %q", got)
	}
}

func TestPlan(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	deep := make([]string, 40)
	for i := range deep {
		deep[i] = fmt.Sprintf("level %02d", i)
	}
	bms := []Bookmark{
		{Title: "Go  docs", URL: "https://go.dev/doc", Folder: []string{RootToolbar, "Dev/Go"}, Tags: []string{"Go"}, Added: past},
		{Title: "again", URL: "http://www.go.dev/doc/?utm_source=x", Folder: []string{RootMenu}},
		{Title: "saved", URL: "https://lwn.net"},
		{Title: "", URL: "javascript:void(0)", Added: now.Add(time.Hour)},
		{Title: "bad", URL: "go.dev/x"},
		{Title: "deep", URL: "https://deep.example/", Folder: deep, Description: " notes "},
	}
	steps := plan(bms, map[string]string{items.URLKey("https://lwn.net/"): "01SAVED"}, now)
	var acts []string
	for _, s := range steps {
		acts = append(acts, string(s.Action))
	}
	if want := []string{"add", "duplicate", "exists", "add", "failed", "add"}; !reflect.DeepEqual(acts, want) {
		t.Fatalf("actions %v, want %v", acts, want)
	}
	first := steps[0].item
	m := first.Meta.(*model.BookmarkMeta)
	if first.Title != "Go docs" || m.Category != "Toolbar / Dev-Go" || m.Site != "https://go.dev" ||
		!reflect.DeepEqual(first.Tags, []string{"go"}) || !first.Created.Equal(past) {
		t.Errorf("first item %q %+v %v %v", first.Title, m, first.Tags, first.Created)
	}
	if got := ulid.MustParse(first.ID).Timestamp(); !got.Equal(past) {
		t.Errorf("ID time %v, want %v", got, past)
	}
	if steps[1].ID != first.ID || steps[2].ID != "01SAVED" {
		t.Errorf("duplicate points at %s, exists at %s", steps[1].ID, steps[2].ID)
	}
	js := steps[3].item
	if js.Title != "javascript:void(0)" || !js.Created.Equal(now) || js.Meta.(*model.BookmarkMeta).Site != "" {
		t.Errorf("bookmarklet %q %v %+v", js.Title, js.Created, js.Meta)
	}
	if !strings.Contains(steps[4].Detail, "absolute URL") {
		t.Errorf("failed detail %q", steps[4].Detail)
	}
	d := steps[5].item
	if c := d.Meta.(*model.BookmarkMeta).Category; len(c) > model.MaxCategory || !strings.HasPrefix(c, "level 00 / level 01") || d.Body != "notes" {
		t.Errorf("deep category %q (%d bytes), body %q", c, len(c), d.Body)
	}
}

func TestImport(t *testing.T) {
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := items.New(db, "inbox")
	bms, err := ReadChromium(strings.NewReader(chromiumFile))
	if err != nil {
		t.Fatal(err)
	}
	dry, err := Import(ctx, svc, bms, ImportOptions{DryRun: true})
	if err != nil || dry.Added != 3 {
		t.Fatalf("dry run %+v, %v", dry, err)
	}
	if n, _ := db.Items(ctx, store.ItemFilter{Type: model.TypeBookmark}); len(n) != 0 {
		t.Fatalf("dry run wrote %d items", len(n))
	}
	rep, err := Import(ctx, svc, bms, ImportOptions{Via: "import:brave"})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Added != 3 || rep.Notebook != DefaultNotebook {
		t.Errorf("report %+v", rep)
	}
	all, err := db.Items(ctx, store.ItemFilter{Type: model.TypeBookmark})
	if err != nil || len(all) != 3 {
		t.Fatalf("%d bookmarks, %v", len(all), err)
	}
	for _, it := range all {
		if via := it.Meta.(*model.BookmarkMeta).AddedVia; via != "import:brave" {
			t.Errorf("%s: added_via %q", it.Title, via)
		}
	}
	slug, _ := svc.CollectionSlug(ctx, all[0].CollectionID)
	if slug != DefaultNotebook {
		t.Errorf("notebook %q", slug)
	}
	ob, err := db.Outbox(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(ob) != 4 { // the notebook and three bookmarks
		t.Errorf("outbox has %d rows, want 4", len(ob))
	}
	again, err := Import(ctx, svc, bms, ImportOptions{Notebook: "other"})
	if err != nil || again.Added != 0 || again.Existing != 3 {
		t.Errorf("second import %+v, %v", again, err)
	}
	// Bookmark items back to a file: categories are folders again.
	var buf bytes.Buffer
	if err := WriteHTML(&buf, FromItems(all)); err != nil {
		t.Fatal(err)
	}
	back, err := ReadHTML(&buf)
	if err != nil || len(back) != 3 {
		t.Fatalf("read back %d, %v", len(back), err)
	}
}

func TestSave(t *testing.T) {
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := items.New(db, "inbox")
	slugOf := func(it *model.Item) string {
		t.Helper()
		c, err := db.Collection(ctx, it.CollectionID)
		if err != nil {
			t.Fatal(err)
		}
		return c.Slug
	}
	add := func(url, slug string) *model.Item {
		t.Helper()
		it, err := svc.NewItem(model.TypeBookmark)
		if err != nil {
			t.Fatal(err)
		}
		it.Meta.(*model.BookmarkMeta).URL, it.Title = url, url
		if err := Save(ctx, svc, it, slug); err != nil {
			t.Fatal(err)
		}
		return it
	}
	// No notebook named: bookmarks, made the first time, found after.
	a, b := add("https://go.dev/", ""), add("https://svelte.dev/", "")
	if slugOf(a) != DefaultNotebook || a.CollectionID != b.CollectionID {
		t.Errorf("default notebooks %s, %s", slugOf(a), slugOf(b))
	}
	// A notebook named is kept.
	if c := add("https://sqlite.org/", "inbox"); slugOf(c) != "inbox" {
		t.Errorf("named notebook %s", slugOf(c))
	}
	// A saved bookmark stays where it is.
	a.Title = "Go"
	if err := Save(ctx, svc, a, ""); err != nil || slugOf(a) != DefaultNotebook {
		t.Errorf("resave in %s, %v", slugOf(a), err)
	}
}

func TestSourceVia(t *testing.T) {
	ps := []Profile{
		{Browser: Browser{ID: "brave", Family: FamilyChromium}, File: "/home/u/.config/BraveSoftware/Brave-Browser/Default/Bookmarks"},
		{Browser: Browser{ID: "firefox", Family: FamilyFirefox}, File: "/home/u/.mozilla/firefox/x.default/places.sqlite"},
	}
	cases := map[string]string{
		"/home/u/.config/BraveSoftware/Brave-Browser/Default/Bookmarks": "import:brave",
		"/home/u/.mozilla/firefox/x.default/places.sqlite":              "import:firefox",
		"/tmp/copy/places.sqlite":                                       "import:firefox",
		`C:\Users\u\Desktop\Bookmarks`:                                  "import:chromium",
		"/home/u/bookmarks.html":                                        "import:file",
		"":                                                              "import:file",
	}
	for in, want := range cases {
		if got := SourceVia(in, ps); got != want {
			t.Errorf("SourceVia(%q) = %q, want %q", in, got, want)
		}
	}
}
