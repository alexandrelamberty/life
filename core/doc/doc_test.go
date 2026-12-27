package doc

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"life/core/model"
)

var update = flag.Bool("update", false, "rewrite golden files in testdata/")

var (
	created = model.Timestamp{Time: time.Date(2026, 11, 23, 18, 20, 0, 0, time.UTC)}
	updated = model.Timestamp{Time: time.Date(2026, 11, 23, 18, 41, 12, 345e6, time.UTC)}
	plus1   = time.FixedZone("CET", 3600)
)

const (
	id1 = "01JD8K2Q7XG4M9T3V5W8Y0ZB1C"
	id2 = "01JD7P3A0B1C2D3E4F5G6H7J8K"
)

func baseItem(t model.ItemType) *model.Item {
	m, _ := model.NewMeta(t)
	return &model.Item{
		ID: id1, Type: t, Title: "Self-hosted read-later", Tags: []string{}, Links: []model.Ref{},
		Meta: m, Extra: map[string]any{}, SchemaVer: model.SchemaVersion,
		Created: created, Updated: updated, Rev: 1841,
	}
}

func goldenCases() map[string]struct {
	it  *model.Item
	opt Options
} {
	idea := baseItem(model.TypeIdea)
	idea.Tags = []string{"reading", "selfhost"}
	idea.Links = []model.Ref{{ItemID: id2}}
	idea.Meta = &model.IdeaMeta{Status: model.IdeaGrowing}
	idea.Extra = map[string]any{"mood": "curious"}
	idea.Body = "Body in **Markdown**, linking to [[" + id2 + "]]."

	memo := baseItem(model.TypeMemo)
	memo.Title = ""
	memo.Rev = 0
	memo.Body = "Buy milk"

	project := baseItem(model.TypeProject)
	project.Title = "Life Suite"
	project.Meta = &model.ProjectMeta{Status: model.ProjectActive, Start: "2026-11-01", Due: "2027-03-31", Area: "dev",
		Sources:  []string{"https://git.example.org/alexandre/life-suite", "https://github.com/example/life-suite-mirror"},
		Websites: []string{"https://life.example.org"}}
	project.Pinned = true
	project.Tags = []string{"dev/go", "selfhost", "sqlite", "caldav", "carddav", "markdown", "offline-first", "wails"}
	project.Links = []model.Ref{{Kind: model.KindCalendar, Slug: "work", UID: "6f1c-uid"}, {ItemID: id2}}

	article := baseItem(model.TypeArticle)
	article.Title = "yes"
	article.Meta = &model.ArticleMeta{WebFields: model.WebFields{Status: model.WebPublished, Published: "2026-01-02",
		Summary: "Notes: on breaks", Cover: id2}, URL: "https://example.com/a?b=c#d", Author: "Ann: B"}
	article.Archived = true
	article.Body = "# Notes\n\n---\n\nA thematic break above."

	note := baseItem(model.TypeNote)
	note.Title = "Extras"
	note.Extra = map[string]any{
		"count": json.Number("3"), "ratio": json.Number("3.0"), "flag": true, "nothing": nil,
		"when": "2026-12-01", "quoted": "123", "list": []any{"a", json.Number("1")},
		"nested": map[string]any{"b": "x", "a": []any{"y"}}, "multi": "line one\nline two",
	}
	note.Body = "  indented first line"

	return map[string]struct {
		it  *model.Item
		opt Options
	}{
		"idea":           {idea, Options{Location: plus1}},
		"memo":           {memo, Options{Location: plus1}},
		"project":        {project, Options{Location: plus1}},
		"article":        {article, Options{Location: time.FixedZone("NPT", 5*3600+45*60)}},
		"note_extras":    {note, Options{Location: plus1}},
		"note_utc_empty": {func() *model.Item { n := baseItem(model.TypeNote); n.Rev = 0; return n }(), Options{Location: time.UTC}},
	}
}

func TestRenderGolden(t *testing.T) {
	for name, c := range goldenCases() {
		t.Run(name, func(t *testing.T) {
			got, err := Render(c.it, "inbox", c.opt)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("testdata", name+".md")
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run with -update to create)", err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("render differs from %s:\n--- got\n%s\n--- want\n%s", path, got, want)
			}
			// Parsing the golden file gives the item back, and rendering
			// again gives the same bytes.
			p, err := Parse(want, "")
			if err != nil {
				t.Fatal(err)
			}
			if p.Collection != "inbox" {
				t.Errorf("collection = %q", p.Collection)
			}
			assertSameItem(t, &p.Item, c.it)
			again, err := Render(&p.Item, p.Collection, c.opt)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(again, want) {
				t.Errorf("render(parse(golden)) differs:\n%s", again)
			}
		})
	}
}

// assertSameItem compares through JSON, which is how the store keeps items.
func assertSameItem(t *testing.T, got, want *model.Item) {
	t.Helper()
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	if !bytes.Equal(g, w) {
		t.Errorf("item differs:\n got  %s\n want %s", g, w)
	}
}

func TestRenderFieldOrder(t *testing.T) {
	it := baseItem(model.TypeProject)
	it.Extra = map[string]any{"zeta": "z", "alpha": "a"}
	b, err := Render(it, "inbox", Options{Location: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, l := range strings.Split(string(b), "\n") {
		if k, _, ok := strings.Cut(l, ":"); ok && !strings.HasPrefix(l, " ") {
			keys = append(keys, k)
		}
	}
	want := []string{"id", "type", "title", "collection", "tags", "links", "pinned", "archived",
		"status", "start", "due", "area", "category", "sources", "websites", "alpha", "zeta", "created", "updated", "rev"}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("keys = %v\nwant   %v", keys, want)
	}
}

func TestRenderRejectsBadExtra(t *testing.T) {
	for _, k := range []string{"title", "status"} {
		it := baseItem(model.TypeIdea)
		it.Meta = &model.IdeaMeta{Status: model.IdeaSeed}
		it.Extra = map[string]any{k: "x"}
		if _, err := Render(it, "inbox", Options{}); err == nil {
			t.Errorf("extra key %q: no error", k)
		}
	}
}

func TestListStyle(t *testing.T) {
	cases := []struct {
		tags []string
		flow bool
	}{
		{nil, true},
		{[]string{"a"}, true},
		{[]string{strings.Repeat("a", 72)}, true}, // "tags: [" + 72 + "]" = 80
		{[]string{strings.Repeat("a", 73)}, false},
		{[]string{strings.Repeat("é", 72)}, true}, // characters, not bytes
	}
	for _, c := range cases {
		it := baseItem(model.TypeNote)
		it.Tags = c.tags
		b, err := Render(it, "inbox", Options{Location: time.UTC})
		if err != nil {
			t.Fatal(err)
		}
		flow := strings.Contains(string(b), "\ntags: [")
		if flow != c.flow {
			t.Errorf("tags %v: flow = %v, want %v\n%s", c.tags, flow, c.flow, b)
		}
	}
}

func TestParse(t *testing.T) {
	doc := func(front, body string) []byte { return []byte("---\n" + front + "---\n" + body) }
	cases := []struct {
		name  string
		src   []byte
		check func(t *testing.T, p *Parsed)
	}{
		{"crlf and bom", []byte("\xef\xbb\xbf---\r\ntype: note\r\ntitle: A\r\n---\r\nline 1\r\nline 2\r\n"), func(t *testing.T, p *Parsed) {
			if p.Item.Body != "line 1\nline 2" || p.Item.Title != "A" {
				t.Errorf("body %q title %q", p.Item.Body, p.Item.Title)
			}
		}},
		{"trailing newlines trimmed", doc("type: note\n", "text\n\n\n"), func(t *testing.T, p *Parsed) {
			if p.Item.Body != "text" {
				t.Errorf("body %q", p.Item.Body)
			}
		}},
		{"error block stripped", []byte("# life: title: required\n# life: fix and save\n\n---\ntype: memo\n---\nx"), func(t *testing.T, p *Parsed) {
			if p.Item.Body != "x" {
				t.Errorf("body %q", p.Item.Body)
			}
		}},
		{"default type", doc("title: T\n", ""), func(t *testing.T, p *Parsed) {
			if p.Item.Type != model.TypeIdea {
				t.Errorf("type %q", p.Item.Type)
			}
		}},
		{"tags normalized, single scalar list", doc("type: note\ntags: Dev/Go\nlinks:\n  - "+id2+"\n  - "+id2+"\n", ""), func(t *testing.T, p *Parsed) {
			if !reflect.DeepEqual(p.Item.Tags, []string{"dev/go"}) || len(p.Item.Links) != 1 {
				t.Errorf("tags %v links %v", p.Item.Tags, p.Item.Links)
			}
		}},
		{"other type's field goes to extra", doc("type: note\nstatus: active\n", ""), func(t *testing.T, p *Parsed) {
			if p.Item.Extra["status"] != "active" {
				t.Errorf("extra %v", p.Item.Extra)
			}
		}},
		{"schema 1 article", doc("type: article\ntitle: A\nauthor: Ann\nsite: Example\npublished: 2026-12-07\nread_status: unread\nrating: 4\n", ""), func(t *testing.T, p *Parsed) {
			// An article written before decision 0127: its read-later fields are
			// dropped, not kept as extra keys, and it is a draft.
			m := p.Item.Meta.(*model.ArticleMeta)
			want := &model.ArticleMeta{WebFields: model.WebFields{Status: model.WebDraft, Published: "2026-12-07"}, Author: "Ann"}
			if !reflect.DeepEqual(m, want) || len(p.Item.Extra) != 0 {
				t.Errorf("meta %+v extra %v", m, p.Item.Extra)
			}
		}},
		{"article null status is a draft", doc("type: article\ntitle: A\nstatus: null\n", ""), func(t *testing.T, p *Parsed) {
			if s := p.Item.Meta.(*model.ArticleMeta).Status; s != model.WebDraft {
				t.Errorf("status %q", s)
			}
		}},
		{"legacy keys only for their type", doc("type: note\nread_status: unread\n", ""), func(t *testing.T, p *Parsed) {
			if p.Item.Extra["read_status"] != "unread" {
				t.Errorf("extra %v", p.Item.Extra)
			}
		}},
		{"offset converted to UTC", doc("type: note\ncreated: 2026-11-23T19:20:00.5+01:00\n", ""), func(t *testing.T, p *Parsed) {
			if got := p.Item.Created.String(); got != "2026-11-23T18:20:00.500Z" {
				t.Errorf("created %s", got)
			}
		}},
		{"null meta and comments", doc("type: idea # comment\nstatus: null\npromoted_to:\n", ""), func(t *testing.T, p *Parsed) {
			if p.Item.Meta.(*model.IdeaMeta).Status != "" {
				t.Errorf("status %q", p.Item.Meta.(*model.IdeaMeta).Status)
			}
		}},
		{"closing dots", []byte("---\ntype: memo\n...\nbody"), func(t *testing.T, p *Parsed) {
			if p.Item.Body != "body" {
				t.Errorf("body %q", p.Item.Body)
			}
		}},
		{"body with dashes", doc("type: memo\n", "a\n---\nb"), func(t *testing.T, p *Parsed) {
			if p.Item.Body != "a\n---\nb" {
				t.Errorf("body %q", p.Item.Body)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			def := model.ItemType("")
			if c.name == "default type" {
				def = model.TypeIdea
			}
			p, err := Parse(c.src, def)
			if err != nil {
				t.Fatal(err)
			}
			c.check(t, p)
		})
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name, src, field, msg string
	}{
		{"no opening line", "type: note\n", "frontmatter", "line 1: the document must start"},
		{"no closing line", "---\ntype: note\n", "frontmatter", "no closing"},
		{"yaml syntax", "---\ntype: note\ntitle: [a\n---\n", "frontmatter", "line"},
		{"not a mapping", "---\n- a\n---\n", "frontmatter", "key: value"},
		{"missing type", "---\ntitle: x\n---\n", "type", "missing"},
		{"unknown type", "---\ntype: recipe\n---\n", "type", `line 2: unknown item type "recipe"`},
		{"duplicate key", "---\ntype: note\ntitle: a\ntitle: b\n---\n", "title", "line 4: duplicate"},
		{"bool", "---\ntype: note\npinned: maybe\n---\n", "pinned", "line 3: want true or false"},
		{"rev", "---\ntype: note\nrev: x\n---\n", "rev", "whole number"},
		{"refresh", "---\ntype: feed\nrefresh: often\n---\n", "refresh", "whole number"},
		{"time", "---\ntype: note\ncreated: yesterday\n---\n", "created", "want a time"},
		{"bad link", "---\ntype: note\nlinks: [nope]\n---\n", "links", "line 3:"},
		{"list of maps", "---\ntype: note\ntags:\n  - a: b\n---\n", "tags", "line 4:"},
		{"title is a list", "---\ntype: note\ntitle: [a]\n---\n", "title", "single value"},
		{"line numbers after error block", "# life: old error\n\n---\ntype: note\npinned: 3\n---\n", "pinned", "line 3:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.src), "")
			var ve *model.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v, want ValidationError", err)
			}
			if ve.Field != c.field || !strings.Contains(ve.Msg, c.msg) {
				t.Errorf("err = %v, want field %q containing %q", err, c.field, c.msg)
			}
		})
	}
	for _, src := range []string{"", "  \n\n", "# life: x\n\n"} {
		if _, err := Parse([]byte(src), model.TypeNote); !errors.Is(err, ErrEmpty) {
			t.Errorf("Parse(%q) = %v, want ErrEmpty", src, err)
		}
	}
}

func TestWikiLinks(t *testing.T) {
	cases := []struct {
		body string
		want []string
	}{
		{"see [[" + id1 + "]] and [[" + id2 + "|label]]", []string{id1, id2}},
		{"[[" + id1 + "]] twice [[" + id1 + "]]", []string{id1}},
		{"[[ " + id1 + " ]]", []string{id1}},
		{"[[not-an-id]] [[01jd8k2q7xg4m9t3v5w8y0zb1c]]", nil},
		{"[[dav:calendars/work/abc]]", []string{"dav:calendars/work/abc"}},
		{"`[[" + id1 + "]]` inline code", nil},
		{"``a ` [[" + id1 + "]]`` double", nil},
		{"unmatched ` [[" + id1 + "]]", []string{id1}},
		{"```\n[[" + id1 + "]]\n```\n[[" + id2 + "]]", []string{id2}},
		{"~~~go\n[[" + id1 + "]]\n~~~", nil},
		{"````\n```\n[[" + id1 + "]]\n````", nil},
		{"    ```\n[[" + id1 + "]]", []string{id1}}, // indented 4: not a fence
	}
	for _, c := range cases {
		var got []string
		for _, r := range WikiLinks(c.body) {
			got = append(got, r.String())
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("WikiLinks(%q) = %v, want %v", c.body, got, c.want)
		}
	}
}

func TestSlug(t *testing.T) {
	cases := map[string]string{
		"Self-hosted read-later":  "self-hosted-read-later",
		"Été à Paris!":            "ete-a-paris",
		"  --  ":                  "untitled",
		"":                        "untitled",
		"日本語":                     "untitled",
		"Go 1.26: what's new?":    "go-1-26-what-s-new",
		strings.Repeat("ab ", 40): "ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab",
	}
	for in, want := range cases {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestApplyTemplate(t *testing.T) {
	it := baseItem(model.TypeProject)
	it.Title = ""
	it.Meta = &model.ProjectMeta{Status: model.ProjectPlanned}
	tmpl := []byte("---\nid: ignored\ntitle: Weekly\ncollection: work\ntags: [review]\nstatus: active\narea: home\nchecklist: true\n---\n## Goals\n")
	coll, err := ApplyTemplate(it, tmpl)
	if err != nil {
		t.Fatal(err)
	}
	m := it.Meta.(*model.ProjectMeta)
	if coll != "work" || it.ID != id1 || it.Title != "Weekly" || m.Status != model.ProjectActive || m.Area != "home" ||
		it.Extra["checklist"] != true || it.Body != "## Goals" || it.Tags[0] != "review" {
		t.Errorf("got coll=%q item=%+v meta=%+v", coll, it, m)
	}
	// Fields the template does not set keep their defaults.
	it2 := baseItem(model.TypeIdea)
	it2.Meta = &model.IdeaMeta{Status: model.IdeaSeed}
	if _, err := ApplyTemplate(it2, []byte("---\ntitle: x\n---\n")); err != nil {
		t.Fatal(err)
	}
	if it2.Meta.(*model.IdeaMeta).Status != model.IdeaSeed {
		t.Errorf("status lost: %+v", it2.Meta)
	}
	if _, err := ApplyTemplate(it2, []byte("---\ntype: note\n---\n")); err == nil {
		t.Error("template of another type accepted")
	}
}

func jsonOf(it *model.Item) ([]byte, error) { return json.Marshal(it) }

// TestRenderHidesTaskList: a project's task_list from before decision 0077
// is no frontmatter line, and parsing the document drops it.
func TestRenderHidesTaskList(t *testing.T) {
	c := goldenCases()["project"]
	c.it.Meta.(*model.ProjectMeta).TaskList = "work"
	out, err := Render(c.it, "inbox", c.opt)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "task_list") {
		t.Errorf("task_list rendered:\n%s", out)
	}
	back, err := Parse(out, "")
	if err != nil {
		t.Fatal(err)
	}
	if tl := back.Item.Meta.(*model.ProjectMeta).TaskList; tl != "" {
		t.Errorf("TaskList after parse = %q", tl)
	}
}
