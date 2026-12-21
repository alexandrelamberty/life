package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"life/core/player"
	lsync "life/core/sync"
)

// The test binary has two other roles, chosen by environment variables:
//
//	LIFE_FAKE_EDITOR=1  an editor: replaces LIFE_FAKE_FROM with LIFE_FAKE_TO in
//	                    the file given as last argument; with LIFE_FAKE_READY
//	                    set, then writes its PID there and hangs (to be killed)
//	LIFE_RUN_MAIN=1     the life command itself; it sets LIFE_FAKE_EDITOR from
//	                    LIFE_FAKE_EDITOR_CHILD, so the editor it starts (this
//	                    binary again) is the fake editor
func TestMain(m *testing.M) {
	switch {
	case os.Getenv("LIFE_RUN_MAIN") == "1":
		os.Unsetenv("LIFE_RUN_MAIN")
		os.Setenv("LIFE_FAKE_EDITOR", os.Getenv("LIFE_FAKE_EDITOR_CHILD"))
		main()
	case os.Getenv("LIFE_FAKE_EDITOR") == "1":
		fakeEditor()
	}
	os.Exit(m.Run())
}

func fakeEditor() {
	path := os.Args[len(os.Args)-1]
	b, err := os.ReadFile(path)
	if err == nil {
		if from := os.Getenv("LIFE_FAKE_FROM"); from != "" {
			b = []byte(strings.Replace(string(b), from, os.Getenv("LIFE_FAKE_TO"), 1))
		}
		err = os.WriteFile(path, b, 0o600)
	}
	if err != nil {
		os.Stderr.WriteString(err.Error())
		os.Exit(1)
	}
	if ready := os.Getenv("LIFE_FAKE_READY"); ready != "" {
		os.WriteFile(ready, []byte(strconv.Itoa(os.Getpid())), 0o600)
		time.Sleep(time.Minute)
	}
	os.Exit(0)
}

// cli runs commands in-process against a private home directory.
type cli struct {
	t    *testing.T
	home string
	vars map[string]string

	httpClient *http.Client // set by login tests: trusts the test server
	tokens     lsync.Tokens
	opened     []string   // files `life attachment open` asked to open
	played     [][]string // the command lines `life feed play` started
	noPlayer   bool       // the player's program is not installed
}

func newCLI(t *testing.T) *cli {
	t.Helper()
	home := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	editor := "'" + exe + "'"
	if runtime.GOOS == "windows" {
		editor = exe
	}
	return &cli{t: t, home: home, vars: map[string]string{
		"HOME": home, "APPDATA": filepath.Join(home, "roaming"), "LOCALAPPDATA": filepath.Join(home, "local"),
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"), "XDG_DATA_HOME": filepath.Join(home, ".local", "share"),
		"XDG_STATE_HOME": filepath.Join(home, ".local", "state"), "EDITOR": editor,
	}}
}

func (c *cli) runIn(stdin string, args ...string) (string, string, int) {
	c.t.Helper()
	var out, errb bytes.Buffer
	e := &env{stdin: strings.NewReader(stdin), stdinPiped: stdin != "", stdout: &out, stderr: &errb,
		getenv: func(k string) string { return c.vars[k] }, httpClient: c.httpClient, tokens: c.tokens,
		opener: func(p string) error { c.opened = append(c.opened, p); return nil },
		player: &player.Launcher{Home: c.home,
			LookPath: func(name string) (string, error) {
				if c.noPlayer {
					return "", exec.ErrNotFound
				}
				return "/usr/bin/" + name, nil
			},
			Start: func(cmd *exec.Cmd) error { c.played = append(c.played, cmd.Args); return nil }}}
	code := e.run(args)
	return out.String(), errb.String(), code
}

// ok runs a command that must succeed and returns its stdout.
func (c *cli) ok(args ...string) string {
	c.t.Helper()
	out, errOut, code := c.runIn("", args...)
	if code != exitOK {
		c.t.Fatalf("life %s: exit %d\nstderr: %s", strings.Join(args, " "), code, errOut)
	}
	return out
}

// fails runs a command that must exit with code and returns its stderr.
func (c *cli) fails(code int, args ...string) string {
	c.t.Helper()
	_, errOut, got := c.runIn("", args...)
	if got != code {
		c.t.Fatalf("life %s: exit %d, want %d\nstderr: %s", strings.Join(args, " "), got, code, errOut)
	}
	return errOut
}

// editor makes the fake editor replace from with to.
func editor(t *testing.T, from, to string) {
	t.Setenv("LIFE_FAKE_EDITOR", "1")
	t.Setenv("LIFE_FAKE_FROM", from)
	t.Setenv("LIFE_FAKE_TO", to)
}

func id(out string) string { return strings.TrimSpace(out) }

func TestRun(t *testing.T) {
	cases := []struct {
		name string
		args []string
		code int
		out  string
	}{
		{"version", []string{"version"}, exitOK, "life dev"},
		{"help", nil, exitOK, "Usage:"},
		{"unknown command", []string{"frobnicate"}, exitUsage, ""},
		{"unknown subcommand", []string{"note", "frobnicate"}, exitUsage, ""},
		{"unknown flag", []string{"version", "--nope"}, exitUsage, ""},
		{"extra argument", []string{"version", "x"}, exitUsage, ""},
		{"db flag accepted", []string{"--db", "/tmp/x.db", "version"}, exitOK, "life dev"},
		{"bad format", []string{"--format", "xml", "version"}, exitUsage, ""},
		{"missing ref", []string{"note", "show"}, exitUsage, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			code := run(c.args, &out, &errb)
			if code != c.code {
				t.Fatalf("code = %d, want %d (stderr %q)", code, c.code, errb.String())
			}
			if !strings.Contains(out.String(), c.out) {
				t.Fatalf("stdout = %q, want it to contain %q", out.String(), c.out)
			}
		})
	}
}

func TestCreateAndShow(t *testing.T) {
	c := newCLI(t)
	memo := id(c.ok("memo", "Buy milk"))
	note := id(c.ok("note", "new", "Go tips", "--tag", "Dev/Go", "--no-edit"))
	out, errOut, code := c.runIn("line one\nline two [["+memo+"]]\n", "idea", "new", "Read later")
	if code != 0 {
		t.Fatalf("piped new: %d %s", code, errOut)
	}
	idea := id(out)

	if got := c.ok("idea", "show", idea, "--raw"); got != "line one\nline two [["+memo+"]]\n" {
		t.Errorf("--raw = %q", got)
	}
	show := c.ok("note", "show", note[:8])
	for _, want := range []string{"---\nid: " + note + "\ntype: note\ntitle: Go tips\ncollection: inbox\ntags: [dev/go]\n", "source: null\n", "rev: 0\n---\n"} {
		if !strings.Contains(show, want) {
			t.Errorf("show lacks %q:\n%s", want, show)
		}
	}
	render := c.ok("idea", "show", idea, "--render")
	if !strings.Contains(render, "Read later\n") || !strings.Contains(render, "[[Buy milk]]") || strings.Contains(render, "\x1b[") {
		t.Errorf("--render:\n%q", render)
	}

	var js map[string]any
	if err := json.Unmarshal([]byte(c.ok("note", "show", note, "--json")), &js); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range js {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"archived", "body", "collection", "created", "extra", "id", "links", "meta", "pinned", "rev", "tags", "title", "type", "updated"}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("json keys %v", keys)
	}
	if js["meta"].(map[string]any)["source"] != nil || js["collection"] != "inbox" {
		t.Errorf("json %v", js)
	}

	c.fails(exitInvalid, "note", "new", "--no-edit") // a note needs a title
	c.fails(exitInvalid, "note", "new", "X", "--no-edit", "--collection", "nowhere")
	c.fails(exitNotFound, "note", "show", "nothing like this")
	c.fails(exitNotFound, "note", "show", idea) // an idea, not a note
	c.fails(exitUsage, "note", "show", note, "--raw", "--render")
}

func TestTemplate(t *testing.T) {
	c := newCLI(t)
	dir := filepath.Join(c.vars["XDG_CONFIG_HOME"], "life", "templates")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "idea.md"), []byte("---\ntags: [inbox-idea]\nstatus: growing\n---\n## Why\n"), 0o600)
	i := id(c.ok("idea", "new", "From template", "--tag", "extra", "--no-edit"))
	show := c.ok("idea", "show", i)
	if !strings.Contains(show, "tags: [inbox-idea, extra]") || !strings.Contains(show, "status: growing") || !strings.Contains(show, "## Why") {
		t.Errorf("show:\n%s", show)
	}
}

func TestListFilters(t *testing.T) {
	c := newCLI(t)
	a := id(c.ok("note", "new", "Alpha", "--tag", "dev", "--no-edit"))
	b := id(c.ok("note", "new", "Beta", "--tag", "dev/go", "--no-edit"))
	z := id(c.ok("note", "new", "Zulu", "--no-edit"))
	c.ok("note", "archive", "zulu")
	c.ok("note", "set", "beta", "pinned=true")

	plain := func(args ...string) []string {
		var ids []string
		for _, l := range strings.Split(strings.TrimSpace(c.ok(append([]string{"--format", "plain"}, args...)...)), "\n") {
			if l != "" {
				ids = append(ids, strings.Split(l, "\t")[0])
			}
		}
		return ids
	}
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"note", "list", "--sort", "title"}, []string{a, b}},
		{[]string{"note", "list", "--tag", "dev", "--sort", "title"}, []string{a, b}},
		{[]string{"note", "list", "--tag", "dev/go"}, []string{b}},
		{[]string{"note", "list", "--archived"}, []string{z}},
		{[]string{"note", "list", "--all", "--sort", "title"}, []string{a, b, z}},
		{[]string{"note", "list", "--all", "--sort", "title", "--limit", "1"}, []string{a}},
		{[]string{"note", "list", "--all", "--sort", "title-desc"}, []string{z, b, a}},
		{[]string{"note", "list", "--all", "--sort", "title-desc", "--pinned-first"}, []string{b, z, a}},
	}
	for _, cs := range cases {
		if got := plain(cs.args...); !reflect.DeepEqual(got, cs.want) {
			t.Errorf("%v: %v, want %v", cs.args, got, cs.want)
		}
	}
	table := c.ok("note", "list")
	if !strings.Contains(table, "* Beta") || !strings.HasPrefix(table, "ID ") {
		t.Errorf("table:\n%s", table)
	}
	c.ok("note", "unarchive", "zulu")
	if got := plain("note", "list", "--archived"); len(got) != 0 {
		t.Errorf("after unarchive: %v", got)
	}
	c.fails(exitInvalid, "note", "list", "--sort", "size")
}

func TestEditCommand(t *testing.T) {
	c := newCLI(t)
	n := id(c.ok("note", "new", "Before", "--no-edit"))
	editor(t, "title: Before", "title: After")
	if got := id(c.ok("note", "edit", n)); got != n {
		t.Errorf("edit printed %q", got)
	}
	if !strings.Contains(c.ok("note", "show", n), "title: After") {
		t.Error("edit not saved")
	}
	editor(t, "", "")
	_, errOut, code := c.runIn("", "note", "edit", n)
	if code != 0 || !strings.Contains(errOut, "no changes") {
		t.Errorf("unchanged edit: %d %q", code, errOut)
	}

	// new through the editor
	editor(t, `title: ""`, "title: Written in the editor")
	i := id(c.ok("idea", "new"))
	if !strings.Contains(c.ok("idea", "show", i), "title: Written in the editor") {
		t.Error("new via editor not saved")
	}
}

func TestSetConvertPromote(t *testing.T) {
	c := newCLI(t)
	i := id(c.ok("idea", "new", "Read-later app", "--no-edit"))
	c.ok("idea", "set", i, "status=growing", "tags+=selfhost,reading", "mood=curious")
	show := c.ok("idea", "show", i)
	for _, want := range []string{"status: growing", "tags: [selfhost, reading]", "mood: curious"} {
		if !strings.Contains(show, want) {
			t.Errorf("show lacks %q:\n%s", want, show)
		}
	}
	c.fails(exitInvalid, "idea", "set", i, "status=bogus")
	c.fails(exitInvalid, "idea", "set", i, "type=note")
	c.fails(exitInvalid, "idea", "set", i, "collection=nowhere")
	c.fails(exitUsage, "idea", "set", i)

	p := id(c.ok("idea", "promote", i))
	if !strings.Contains(c.ok("idea", "show", i), "promoted_to: "+p) {
		t.Error("promoted_to not set")
	}
	if !strings.Contains(c.ok("project", "show", p), "title: Read-later app") {
		t.Error("project not created")
	}
	w := id(c.ok("project", "make-work", p))
	if show := c.ok("work", "show", w); !strings.Contains(show, "project: "+p) || !strings.Contains(show, "status: draft") {
		t.Errorf("work from the project:\n%s", show)
	}
	c.fails(exitInvalid, "work", "set", w, "project="+i)

	g := id(c.ok("gallery", "new", "Summer", "--no-edit"))
	pic := filepath.Join(t.TempDir(), "lake.png")
	if err := os.WriteFile(pic, []byte("\x89PNG\r\n\x1a\n rest"), 0o644); err != nil {
		t.Fatal(err)
	}
	c.ok("gallery", "attach", g, pic)
	if body := c.ok("gallery", "show", g, "--raw"); !strings.HasPrefix(body, "![](attachment:") {
		t.Errorf("gallery body %q", body)
	}

	n := id(c.ok("note", "new", "Convert me", "--no-edit"))
	c.ok("note", "set", n, "source=https://example.com")
	c.ok("note", "convert", n, "article")
	art := c.ok("article", "show", n)
	if !strings.Contains(art, "type: article") || !strings.Contains(art, "source: https://example.com") {
		t.Errorf("converted:\n%s", art)
	}
	c.ok("article", "convert", n, "note")
	if !strings.Contains(c.ok("note", "show", n), "source: https://example.com") {
		t.Error("source lost converting back")
	}
	c.fails(exitUsage, "note", "convert", n, "recipe")

	// Articles are no longer saved by URL (decision 0127): the old command
	// says where reading later went.
	if msg := c.fails(exitUsage, "article", "add", "https://example.com/post", "--tag", "go"); !strings.Contains(msg, "life bookmark add --later") {
		t.Errorf("article add: %s", msg)
	}
}

// Website items are published by their status (decision 0127): publish
// sets today or --on's day, a later day schedules, unpublish makes a draft.
func TestArticlePublish(t *testing.T) {
	c := newCLI(t)
	a := id(c.ok("article", "new", "Runners", "--no-edit"))
	if out := c.ok("article", "show", a); !strings.Contains(out, "status: draft") {
		t.Errorf("a new article is a draft:\n%s", out)
	}
	if !strings.Contains(c.ok("article", "list", "--status", "draft"), "Runners") {
		t.Error("list --status draft")
	}
	c.ok("article", "publish", a, "--on", "2099-01-05")
	if out := c.ok("article", "show", a); !strings.Contains(out, "status: published") || !strings.Contains(out, "published: 2099-01-05") {
		t.Errorf("published on a day:\n%s", out)
	}
	if !strings.Contains(c.ok("article", "list", "--status", "scheduled"), "Runners") || strings.Contains(c.ok("article", "list", "--status", "published"), "Runners") {
		t.Error("a later day is scheduled, not published")
	}
	if !strings.Contains(c.ok("article", "list"), "scheduled") {
		t.Error("the list's status column says scheduled")
	}
	c.ok("article", "unpublish", a)
	if out := c.ok("article", "show", a); !strings.Contains(out, "status: draft") || !strings.Contains(out, "published: 2099-01-05") {
		t.Errorf("unpublished keeps the planned day:\n%s", out)
	}
	if _, msg, code := c.runIn("", "article", "unpublish", a); code != exitOK || !strings.Contains(msg, "is already a draft") {
		t.Errorf("unpublish twice: exit %d %s", code, msg)
	}
	c.fails(exitInvalid, "article", "set", a, "rating=4")
	c.fails(exitInvalid, "article", "set", a, "status=unread")
	c.ok("article", "set", a, "summary=Build everywhere.")
	// A note still uses the globe.
	n := id(c.ok("note", "new", "Garden", "--no-edit"))
	c.ok("note", "publish", n)
	if !strings.Contains(c.ok("note", "show", n), "publish: true") {
		t.Error("note publish")
	}
	// Read later is a bookmark's.
	b := id(c.ok("bookmark", "add", "https://go.dev/blog/", "--later"))
	if !strings.Contains(c.ok("bookmark", "show", b), "read_status: unread") {
		t.Error("bookmark add --later")
	}
}

// Bookmarks and feeds are item types with an add command that refuses a URL
// of its own type twice (decision 0112).
func TestBookmarkAndFeedAdd(t *testing.T) {
	c := newCLI(t)
	b := id(c.ok("bookmark", "add", "https://go.dev/doc/", "--title", "Go docs", "--tag", "go"))
	out := c.ok("bookmark", "show", b)
	for _, want := range []string{"type: bookmark", "url: https://go.dev/doc/", "title: Go docs"} {
		if !strings.Contains(out, want) {
			t.Errorf("bookmark show lacks %q:\n%s", want, out)
		}
	}
	c.fails(exitInvalid, "bookmark", "add", " https://go.dev/doc")
	c.fails(exitInvalid, "bookmark", "add", "go.dev/doc")
	c.ok("bookmark", "set", b, "category=Toolbar/Dev", "read_status=unread")
	if !strings.Contains(c.ok("bookmark", "categories"), "Toolbar / Dev") {
		t.Error("bookmark category")
	}
	if !strings.Contains(c.ok("bookmark", "list"), "Go docs") {
		t.Error("bookmark list")
	}

	f := id(c.ok("feed", "add", "--no-fetch", "https://go.dev/blog/feed.atom"))
	if !strings.Contains(c.ok("feed", "show", f), "title: https://go.dev/blog/feed.atom") {
		t.Error("feed title defaults to the URL")
	}
	c.fails(exitInvalid, "feed", "add", "--no-fetch", "https://go.dev/blog/feed.atom/")
	c.fails(exitInvalid, "feed", "add", "file:///tmp/feed.xml")
	c.fails(exitInvalid, "feed", "set", f, "refresh=5")
	c.ok("feed", "set", f, "refresh=60", "kind=atom")
	// A bookmark of the feed's URL is not a duplicate: the check is per type.
	c.ok("bookmark", "add", "https://go.dev/blog/feed.atom")
	// Not published on the website.
	c.fails(exitUsage, "bookmark", "publish", b)
}

func TestAmbiguousAndRemove(t *testing.T) {
	c := newCLI(t)
	c.ok("note", "new", "Go one", "--no-edit")
	two := id(c.ok("note", "new", "Go two", "--no-edit"))
	errOut := c.fails(exitAmbiguous, "note", "show", "go")
	if !strings.Contains(errOut, "Go one") || !strings.Contains(errOut, "Go two") {
		t.Errorf("stderr: %s", errOut)
	}
	c.fails(exitUsage, "note", "rm", two) // no terminal, no --yes
	c.ok("note", "rm", two, "--yes")
	c.fails(exitNotFound, "note", "show", two)
	c.ok("note", "show", "go") // only one left
}

func TestSearchTagsLinks(t *testing.T) {
	c := newCLI(t)
	a := id(c.ok("note", "new", "Été à Paris", "--tag", "travel", "--no-edit"))
	_, _, code := c.runIn("see [["+a+"]] and [[01ARZ3NDEKTSV4RRFFQ69G5FAV]]", "memo", "new")
	if code != 0 {
		t.Fatal("memo new")
	}
	var res []map[string]any
	json.Unmarshal([]byte(c.ok("search", "ete", "--json")), &res)
	if len(res) != 1 || res[0]["ref"] != a {
		t.Errorf("search: %v", res)
	}
	if got := c.ok("search", "type:memo", "--format", "plain"); strings.Count(got, "\n") != 1 {
		t.Errorf("filtered search: %q", got)
	}
	c.fails(exitInvalid, "search", "type:recipe")
	if got := c.ok("tags", "--format", "plain"); got != "travel\t1\n" {
		t.Errorf("tags: %q", got)
	}
	var links []linkRow
	json.Unmarshal([]byte(c.ok("links", a, "--json")), &links)
	if len(links) != 1 || links[0].Direction != "in" || links[0].Kind != "wikilink" {
		t.Errorf("links of target: %+v", links)
	}
	memoID := links[0].Ref
	links = nil
	json.Unmarshal([]byte(c.ok("links", memoID, "--json")), &links)
	if len(links) != 2 || !links[0].Missing && !links[1].Missing {
		t.Errorf("links with a broken target: %+v", links)
	}
}

func TestCollections(t *testing.T) {
	c := newCLI(t)
	c.ok("collections", "new", "work", "--name", "Work")
	c.fails(exitInvalid, "collections", "new", "work")
	n := id(c.ok("note", "new", "Plan", "--collection", "work", "--no-edit"))
	c.fails(exitError, "collections", "rm", "work")
	c.ok("collections", "rename", "work", "job")
	if !strings.Contains(c.ok("note", "show", n), "collection: job") {
		t.Error("rename did not move items")
	}
	c.ok("note", "set", n, "collection=inbox")
	c.ok("collections", "rm", "job")
	c.fails(exitNotFound, "collections", "rm", "job")
	if got := c.ok("collections", "list", "--format", "plain"); !strings.HasPrefix(got, "notebook\tinbox\t") || strings.Count(got, "\n") != 1 {
		t.Errorf("list: %q", got)
	}
}

func TestExportImportCLI(t *testing.T) {
	c := newCLI(t)
	n := id(c.ok("note", "new", "Exported", "--no-edit"))
	dir := filepath.Join(c.home, "export")
	c.ok("export", dir)
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err != nil {
		t.Fatal(err)
	}

	other := newCLI(t)
	if out := other.ok("import", dir, "--dry-run"); !strings.Contains(out, "add") {
		t.Errorf("dry run: %s", out)
	}
	other.fails(exitNotFound, "note", "show", n)
	other.ok("import", dir)
	other.ok("note", "show", n)
	other.ok("note", "set", n, "title=Changed")
	if errOut := other.fails(exitError, "import", dir); !strings.Contains(errOut, "conflicts 1") {
		t.Errorf("conflict import: %s", errOut)
	}
	c.fails(exitError, "export", filepath.Join(c.home, ".local", "share")) // not empty, not an export
}

func TestDoctorConfig(t *testing.T) {
	c := newCLI(t)
	c.ok("memo", "x")
	var checks []check
	json.Unmarshal([]byte(c.ok("doctor", "--json")), &checks)
	if len(checks) < 5 || checks[0].Name != "config" || checks[1].Status != "ok" {
		t.Errorf("doctor: %+v", checks)
	}
	c.ok("doctor", "--reindex")
	if got := c.ok("config", "get", "defaults.notebook"); got != "inbox\n" {
		t.Errorf("config get: %q", got)
	}
	c.fails(exitUsage, "config", "get", "nope")
	if !strings.Contains(c.ok("config", "path"), "life.db") {
		t.Error("config path")
	}
	cfg := filepath.Join(c.vars["XDG_CONFIG_HOME"], "life", "config.toml")
	if err := os.MkdirAll(filepath.Dir(cfg), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte("date_format = \"nonsense\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.fails(exitInvalid, "note", "list")
	os.WriteFile(cfg, []byte("future_key = 1\n"), 0o600)
	_, errOut, code := c.runIn("", "note", "list")
	if code != 0 || !strings.Contains(errOut, "future_key") {
		t.Errorf("unknown key: %d %q", code, errOut)
	}
}

func TestRecoverList(t *testing.T) {
	c := newCLI(t)
	if out := c.ok("recover", "--json"); strings.TrimSpace(out) != "[]" {
		t.Errorf("recover: %q", out)
	}
	c.fails(exitNotFound, "recover", "apply", "01ARZ3")
}

// The Done-when test of M1: `life recover` restores an edit whose life
// process was killed while the editor was open.
func TestRecoverKilledEdit(t *testing.T) {
	c := newCLI(t)
	n := id(c.ok("note", "new", "Before the crash", "--no-edit"))
	exe, _ := os.Executable()
	ready := filepath.Join(c.home, "editor.pid")

	cmd := exec.Command(exe, "note", "edit", n)
	cmd.Env = append(os.Environ(), "LIFE_RUN_MAIN=1", "LIFE_FAKE_EDITOR_CHILD=1",
		"LIFE_FAKE_FROM=title: Before the crash", "LIFE_FAKE_TO=title: Typed before the crash", "LIFE_FAKE_READY="+ready)
	for k, v := range c.vars {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var editorPID int
	deadline := time.Now().Add(30 * time.Second)
	for {
		b, err := os.ReadFile(ready)
		if err == nil && len(b) > 0 {
			editorPID, _ = strconv.Atoi(string(b))
			break
		}
		if time.Now().After(deadline) {
			cmd.Process.Kill()
			t.Fatal("editor never started")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// While that life still runs, its buffer is in use: listed, not applied.
	if list := c.ok("recover", "list", "--format", "plain"); !strings.Contains(list, fmt.Sprintf("open in life (pid %d)", cmd.Process.Pid)) {
		t.Errorf("recover list while editing: %q", list)
	}
	if msg := c.fails(exitError, "recover", "apply", n); !strings.Contains(msg, "finish it there") {
		t.Errorf("recover apply while editing: %q", msg)
	}
	// Kill life (SIGKILL on Unix): no cleanup code runs.
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	cmd.Wait()
	if p, err := os.FindProcess(editorPID); err == nil {
		p.Kill()
	}

	if !strings.Contains(c.ok("note", "show", n), "title: Before the crash") {
		t.Fatal("the killed edit was saved")
	}
	list := c.ok("recover", "list", "--format", "plain")
	if !strings.Contains(list, n) || !strings.Contains(list, "Typed before the crash") || !strings.Contains(list, "changed") {
		t.Fatalf("recover list: %q", list)
	}
	c.ok("recover", "apply", n[:12])
	if !strings.Contains(c.ok("note", "show", n), "title: Typed before the crash") {
		t.Error("recover apply did not restore the edit")
	}
	if out := c.ok("recover", "list", "--format", "plain"); out != "" {
		t.Errorf("buffer left after apply: %q", out)
	}
}

func TestProjectURLs(t *testing.T) {
	c := newCLI(t)
	p := id(c.ok("project", "new", "Life", "--no-edit"))
	c.ok("project", "set", p, "sources=https://git.example.org/life https://github.com/x/life", "websites+=https://life.example.org")
	c.ok("project", "set", p, "sources-=https://github.com/x/life")
	show := c.ok("project", "show", p)
	if !strings.Contains(show, "sources: ['https://git.example.org/life']\n") || !strings.Contains(show, "websites: ['https://life.example.org']\n") {
		t.Errorf("show:\n%s", show)
	}
	var js struct {
		Meta map[string]any `json:"meta"`
	}
	json.Unmarshal([]byte(c.ok("project", "show", p, "--format", "json")), &js)
	if s, ok := js.Meta["sources"].([]any); !ok || len(s) != 1 || s[0] != "https://git.example.org/life" {
		t.Errorf("json meta %v", js.Meta)
	}
	c.fails(exitInvalid, "project", "set", p, "websites=life.example.org")
	c.fails(exitInvalid, "project", "set", p, "area+=x")
}
