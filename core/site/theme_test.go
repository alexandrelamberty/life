package site

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"life/core/exportfmt"
)

func TestThemeName(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/user/hugo-theme-x":                            "hugo-theme-x",
		"https://github.com/user/hugo-theme-x.git/":                       "hugo-theme-x",
		"git@github.com:user/my-theme.git":                                "my-theme",
		"https://github.com/user/ananke/archive/refs/tags/v2.11.2.tar.gz": "ananke",
		"https://codeberg.org/u/t/archive/main.zip":                       "t",
		"/home/me/Downloads/Cool Theme.zip":                               "Cool-Theme",
		"theme.tgz":                                                       "theme",
		"./themes/local/":                                                 "local",
		"https://example.com/x.zip?token=1":                               "x",
		"..":                                                              "theme",
	} {
		if got := ThemeName(in); got != want {
			t.Errorf("ThemeName(%q) = %q, want %q", in, got, want)
		}
	}
}

type file struct {
	name, body string
	link       bool
}

func makeZip(t *testing.T, fs []file) string {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range fs {
		h := &zip.FileHeader{Name: f.name}
		if f.link {
			h.SetMode(os.ModeSymlink | 0o777)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(f.body))
	}
	zw.Close()
	p := filepath.Join(t.TempDir(), "theme.zip")
	os.WriteFile(p, b.Bytes(), 0o644)
	return p
}

func makeTarGz(t *testing.T, fs []file) string {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, f := range fs {
		h := &tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), Typeflag: tar.TypeReg}
		if f.link {
			h = &tar.Header{Name: f.name, Linkname: "/etc/passwd", Typeflag: tar.TypeSymlink}
		}
		tw.WriteHeader(h)
		tw.Write([]byte(f.body))
	}
	tw.Close()
	gz.Close()
	p := filepath.Join(t.TempDir(), "theme.tar.gz")
	os.WriteFile(p, b.Bytes(), 0o644)
	return p
}

func TestInstallTheme(t *testing.T) {
	good := []file{{name: "t-main/layouts/index.html", body: "home"}, {name: "t-main/theme.toml", body: ""},
		{name: "t-main/evil", body: "x", link: true}}
	cases := []struct {
		name   string
		src    func(t *testing.T) string
		ok     bool
		wanted []string // files under themes/<name>
	}{
		{"zip with top folder", func(t *testing.T) string { return makeZip(t, good) }, true, []string{"layouts/index.html", "theme.toml"}},
		{"tar.gz with top folder", func(t *testing.T) string { return makeTarGz(t, good) }, true, []string{"layouts/index.html", "theme.toml"}},
		{"zip without top folder", func(t *testing.T) string {
			return makeZip(t, []file{{name: "layouts/a.html"}, {name: "README"}})
		}, true, []string{"README", "layouts/a.html"}},
		{"zip slip", func(t *testing.T) string {
			return makeZip(t, []file{{name: "../../evil", body: "x"}, {name: "layouts/a"}})
		}, false, nil},
		{"tar absolute", func(t *testing.T) string { return makeTarGz(t, []file{{name: "/etc/x"}, {name: "layouts/a"}}) }, false, nil},
		{"not a theme", func(t *testing.T) string { return makeZip(t, []file{{name: "x/readme.txt"}}) }, false, nil},
		{"folder", func(t *testing.T) string {
			d := t.TempDir()
			os.MkdirAll(filepath.Join(d, "layouts"), 0o755)
			os.MkdirAll(filepath.Join(d, ".git"), 0o755)
			os.WriteFile(filepath.Join(d, "layouts", "a.html"), nil, 0o644)
			os.WriteFile(filepath.Join(d, ".git", "HEAD"), nil, 0o644)
			os.Symlink("/etc/passwd", filepath.Join(d, "link"))
			return d
		}, true, []string{"layouts/a.html"}},
		{"missing", func(t *testing.T) string { return filepath.Join(t.TempDir(), "nope") }, false, nil},
		{"plain file", func(t *testing.T) string {
			p := filepath.Join(t.TempDir(), "x.txt")
			os.WriteFile(p, nil, 0o644)
			return p
		}, false, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			name, err := InstallTheme(ctx, dir, c.src(t))
			if (err == nil) != c.ok {
				t.Fatalf("err = %v, want ok=%v", err, c.ok)
			}
			if !c.ok {
				if got := files(t, filepath.Join(dir, "themes")); len(got) != 0 {
					t.Errorf("left behind %v", got)
				}
				if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "evil")); err == nil {
					t.Error("wrote outside the site")
				}
				return
			}
			if got := files(t, filepath.Join(dir, "themes", name)); !slices.Equal(got, c.wanted) {
				t.Errorf("files %v, want %v", got, c.wanted)
			}
		})
	}
}

func TestInstallThemeReplaces(t *testing.T) {
	dir := t.TempDir()
	src := t.TempDir()
	os.MkdirAll(filepath.Join(src, "layouts"), 0o755)
	os.WriteFile(filepath.Join(src, "layouts", "old.html"), nil, 0o644)
	if _, err := InstallTheme(ctx, dir, src); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(src, "layouts", "old.html"))
	os.WriteFile(filepath.Join(src, "layouts", "new.html"), nil, 0o644)
	name, err := InstallTheme(ctx, dir, src)
	if err != nil {
		t.Fatal(err)
	}
	if got := files(t, filepath.Join(dir, "themes", name)); !slices.Equal(got, []string{"layouts/new.html"}) {
		t.Errorf("files %v", got)
	}
	if got := files(t, filepath.Join(dir, "themes")); len(got) != 1 {
		t.Errorf("leftovers in themes/: %v", got)
	}
}

func TestSetTheme(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"add before table", "title = \"x\"\n[params]\na = 1\n", "title = \"x\"\ntheme = \"t\"\n[params]\na = 1\n"},
		{"replace", "theme = 'old'\ntitle = \"x\"\n", "theme = \"t\"\ntitle = \"x\"\n"},
		{"append", "title = \"x\"", "title = \"x\"\ntheme = \"t\"\n"},
		{"theme in a table is not ours", "title = 1\n[module]\ntheme = 'x'\n", "title = 1\ntheme = \"t\"\n[module]\ntheme = 'x'\n"},
	}
	for _, c := range cases {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, HugoConfigName), []byte(c.in), 0o644)
		if err := SetTheme(dir, "t"); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, HugoConfigName)); string(b) != c.want {
			t.Errorf("%s: got %q, want %q", c.name, b, c.want)
		}
		if got := CurrentTheme(dir); got != "t" {
			t.Errorf("%s: CurrentTheme = %q", c.name, got)
		}
	}
}

func TestInit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "s")
	secs := []Section{{Name: "notes", Notebooks: []string{"garden"}}}
	if err := Init(dir, InitOptions{Title: `My "site"`, Sections: secs}); err != nil {
		t.Fatal(err)
	}
	if err := Init(dir, InitOptions{}); err == nil {
		t.Error("second init succeeded")
	}
	b, _ := os.ReadFile(filepath.Join(dir, HugoConfigName))
	if !strings.Contains(string(b), "languageCode = \"en\"\ntitle = \"My \\\"site\\\"\"\n\n[taxonomies]") || !strings.Contains(string(b), `baseURL = "http://localhost:1313/"`) {
		t.Errorf("hugo.toml (the title is Hugo's):\n%s", b)
	}
	if c, err := LoadConfig(dir); err != nil || len(c.Sections) != 1 || c.Title != "" {
		t.Errorf("site.toml: %+v %v", c, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ConfigName)); strings.Contains(string(b), "\ntitle") {
		t.Errorf("site.toml has a title:\n%s", b)
	}
	other := t.TempDir()
	os.WriteFile(filepath.Join(other, "x"), nil, 0o644)
	if err := Init(other, InitOptions{}); err == nil {
		t.Error("init in a non-empty folder succeeded")
	}
	existing := t.TempDir()
	os.WriteFile(filepath.Join(existing, "hugo.toml"), []byte("title = 'kept'\n"), 0o644)
	if err := Init(existing, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(existing, "hugo.toml")); string(b) != "title = 'kept'\n" {
		t.Errorf("existing hugo.toml changed: %q", b)
	}
}

func TestVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"0.160.0", "0.131.0", true}, {"0.131.0", "0.160.0", false}, {"0.131", "0.131.0", false},
		{"1.0.0", "0.999.9", true}, {"0.146.0", "", true}, {"", "0.1.0", false}, {"v0.132.1", "0.132.0", true},
	}
	for _, c := range cases {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
	dir := t.TempDir()
	root := filepath.Join(dir, "themes", "t")
	os.MkdirAll(filepath.Join(root, "config", "_default"), 0o755)
	os.WriteFile(filepath.Join(root, "theme.toml"), []byte("min_version = \"0.120.0\"\n"), 0o644)
	os.WriteFile(filepath.Join(root, "config", "_default", "module.toml"), []byte("[hugoVersion]\nmin = \"0.146.0\"\nextended = true\n"), 0o644)
	if r := ThemeRequirement(dir, "t"); r.MinVersion != "0.146.0" || !r.Extended {
		t.Errorf("requirement %+v", r)
	}
	// themes.gohugo.io themes put [module.hugoVersion] in theme.toml.
	root2 := filepath.Join(dir, "themes", "t2")
	os.MkdirAll(root2, 0o755)
	os.WriteFile(filepath.Join(root2, "theme.toml"), []byte("name = 't2'\n[module]\n  [module.hugoVersion]\n    min = '0.146.0'\n    extended = true\n"), 0o644)
	if r := ThemeRequirement(dir, "t2"); r.MinVersion != "0.146.0" || !r.Extended {
		t.Errorf("theme.toml module requirement %+v", r)
	}
	if r := ThemeRequirement(dir, "none"); r.MinVersion != "" || r.Extended {
		t.Errorf("missing theme %+v", r)
	}
}

// TestHugoBuild builds a real site with a minimal theme: the generated
// content and the life-embed shortcode must pass Hugo. Skipped without hugo.
func TestHugoBuild(t *testing.T) {
	if _, err := exec.LookPath("hugo"); err != nil {
		t.Skip("hugo not installed")
	}
	f := newFixture(t)
	dir := filepath.Join(t.TempDir(), "site")
	cfg := &Config{Sections: []Section{{Name: "notes", Notebooks: []string{"garden"}}}}
	if err := Init(dir, InitOptions{Title: "T", Sections: cfg.Sections}); err != nil {
		t.Fatal(err)
	}
	theme := t.TempDir()
	os.MkdirAll(filepath.Join(theme, "layouts", "_default"), 0o755)
	os.WriteFile(filepath.Join(theme, "layouts", "_default", "single.html"), []byte("<h1>{{ .Title }}</h1>{{ .Content }}"), 0o644)
	os.WriteFile(filepath.Join(theme, "layouts", "_default", "list.html"), []byte("{{ range .Pages }}<a href=\"{{ .RelPermalink }}\">{{ .Title }}</a>{{ end }}"), 0o644)
	name, err := InstallTheme(ctx, dir, theme)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetTheme(dir, name); err != nil {
		t.Fatal(err)
	}

	b := f.item(t, "garden", "Bee", "Hello", true)
	a := f.item(t, "garden", "Ant", "", true)
	var ids []string
	content := map[string]string{"data.csv": "name,qty\nfig,2\nplum,3\n", "main.go": "package main\n\nfunc main() {}\n"}
	for _, n := range []string{"pic.png", "song.mp3", "film.mp4", "doc.pdf", "data.csv", "main.go", "part.stl"} {
		body := "data " + n
		if c, ok := content[n]; ok {
			body = c
		}
		att, err := f.svc.Attach(ctx, a.ID, n, strings.NewReader(body), false)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, att.ID)
	}
	a, _ = f.svc.Get(ctx, a.ID)
	a.Body = strings.Join([]string{
		"See [[" + b.ID + "]].",
		"![p](attachment:" + ids[0] + ")",
		"{{< image " + ids[0] + " width=50% caption=\"Cap\" >}}",
		"{{< audio " + ids[1] + " start=1:00 loop >}}",
		"{{< video " + ids[2] + " poster=" + ids[0] + " muted >}}",
		"{{< pdf " + ids[3] + " page=2 height=300px >}}",
		"{{< sheet " + ids[4] + " rows=2 >}}",
		"{{< attachment " + ids[5] + " >}}",
		"{{< stl " + ids[6] + " color=red >}}",
		"{{< youtube nope >}}",
		"```\n{{< also text >}}\n```",
	}, "\n\n")
	f.save(t, a)
	if _, err := Generate(ctx, f.db, dir, cfg, exportfmt.Files{Blobs: f.bs}, false); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Hugo(ctx, cfg, dir, &out, "--destination", filepath.Join(dir, "public")); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	html, err := os.ReadFile(filepath.Join(dir, "public", "notes", "ant", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<a href="../bee/">Bee</a>`,
		`<figure class="life-embed life-embed--image">`,
		`<img src="/notes/ant/pic.png" alt="pic.png" loading="lazy" style="width: 50%">`,
		`<figcaption>Cap</figcaption>`,
		`<audio controls preload="metadata" src="/notes/ant/song.mp3#t=60" loop>`,
		`poster="/notes/ant/pic.png" muted`,
		`<object data="/notes/ant/doc.pdf#page=2" type="application/pdf" style="height: 300px">`,
		`<thead><tr><th>name</th><th>qty</th></tr></thead>`,
		`<tr><td>fig</td><td>2</td></tr>`,
		`The first 2 of 2 rows`,
		`<a class="life-embed__download" href="/notes/ant/data.csv" download>data.csv</a>`,
		`<code class="language-go" data-lang="go">`,
		`3D model · <a class="life-embed__download" href="/notes/ant/part.stl" download>part.stl</a>`,
		`{{&lt; youtube nope &gt;}}`,
		`{{&lt; also text &gt;}}`,
	} {
		if !strings.Contains(string(html), want) {
			t.Errorf("page lacks %s\n%s", want, html)
		}
	}
	// A Markdown image stays relative (older Hugo) or becomes the
	// page resource's link (Hugo's built-in image render hook): both work.
	if !strings.Contains(string(html), `<img src="pic.png" alt="p">`) && !strings.Contains(string(html), `<img src="/notes/ant/pic.png" alt="p">`) {
		t.Errorf("markdown image not linked to the bundle's file:\n%s", html)
	}
	for _, n := range []string{"pic.png", "song.mp3", "doc.pdf"} {
		if b, err := os.ReadFile(filepath.Join(dir, "public", "notes", "ant", n)); err != nil || string(b) != "data "+n {
			t.Errorf("%s: %q %v", n, b, err)
		}
	}
}
