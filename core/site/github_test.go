package site

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestParseRepo(t *testing.T) {
	for _, tc := range []struct{ in, repo, remote string }{
		{"me/site", "me/site", "git@github.com:me/site.git"},
		{"https://github.com/Me/my.site", "Me/my.site", "https://github.com/Me/my.site"},
		{"https://github.com/me/site.git", "me/site", "https://github.com/me/site.git"},
		{"git@github.com:me/site.git", "me/site", "git@github.com:me/site.git"},
		{"ssh://git@github.com/me/site.git", "me/site", "ssh://git@github.com/me/site.git"},
		{"site", "", ""},
		{"me/site/x", "", ""},
		{"me/$(x)", "", ""},
		{"https://gitlab.com/me/site", "", ""},
		{"", "", ""},
	} {
		repo, remote, err := ParseRepo(tc.in)
		if repo != tc.repo || remote != tc.remote || (err == nil) != (tc.repo != "") {
			t.Errorf("%q: %q %q %v", tc.in, repo, remote, err)
		}
	}
}

// gitSite is a site folder set up for GitHub as me/Site, whose pushes go to
// a bare repository on this computer.
func gitSite(t *testing.T, c *Config, configs map[string]string) (dir, bare string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir, bare = t.TempDir(), t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(bare, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	os.WriteFile(filepath.Join(bare, "gitconfig"), []byte("[user]\nname = T\nemail = t@example.org\n[url \""+filepath.ToSlash(bare)+"/r.git\"]\npushInsteadOf = git@github.com:me/Site.git\n"), 0o644)
	run(t, bare, "init", "--quiet", "--bare", "r.git")
	for p, s := range configs {
		p = filepath.Join(dir, filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	if err := SaveConfig(dir, c); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SetupGitHub(context.Background(), dir, c, "me/Site", ""); err != nil {
		t.Fatal(err)
	}
	return dir, bare
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git(context.Background(), dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func readFile(t *testing.T, dir, p string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func targets(t *testing.T, dir string, c *Config, res *Result) []Target {
	t.Helper()
	ts, err := Targets(dir, c, res, "", false)
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

func TestPushSingle(t *testing.T) {
	ctx := context.Background()
	c := &Config{Sections: []Section{{Name: "about", Kind: KindPage}}}
	dir, bare := gitSite(t, c, map[string]string{"hugo.toml": "baseURL = 'http://localhost:1313/'\n", ".gitignore": "/public/\n*.bak"})

	if s := readFile(t, dir, ".gitignore"); !strings.HasPrefix(s, "/public/\n*.bak\n/resources/\n") || strings.Count("\n"+s, "\n/public/\n") != 1 || !strings.Contains(s, "\n/sections/*/public/\n") {
		t.Errorf(".gitignore:\n%s", s)
	}
	if s := readFile(t, dir, workflowPath); !strings.Contains(s, `branches: ["main"]`) || strings.Contains(s, "@@") {
		t.Errorf("workflow:\n%s", s)
	}
	if s := readFile(t, dir, "deploy/site-update.service"); !strings.Contains(s, "WorkingDirectory=/opt/site\n") || !strings.Contains(s, "https://github.com/me/Site\n") {
		t.Errorf("service:\n%s", s)
	}

	ts := targets(t, dir, c, &Result{})
	if err := CheckPush(dir, c, ts); !errors.Is(err, ErrLocalAddress) {
		t.Fatalf("localhost: %v", err)
	}
	os.WriteFile(filepath.Join(dir, "hugo.toml"), []byte("baseurl = 'https://example.org/'\n"), 0o644)
	var f sitesFile
	if err := json.Unmarshal([]byte(readFile(t, dir, ".life-site/sites.json")), &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Sites) != 1 || f.Sites[0].Name != "" || f.Sites[0].Source != "." || f.Sites[0].Public != "public" ||
		strings.Join(f.Sites[0].Configs, " ") != ".life-site/hugo.yaml hugo.toml" {
		t.Errorf("sites.json %+v", f)
	}

	os.MkdirAll(filepath.Join(dir, "public"), 0o755)
	os.WriteFile(filepath.Join(dir, "public", "index.html"), []byte("x"), 0o644)
	r, err := Push(ctx, dir, c, ts, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Commit == "" || strings.Join(r.Images, " ") != "ghcr.io/me/site" || r.ActionsURL() != "https://github.com/me/Site/actions" {
		t.Errorf("push %+v", r)
	}
	pushed := run(t, filepath.Join(bare, "r.git"), "ls-tree", "-r", "--name-only", "main")
	for _, p := range []string{"site.toml", workflowPath, composePath, ".life-site/sites.json", ".life-site/hugo.yaml"} {
		if !slices.Contains(strings.Split(pushed, "\n"), p) {
			t.Errorf("%s not pushed:\n%s", p, pushed)
		}
	}
	if strings.Contains(pushed, "public/") {
		t.Errorf("public/ pushed:\n%s", pushed)
	}

	if r.Version != "v0.0.1" || run(t, filepath.Join(bare, "r.git"), "tag") != "v0.0.1" {
		t.Errorf("version %q", r.Version)
	}

	// Another build with the same content: only its number changed.
	ts = targets(t, dir, c, &Result{})
	if _, err := Targets(dir, c, &Result{}, "", true); err != nil {
		t.Fatal(err)
	}
	if r, err := Push(ctx, dir, c, ts, ""); err != nil || r.Commit != "" || r.Files != 0 {
		t.Errorf("unchanged: %+v %v", r, err)
	}

	// A file you changed stays yours.
	os.WriteFile(filepath.Join(dir, "deploy", "nginx.conf"), []byte("mine"), 0o644)
	if r, err = Push(ctx, dir, c, ts, ""); err != nil || strings.Join(r.Kept, " ") != "deploy/nginx.conf" || r.Version != "v0.0.2" {
		t.Errorf("kept: %+v %v", r, err)
	}
	if s := readFile(t, dir, "deploy/nginx.conf"); s != "mine" {
		t.Errorf("nginx.conf overwritten: %q", s)
	}

	// A version of your choice, once; the next one follows it.
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
	if _, err := Push(ctx, dir, c, ts, "v0.0.2"); err == nil {
		t.Error("a published version was taken again")
	}
	if r, err = Push(ctx, dir, c, ts, "v1.9.9"); err != nil || r.Version != "v1.9.9" {
		t.Errorf("version chosen: %+v %v", r, err)
	}
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("b"), 0o644)
	if r, err = Push(ctx, dir, c, ts, ""); err != nil || r.Version != "v1.9.10" {
		t.Errorf("version after it: %+v %v", r, err)
	}

	// Too big for GitHub: said before a commit holds it.
	big, err := os.Create(filepath.Join(dir, "film.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	big.Truncate(maxGitFile + 1)
	big.Close()
	before := run(t, dir, "rev-parse", "HEAD")
	if _, err := Push(ctx, dir, c, ts, ""); err == nil || !strings.Contains(err.Error(), "film.mp4") {
		t.Errorf("big file: %v", err)
	}
	if run(t, dir, "rev-parse", "HEAD") != before {
		t.Error("big file committed")
	}
}

func TestPushDomains(t *testing.T) {
	c := &Config{Layout: LayoutDomains, Sections: []Section{
		{Name: "home", Kind: KindPage}, {Name: "notes", Types: []string{"note"}}, {Name: "about", Kind: KindPage}}}
	dir, _ := gitSite(t, c, map[string]string{
		"config.yaml":                "title: Me\n",
		"sections/home/config.yaml":  "baseURL: https://example.org/\n",
		"sections/notes/config.yaml": "baseURL: https://notes.example.org/\n",
		"sections/about/config.yaml": "baseURL: https://about.example.org/\n",
	})
	type file struct {
		Services map[string]struct {
			Image string
			Ports []string
		}
	}
	push := func(res *Result) (r *PushResult, f file) {
		t.Helper()
		r, err := Push(context.Background(), dir, c, targets(t, dir, c, res), "")
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal([]byte(readFile(t, dir, composePath)), &f); err != nil {
			t.Fatal(err)
		}
		return r, f
	}
	// No note is published yet: no image for notes.
	r, f := push(&Result{})
	if strings.Join(r.Images, " ") != "ghcr.io/me/site/main ghcr.io/me/site/about" || len(f.Services) != 2 {
		t.Fatalf("images %v, compose %+v", r.Images, f)
	}
	about := f.Services["about"].Ports[0]

	// notes appears between the two: the others keep their ports.
	r, f = push(&Result{Pages: []Page{{Section: "notes"}}})
	if strings.Join(r.Images, " ") != "ghcr.io/me/site/main ghcr.io/me/site/notes ghcr.io/me/site/about" {
		t.Errorf("images %v", r.Images)
	}
	if f.Services["about"].Ports[0] != about || f.Services["notes"].Ports[0] != "127.0.0.1:8083:80" ||
		f.Services["notes"].Image != "ghcr.io/me/site/notes:latest" {
		t.Errorf("compose %+v", f)
	}
}

func TestSetupGitHubRemote(t *testing.T) {
	c := &Config{Sections: []Section{{Name: "about", Kind: KindPage}}}
	dir, _ := gitSite(t, c, map[string]string{"hugo.toml": ""})
	ctx := context.Background()
	if _, _, err := SetupGitHub(ctx, dir, c, "me/other", ""); err == nil {
		t.Error("another repository than origin accepted")
	}
	if _, _, err := SetupGitHub(ctx, dir, c, "", ""); err != nil {
		t.Errorf("repository from origin: %v", err)
	}
	if GitHubRepo(dir) != "me/Site" {
		t.Errorf("repo %q", GitHubRepo(dir))
	}
	plain := t.TempDir()
	if _, _, err := SetupGitHub(ctx, plain, c, "", ""); err == nil {
		t.Error("no repository named, none refused")
	}
	if err := CheckPush(plain, c, nil); !errors.Is(err, ErrNoGitHub) {
		t.Errorf("not set up: %v", err)
	}
}

func TestImageName(t *testing.T) {
	for name, ok := range map[string]bool{
		"ghcr.io/me/site": true, "git.example.org/me/example.org": true, "localhost:5000/x": false, "git.example.org:3000/me/site": true,
		"me/site": false, "ghcr.io/me/site:v1": false, "ghcr.io/Me/site": false, "ghcr.io/me/$(x)": false, "ghcr.io": false, "": false,
	} {
		if err := CheckImage(name); (err == nil) != ok {
			t.Errorf("%q: %v", name, err)
		}
	}
	c := &Config{Sections: []Section{{Name: "about", Kind: KindPage}}}
	dir, _ := gitSite(t, c, map[string]string{"hugo.toml": ""})
	if _, _, err := SetupGitHub(context.Background(), dir, c, "", "git.example.org/me/example.org"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SetupGitHub(context.Background(), dir, c, "", ""); err != nil { // keeps it
		t.Fatal(err)
	}
	if i := Images(dir, c); len(i) != 1 || i[0].Name != "git.example.org/me/example.org" {
		t.Errorf("images %+v", i)
	}
}
