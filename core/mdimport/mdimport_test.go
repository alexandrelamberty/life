package mdimport

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"life/core/blobs"
	"life/core/model"
	"life/core/store"

	"github.com/oklog/ulid/v2"
)

var ctx = context.Background()

func TestFrontmatter(t *testing.T) {
	cases := []struct {
		name    string
		fm      string
		want    map[string]any
		lenient bool
	}{
		{"valid YAML", "title: Git\ntags: [a, b]\n", map[string]any{"title": "Git", "tags": []any{"a", "b"}}, false},
		{"block marker with text on its line", "description: | Text that\ngoes on\ncategory: Linux",
			map[string]any{"description": "Text that goes on", "category": "Linux"}, true},
		{"folded marker with text", "description: > General purpose\ntags: [x, \"y\"]",
			map[string]any{"description": "General purpose", "tags": []string{"x", "y"}}, true},
		{"continuation lines without indent", "description: Firebase is\nGoogle-backed\napps\ncategory: Web",
			map[string]any{"description": "Firebase is Google-backed apps", "category": "Web"}, true},
		{"timestamps keep their text", "created: 2023-11-10\nupdated: 2021-11-11T17:30:39+01:00\nn: 3",
			map[string]any{"created": "2023-11-10", "updated": "2021-11-11T17:30:39+01:00", "n": 3}, false},
		{"empty block", "description: |\n  one\n  two\nauthor: A\nx: [\"\"]",
			map[string]any{"description": "one\ntwo\n", "author": "A", "x": []any{""}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, lax, err := parseFrontmatter(c.fm)
			if err != nil {
				t.Fatal(err)
			}
			if lax != c.lenient || !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %#v (lenient %v), want %#v (lenient %v)", got, lax, c.want, c.lenient)
			}
		})
	}
	for _, c := range []struct {
		in       string
		fm, body string
		ok       bool
	}{
		{"---\na: 1\n---\nbody\n", "a: 1", "body\n", true},
		{"---\n---\nbody", "", "body", true},
		{"no frontmatter\n---\n", "", "no frontmatter\n---\n", false},
		{"---\na: 1\n---", "a: 1", "", true},
		{"\ufeff---\na: 1\n---\nx", "a: 1", "x", true},
	} {
		fm, body, ok := splitFrontmatter(c.in)
		if fm != c.fm || body != c.body || ok != c.ok {
			t.Errorf("splitFrontmatter(%q) = %q, %q, %v", c.in, fm, body, ok)
		}
	}
	if got := list(`["", "a b", Linux]`); !reflect.DeepEqual(got, []string{"a b", "Linux"}) {
		t.Errorf("list = %q", got)
	}
	if got := text(`["Software","Protocol"]`); got != "Software" {
		t.Errorf("text of a list string = %q", got)
	}
}

func TestMergeSpellings(t *testing.T) {
	notes := []*source{{category: "Software"}, {category: "software"}, {category: "Softwares"}, {category: "Software"},
		{category: "Tools / Git"}, {category: "tools"}, {category: "Software Engineering"}, {category: "Glass"}}
	changed := mergeSpellings(notes)
	var got []string
	for _, n := range notes {
		got = append(got, n.category)
	}
	want := []string{"Software", "Software", "Software", "Software", "Tools / Git", "Tools", "Software Engineering", "Glass"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	if changed["Softwares"] != "Software" || changed["tools"] != "Tools" || len(changed) != 3 {
		t.Errorf("changed %v", changed)
	}
}

// files writes a folder of notes.
func files(t *testing.T, m map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range m {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func testDB(t *testing.T) (*store.DB, *blobs.Store) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(ctx, filepath.Join(dir, "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db, blobs.New(filepath.Join(dir, "blobs"), 0)
}

var png = "\x89PNG\r\n\x1a\n0000"

func notesFolder(t *testing.T) string {
	return files(t, map[string]string{
		"inbox/README.md": "---\ncategory: Home\n---\n# Inbox\n\nEverything.\n",
		"inbox/tools/git/README.md": "---\ntitle: Git\ndescription: | Version control\nthat is distributed\n" +
			"category: Software\ntags: [\"\", VCS, \"Source Control\"]\ncreated: 2021-04-06T13:34:30+02:00\n" +
			"updated: 2021-05-01\nauthor: Ann\nid: nope\nsource: https://git-scm.com\n---\n# Git\n\nSee [Vim](../vim/README.md#setup) and " +
			"[the flow](flow.png), ![shot](.readme/shot.png).\n\n```md\n[not a link](../vim/README.md)\n```\n",
		"inbox/tools/git/flow.png":            png,
		"inbox/tools/git/.readme/shot.png":    png,
		"inbox/tools/git/README.html":         "<h1>Git</h1>",
		"inbox/tools/vim/README.md":           "---\ncategory: softwares\ntags: []\nsource: the manual\n---\nNo heading here.\n",
		"inbox/tools/vim/page.html":           "<p>Not a copy of a note</p>",
		"loose.txt":                           "no note above",
		"inbox/tools/vim/docs/manual.pdf":     "%PDF-1.4\n",
		"inbox/web-services/my_api/README.md": "# My API\n\nNo frontmatter.\n",
		"inbox/web-services/my_api/notes.md":  "Second note in the folder.\n",
	})
}

func TestImport(t *testing.T) {
	dir := notesFolder(t)
	db, bs := testDB(t)
	brussels, _ := time.LoadLocation("Europe/Brussels")
	gitDates := func(string) (map[string][2]time.Time, error) {
		return map[string][2]time.Time{ // as if inbox/ was moved in later
			"web-services/my_api/README.md": {time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC), time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC)},
		}, nil
	}
	opts := Options{Dir: dir, Notebook: "notes", NotebookName: "Notes", Loc: brussels, GitDates: gitDates}

	// A dry run writes nothing.
	dry := opts
	dry.DryRun = true
	rep, err := Import(ctx, db, bs, dry)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Added != 5 || rep.Attachments != 2 || rep.Links != 1 || rep.Lenient != 1 {
		t.Fatalf("dry run: %+v", rep)
	}
	if want := []string{"inbox/tools/vim/docs/manual.pdf", "inbox/tools/vim/page.html", "loose.txt"}; !reflect.DeepEqual(rep.Skipped, want) {
		t.Fatalf("skipped %q, want %q", rep.Skipped, want)
	}
	if n, _ := db.Items(ctx, store.ItemFilter{}); len(n) != 0 {
		t.Fatal("a dry run wrote items")
	}

	rep, err = Import(ctx, db, bs, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Added != 5 || rep.Failed != 0 || len(rep.Merged) != 0 {
		t.Fatalf("import: %+v", rep)
	}
	byPath := map[string]Note{}
	for _, n := range rep.Notes {
		byPath[n.Path] = n
	}
	get := func(p string) *model.Item {
		t.Helper()
		it, err := db.Item(ctx, byPath[p].ID)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		return it
	}

	git := get("inbox/tools/git/README.md")
	if git.Title != "Git" || git.Meta.(*model.NoteMeta).Category != "Tools" ||
		!reflect.DeepEqual(git.Tags, []string{"vcs", "source-control"}) {
		t.Errorf("git: %q %+v %q", git.Title, git.Meta, git.Tags)
	}
	if git.Extra["description"] != "Version control that is distributed" || git.Extra["author"] != "Ann" ||
		git.Extra[ExtraImportedFrom] != "inbox/tools/git/README.md" || git.Extra["id"] != nil ||
		git.Extra[ExtraFrontmatterCategory] != "Software" {
		t.Errorf("git extra: %v", git.Extra)
	}
	if !git.Created.Equal(time.Date(2021, 4, 6, 11, 34, 30, 0, time.UTC)) || !git.Updated.Equal(time.Date(2021, 4, 30, 22, 0, 0, 0, time.UTC)) {
		t.Errorf("git times: %s %s", git.Created, git.Updated)
	}
	if src := git.Meta.(*model.NoteMeta).Source; src != "https://git-scm.com" {
		t.Errorf("git source: %q", src)
	}
	vim := get("inbox/tools/vim/README.md")
	if vim.Meta.(*model.NoteMeta).Source != "" || vim.Extra["source_text"] != "the manual" ||
		len(byPath["inbox/tools/vim/README.md"].Problems) != 1 {
		t.Errorf("vim source: %+v %v %q", vim.Meta, vim.Extra, byPath["inbox/tools/vim/README.md"].Problems)
	}
	// IDs carry the creation time, and their short refs differ.
	if id, _ := ulid.ParseStrict(git.ID); ulid.Time(id.Time()).UnixMilli() != git.Created.UnixMilli() {
		t.Errorf("git ID %s does not carry %s", git.ID, git.Created)
	}
	short := map[string]bool{}
	for _, n := range rep.Notes {
		if short[n.ID[:10]] {
			t.Errorf("two notes share the short ref %s", n.ID[:10])
		}
		short[n.ID[:10]] = true
	}
	vimID := byPath["inbox/tools/vim/README.md"].ID
	if strings.HasPrefix(git.Body, "# Git") || !strings.Contains(git.Body, "See [["+vimID+"]] and [the flow](attachment:") ||
		!strings.Contains(git.Body, "![shot](attachment:") || !strings.Contains(git.Body, "[not a link](../vim/README.md)") {
		t.Errorf("git body:\n%s", git.Body)
	}
	atts, _ := db.AttachmentsOf(ctx, git.ID)
	if len(atts) != 2 || atts[0].MIME != "image/png" {
		t.Errorf("git attachments: %+v", atts)
	}
	if strings.Contains(strings.Join(byPath["inbox/tools/git/README.md"].Attachments, " "), "html") {
		t.Error("a rendered copy was attached")
	}

	vim = get("inbox/tools/vim/README.md")
	if vim.Title != "Vim" || vim.Meta.(*model.NoteMeta).Category != "Tools" || vim.Extra[ExtraFrontmatterCategory] != "softwares" ||
		strings.Contains(vim.Body, "{{< attachment ") {
		t.Errorf("vim: %q %+v\n%s", vim.Title, vim.Meta, vim.Body)
	}
	// The folders win; a note with no folder of its own keeps its category.
	if inbox := get("inbox/README.md"); inbox.Meta.(*model.NoteMeta).Category != "Home" || inbox.Extra[ExtraFrontmatterCategory] != nil {
		t.Errorf("inbox: %+v %v", inbox.Meta, inbox.Extra)
	}
	if n := byPath["inbox/web-services/my_api/notes.md"]; n.Category != "Web Services / My Api" {
		t.Errorf("a note beside a README: %q", n.Category)
	}
	api := get("inbox/web-services/my_api/README.md")
	if api.Title != "My API" || api.Meta.(*model.NoteMeta).Category != "Web Services" || api.Body != "No frontmatter.\n" ||
		!api.Created.Equal(time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("api: %q %+v %q %s", api.Title, api.Meta, api.Body, api.Created)
	}
	if second := get("inbox/web-services/my_api/notes.md"); second.Title != "Notes" {
		t.Errorf("second note: %q", second.Title)
	}
	if inbox := get("inbox/README.md"); inbox.Title != "Inbox" || inbox.Meta.(*model.NoteMeta).Category != "Home" {
		t.Errorf("inbox: %q %+v", inbox.Title, inbox.Meta)
	}
	c, err := db.CollectionBySlug(ctx, model.KindNotebook, "notes")
	if err != nil || c.DisplayName != "Notes" || git.CollectionID != c.ID {
		t.Errorf("notebook: %+v %v", c, err)
	}
	var outbox int
	db.QueryRowContext(ctx, `SELECT count(*) FROM outbox`).Scan(&outbox)
	if outbox < 5+2+1 { // notes, attachments, the notebook
		t.Errorf("outbox rows: %d", outbox)
	}

	// Again: nothing new.
	again, err := Import(ctx, db, bs, opts)
	if err != nil {
		t.Fatal(err)
	}
	if again.Added != 0 || again.Existing != 5 || !reflect.DeepEqual(again.Skipped, []string{"loose.txt"}) {
		t.Errorf("second import: %+v", again)
	}
	// A new file in the folder is added and links to the notes there.
	os.WriteFile(filepath.Join(dir, "inbox/new.md"), []byte("[Git](tools/git/README.md)\n"), 0o644)
	third, err := Import(ctx, db, bs, opts)
	if err != nil {
		t.Fatal(err)
	}
	if third.Added != 1 || third.Links != 1 {
		t.Errorf("third import: %+v", third)
	}
	for _, n := range third.Notes {
		if n.Path == "inbox/new.md" {
			if it, _ := db.Item(ctx, n.ID); it == nil || !strings.Contains(it.Body, "[["+git.ID+"]]") {
				t.Errorf("new note body: %+v", it)
			}
		}
	}
}

func TestImportRefuses(t *testing.T) {
	db, bs := testDB(t)
	if _, err := Import(ctx, db, bs, Options{Dir: t.TempDir(), Notebook: "a/b"}); err == nil {
		t.Error("bad notebook slug accepted")
	}
	if _, err := Import(ctx, db, bs, Options{Dir: filepath.Join(t.TempDir(), "none"), Notebook: "notes"}); err == nil {
		t.Error("missing folder accepted")
	}
	f := filepath.Join(t.TempDir(), "file.md")
	os.WriteFile(f, nil, 0o644)
	if _, err := Import(ctx, db, bs, Options{Dir: f, Notebook: "notes"}); err == nil {
		t.Error("a file accepted as the folder")
	}
}

func TestResolve(t *testing.T) {
	for _, c := range []struct{ rel, target, want string }{
		{"a/b/README.md", "../c/README.md", "a/c/README.md"},
		{"a/README.md", "img%20one.png", "a/img one.png"},
		{"a/README.md", "x.md#part", "a/x.md"},
		{"a/README.md", "https://x.org/a.md", ""},
		{"a/README.md", "#anchor", ""},
		{"a/README.md", "../../out.md", ""},
		{"a/README.md", "/abs.md", ""},
	} {
		if got := resolve(c.rel, c.target); got != c.want {
			t.Errorf("resolve(%q, %q) = %q, want %q", c.rel, c.target, got, c.want)
		}
	}
}

func TestHumanize(t *testing.T) {
	for in, want := range map[string]string{
		"home-and-garden": "Home and Garden", "and-more": "And More", "my_api": "My Api",
		"organization-schemes-and-naming-conventions": "Organization Schemes and Naming Conventions",
		"3d": "3d", "web services": "Web Services",
	} {
		if got := humanize(in); got != want {
			t.Errorf("humanize(%q) = %q, want %q", in, got, want)
		}
	}
}

// Importing as each item type (decision 0084): fields of the type from the
// frontmatter, the folders as a category or as a tag.
func TestImportTypes(t *testing.T) {
	src := map[string]string{
		"home/garden/shed.md": "---\ntitle: Shed\nstatus: active\ndue: 2027-03-01\nsource: https://example.org/shed\nmood: calm\n---\nBuild it.\n",
		"home/garden/pond.md": "---\nstatus: someday\nrating: 4\nurl: https://example.org/pond\n---\n# Pond\n\nDig.\n",
		"work/plan.md":        "# Plan\n", // a second top folder, so home/garden is the category
	}
	for _, c := range []struct {
		typ   model.ItemType
		check func(t *testing.T, shed, pond *model.Item)
	}{
		{model.TypeProject, func(t *testing.T, shed, pond *model.Item) {
			m := shed.Meta.(*model.ProjectMeta)
			if m.Status != model.ProjectActive || m.Due != "2027-03-01" || m.Category != "Home / Garden" {
				t.Errorf("project meta %+v", m)
			}
			if shed.Extra["source"] != "https://example.org/shed" || shed.Extra["mood"] != "calm" {
				t.Errorf("project extra %+v", shed.Extra)
			}
			if pm := pond.Meta.(*model.ProjectMeta); pm.Status != model.ProjectPlanned || pond.Extra["status"] != "someday" {
				t.Errorf("a status the type refuses stays extra: %+v %+v", pm, pond.Extra)
			}
		}},
		{model.TypeArticle, func(t *testing.T, shed, pond *model.Item) {
			m := pond.Meta.(*model.ArticleMeta)
			if m.URL != "https://example.org/pond" || m.Category != "Home / Garden" || m.Status != model.WebDraft {
				t.Errorf("article meta %+v", m)
			}
			// rating was an article field in schema 1, which documents drop: it
			// is kept under another name (decision 0127).
			if fmt.Sprint(pond.Extra["imported_rating"]) != "4" || pond.Extra["rating"] != nil || pond.Extra["status"] != "someday" {
				t.Errorf("article extra %#v", pond.Extra)
			}
		}},
		{model.TypeIdea, func(t *testing.T, shed, pond *model.Item) {
			if !reflect.DeepEqual(shed.Tags, []string{"home/garden"}) || shed.Meta.(*model.IdeaMeta).Status != model.IdeaSeed {
				t.Errorf("idea %+v %+v", shed.Tags, shed.Meta)
			}
		}},
		{model.TypeMemo, func(t *testing.T, shed, pond *model.Item) {
			if shed.Title != "" || !strings.HasPrefix(shed.Body, "Shed\n\nBuild it.") || shed.Meta.(*model.MemoMeta).Due != "2027-03-01" {
				t.Errorf("memo %q %q %+v", shed.Title, shed.Body, shed.Meta)
			}
			if !reflect.DeepEqual(pond.Tags, []string{"home/garden"}) {
				t.Errorf("memo tags %q", pond.Tags)
			}
		}},
		{model.TypeNote, func(t *testing.T, shed, pond *model.Item) {
			m := shed.Meta.(*model.NoteMeta)
			if m.Source != "https://example.org/shed" || m.Category != "Home / Garden" || shed.Extra["status"] != "active" {
				t.Errorf("note %+v %+v", m, shed.Extra)
			}
		}},
	} {
		t.Run(string(c.typ), func(t *testing.T) {
			dir := files(t, src)
			db, bs := testDB(t)
			rep, err := Import(ctx, db, bs, Options{Dir: dir, Notebook: "notes", Type: c.typ})
			if err != nil {
				t.Fatal(err)
			}
			if rep.Added != 3 || rep.Type != c.typ {
				t.Fatalf("report %+v", rep)
			}
			byPath := map[string]*model.Item{}
			its, _ := db.Items(ctx, store.ItemFilter{Type: c.typ, Archived: store.ArchivedInclude})
			for _, it := range its {
				byPath[it.Extra[ExtraImportedFrom].(string)] = it
			}
			shed, pond := byPath["home/garden/shed.md"], byPath["home/garden/pond.md"]
			if shed == nil || pond == nil {
				t.Fatalf("imported %d items of type %s", len(its), c.typ)
			}
			c.check(t, shed, pond)
		})
	}
	db, bs := testDB(t)
	if _, err := Import(ctx, db, bs, Options{Dir: t.TempDir(), Notebook: "notes", Type: "board"}); err == nil {
		t.Error("unknown type accepted")
	}
	if got := categoryTag("Software / Go Tools"); got != "software/go-tools" {
		t.Errorf("categoryTag = %q", got)
	}
}

// Only linked files come along, and one that may hold credentials is named
// without its values (decision 0144). The values are made up.
func TestImportCredentials(t *testing.T) {
	dir := files(t, map[string]string{
		"openbao/README.md":     "# OpenBao\n\n[config](postgres.json) and [key](deploy.key) and [plan](plan.txt)\n",
		"openbao/postgres.json": `{"password": "hunter2", "url": "pg://a:hunter2@db/x"}`,
		"openbao/deploy.key":    "\x00\x01",
		"openbao/plan.txt":      "nothing here",
		"openbao/unlinked.env":  "TOKEN=hunter2",
	})
	for _, dry := range []bool{true, false} {
		db, bs := testDB(t)
		rep, err := Import(ctx, db, bs, Options{Dir: dir, Notebook: "notes", DryRun: dry})
		if err != nil {
			t.Fatal(err)
		}
		n := rep.Notes[0]
		want := []string{"openbao/postgres.json may hold credentials (password, token or key, password in a URL)",
			"openbao/deploy.key may hold credentials (its name)"}
		if !reflect.DeepEqual(n.Problems, want) {
			t.Errorf("dry %v: problems %q", dry, n.Problems)
		}
		if len(n.Attachments) != 3 || !reflect.DeepEqual(rep.Skipped, []string{"openbao/unlinked.env"}) {
			t.Errorf("dry %v: attachments %q, skipped %q", dry, n.Attachments, rep.Skipped)
		}
		if s := fmt.Sprintf("%+v", rep); strings.Contains(s, "hunter2") {
			t.Errorf("the report holds a value: %s", s)
		}
	}
}
