package mcp

import (
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"life/core/client"
	"life/core/model"
)

// articlesFixture is a client with two articles and a note, the articles
// toolset served.
type articlesFixture struct {
	c      *client.Client
	cs     *sdk.ClientSession
	writes int
	go1    *model.Item // "Go at scale", unread, https://example.org/go-scale
	old    *model.Item // "Old post", read, rating 3, archived, https://example.org/old/
	note   *model.Item
}

func newArticlesFixture(t *testing.T) *articlesFixture {
	t.Helper()
	f := &articlesFixture{c: openClient(t)}
	add := func(typ model.ItemType, title, body string, set func(*model.Item)) *model.Item {
		t.Helper()
		it, slug, err := f.c.NewItem(typ)
		if err != nil {
			t.Fatal(err)
		}
		it.Title, it.Body = title, body
		if set != nil {
			set(it)
		}
		if err := f.c.Items.Save(ctx, it, slug); err != nil {
			t.Fatal(err)
		}
		return it
	}
	f.go1 = add(model.TypeArticle, "Go at scale", "Notes on scaling Go services.", func(it *model.Item) {
		m := it.Meta.(*model.ArticleMeta)
		m.URL, m.Category = "https://example.org/go-scale", "Software / Go"
	})
	f.old = add(model.TypeArticle, "Old post", "Scaling databases.", func(it *model.Item) {
		m := it.Meta.(*model.ArticleMeta)
		m.URL, m.ReadStatus, m.Rating = "https://example.org/old/", model.ReadRead, 3
		it.Archived = true
	})
	f.note = add(model.TypeNote, "Scaling note", "Scaling is hard.", func(it *model.Item) {
		it.Meta.(*model.NoteMeta).Category = "Software"
	})
	f.cs = connect(t, f.c, Options{Toolsets: []string{"articles"}, Wrote: func() { f.writes++ }})
	return f
}

func articleMeta(t *testing.T, c *client.Client, id string) (*model.Item, *model.ArticleMeta) {
	t.Helper()
	it, err := c.Items.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return it, it.Meta.(*model.ArticleMeta)
}

func TestArticlesList(t *testing.T) {
	f := newArticlesFixture(t)
	tests := []struct {
		name string
		args map[string]any
		want string
		err  string
	}{
		{"default", map[string]any{}, "Go at scale", ""},
		{"unread", map[string]any{"read_status": "unread", "archived": "include"}, "Go at scale", ""},
		{"read", map[string]any{"read_status": "read", "archived": "include"}, "Old post", ""},
		{"reading", map[string]any{"read_status": "reading", "archived": "include"}, "", ""},
		{"bad state", map[string]any{"read_status": "done"}, "", `"done": want unread, reading or read`},
		{"category and its levels (decision 0080)", map[string]any{"category": "software", "archived": "include"}, "Go at scale", ""},
		{"no article in the category", map[string]any{"category": "Linux"}, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err != "" {
				if got := fails(t, f.cs, "articles_list", tt.args); !strings.Contains(got, tt.err) {
					t.Errorf("error %q, want %q", got, tt.err)
				}
				return
			}
			var out listOutput
			decode(t, f.cs, "articles_list", tt.args, &out)
			if got := ids(out.Items); got != tt.want {
				t.Errorf("items %q, want %q", got, tt.want)
			}
		})
	}
	// article_categories counts articles only, not the note's category.
	var cats categoriesOutput
	decode(t, f.cs, "article_categories", map[string]any{}, &cats)
	if len(cats.Categories) != 1 || cats.Categories[0].Category != "Software / Go" {
		t.Errorf("categories %+v", cats)
	}
	var out listOutput
	decode(t, f.cs, "articles_list", map[string]any{"archived": "only"}, &out)
	if fs := out.Items[0].Fields; fs["url"] != "https://example.org/old/" || fs["read_status"] != "read" || fs["rating"] != float64(3) {
		t.Errorf("fields %v", fs)
	}
}

func TestArticlesSearchLeavesOutNotes(t *testing.T) {
	f := newArticlesFixture(t)
	var out searchOutput
	decode(t, f.cs, "articles_search", map[string]any{"query": "scaling is:archived"}, &out)
	if len(out.Results) != 1 || out.Results[0].ID != f.old.ID {
		t.Errorf("results %+v", out.Results)
	}
	if got := fails(t, f.cs, "article_get", map[string]any{"ref": f.note.ID}); !strings.Contains(got, "is a note, not a article") {
		t.Errorf("error %q", got)
	}
}

func TestArticleCreate(t *testing.T) {
	f := newArticlesFixture(t)
	var out itemSummary
	decode(t, f.cs, "article_create", map[string]any{"title": "Readability", "body": "My notes.",
		"fields": map[string]string{"url": "https://example.org/read", "author": "Ada", "site": "Example",
			"published": "2026-11-30", "rating": "4"}}, &out)
	_, m := articleMeta(t, f.c, out.ID)
	if m.URL != "https://example.org/read" || m.Author != "Ada" || m.Site != "Example" || m.Published != "2026-11-30" ||
		m.Rating != 4 || m.ReadStatus != model.ReadUnread {
		t.Errorf("meta %+v", m)
	}
	if f.writes != 1 {
		t.Errorf("writes %d", f.writes)
	}

	tests := []struct {
		name   string
		fields map[string]string
		err    string
	}{
		{"same URL", map[string]string{"url": "https://example.org/go-scale"}, "already saved: " + f.go1.ID},
		{"same URL, archived, slash", map[string]string{"url": " https://example.org/old"}, "already saved: " + f.old.ID},
		{"bad date", map[string]string{"published": "30.11.2026"}, "published"},
		{"bad rating", map[string]string{"rating": "9"}, "rating"},
		{"bad state", map[string]string{"read_status": "done"}, "read_status"},
		{"not a URL", map[string]string{"url": "example.org/x"}, "is not an absolute URL"},
		{"note field", map[string]string{"source": "https://x.org"}, `"source": an article has the fields url, author, site, category, published, read_status, rating`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n, _ := f.c.OutboxSeq(ctx)
			if got := fails(t, f.cs, "article_create", map[string]any{"title": "x", "fields": tt.fields}); !strings.Contains(got, tt.err) {
				t.Errorf("error %q, want %q", got, tt.err)
			}
			if m, _ := f.c.OutboxSeq(ctx); m != n {
				t.Error("a failed create wrote")
			}
		})
	}
}

func TestArticleSetStatus(t *testing.T) {
	f := newArticlesFixture(t)
	steps := []struct {
		args   map[string]any
		status model.ReadStatus
		rating int
		err    string
	}{
		{map[string]any{"read_status": "reading"}, model.ReadReading, 0, ""},
		{map[string]any{"read_status": "read", "rating": 5}, model.ReadRead, 5, ""},
		{map[string]any{"read_status": "read"}, model.ReadRead, 5, ""}, // the rating stays
		{map[string]any{"read_status": "read", "rating": 0}, model.ReadRead, 0, ""},
		{map[string]any{"read_status": "finished"}, model.ReadRead, 0, `"finished": want unread, reading or read`},
		{map[string]any{"read_status": "read", "rating": 6}, model.ReadRead, 0, "want 1 to 5, or 0 for none"},
	}
	for i, s := range steps {
		s.args["ref"] = "go at scale"
		if s.err != "" {
			if got := fails(t, f.cs, "article_set_status", s.args); !strings.Contains(got, s.err) {
				t.Errorf("step %d: error %q, want %q", i, got, s.err)
			}
		} else {
			var out itemSummary
			decode(t, f.cs, "article_set_status", s.args, &out)
		}
		if _, m := articleMeta(t, f.c, f.go1.ID); m.ReadStatus != s.status || m.Rating != s.rating {
			t.Errorf("step %d: %s %d, want %s %d", i, m.ReadStatus, m.Rating, s.status, s.rating)
		}
	}
	if f.writes != 4 {
		t.Errorf("writes %d, want 4", f.writes)
	}
	if got := fails(t, f.cs, "article_set_status", map[string]any{"ref": f.note.ID, "read_status": "read"}); !strings.Contains(got, "not a article") {
		t.Errorf("a note: %q", got)
	}
}

func TestArticleUpdate(t *testing.T) {
	f := newArticlesFixture(t)
	var out itemSummary
	decode(t, f.cs, "article_update", map[string]any{"ref": f.go1.ID, "updated": f.go1.Updated.String(),
		"fields": map[string]string{"author": "Rob", "url": ""}, "append": "Read again later."}, &out)
	it, m := articleMeta(t, f.c, f.go1.ID)
	if m.Author != "Rob" || m.URL != "" || !strings.HasSuffix(it.Body, "\n\nRead again later.\n") {
		t.Errorf("%+v %q", m, it.Body)
	}
	if got := fails(t, f.cs, "article_update", map[string]any{"ref": f.go1.ID, "updated": it.Updated.String(),
		"fields": map[string]string{"read_status": "half"}}); !strings.Contains(got, "read_status") {
		t.Errorf("error %q", got)
	}
}

func TestBothItemToolsets(t *testing.T) {
	es, err := Tools(Options{})
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, e := range es {
		count[e.Name]++
	}
	for _, n := range []string{"notebooks_list", "tags_list", "note_get", "article_set_status"} {
		if count[n] != 1 {
			t.Errorf("%s offered %d times", n, count[n])
		}
	}
	if _, err := New(openClient(t), Options{}); err != nil {
		t.Fatal(err)
	}
}
