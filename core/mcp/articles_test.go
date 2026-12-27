package mcp

import (
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"life/core/client"
	"life/core/model"
)

// articlesFixture is a client with three articles and a note, the
// articles toolset served.
type articlesFixture struct {
	c      *client.Client
	cs     *sdk.ClientSession
	writes int
	go1    *model.Item // "Go at scale", a draft, https://example.org/go-scale
	old    *model.Item // "Old post", published 2026-12-01, archived, https://example.org/old/
	soon   *model.Item // "Soon", published on 2099-01-01: scheduled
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
		m.URL, m.Status, m.Published = "https://example.org/old/", model.WebPublished, "2026-12-01"
		it.Archived = true
	})
	f.soon = add(model.TypeArticle, "Soon", "Not yet.", func(it *model.Item) {
		m := it.Meta.(*model.ArticleMeta)
		m.Status, m.Published = model.WebPublished, "2099-01-01"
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
		{"default", map[string]any{"sort": "title"}, "Go at scale, Soon", ""},
		{"drafts", map[string]any{"status": "draft", "archived": "include"}, "Go at scale", ""},
		{"published", map[string]any{"status": "published", "archived": "include"}, "Old post", ""},
		{"scheduled", map[string]any{"status": "scheduled", "archived": "include"}, "Soon", ""},
		{"a reading state is no status", map[string]any{"status": "unread"}, "", `"unread": want draft, scheduled or published`},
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
	if fs := out.Items[0].Fields; fs["url"] != "https://example.org/old/" || fs["status"] != "published" || fs["published"] != "2026-12-01" {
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
	decode(t, f.cs, "article_create", map[string]any{"title": "Readability", "body": "My text.",
		"fields": map[string]string{"url": "https://example.org/read", "author": "Ada", "summary": "On reading.",
			"published": "2026-11-30"}}, &out)
	_, m := articleMeta(t, f.c, out.ID)
	if m.URL != "https://example.org/read" || m.Author != "Ada" || m.Summary != "On reading." || m.Published != "2026-11-30" ||
		m.Status != model.WebDraft {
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
		{"bad status", map[string]string{"status": "unread"}, "want draft or published"},
		{"bad cover", map[string]string{"cover": "cover.jpg"}, "not an attachment ID"},
		{"not a URL", map[string]string{"url": "example.org/x"}, "is not an absolute URL"},
		{"schema 1 field", map[string]string{"rating": "4"}, `"rating": an article has the fields status, published, summary, cover, url, author, category`},
		{"note field", map[string]string{"source": "https://x.org"}, `"source": an article has the fields status, published, summary, cover, url, author, category`},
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
	const today = "2026-12-01" // the test client's clock
	steps := []struct {
		args   map[string]any
		status model.WebStatus
		day    string
		err    string
	}{
		{map[string]any{"status": "published"}, model.WebPublished, today, ""}, // no date: today
		{map[string]any{"status": "published"}, model.WebPublished, today, ""}, // again: no write
		{map[string]any{"status": "draft"}, model.WebDraft, today, ""},         // the date stays
		{map[string]any{"status": "published", "published": "2099-02-01"}, model.WebPublished, "2099-02-01", ""},
		{map[string]any{"status": "read"}, model.WebPublished, "2099-02-01", `"read": want draft or published`},
		{map[string]any{"status": "published", "published": "someday"}, model.WebPublished, "2099-02-01", "published"},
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
		if _, m := articleMeta(t, f.c, f.go1.ID); m.Status != s.status || string(m.Published) != s.day {
			t.Errorf("step %d: %s %s, want %s %s", i, m.Status, m.Published, s.status, s.day)
		}
	}
	if f.writes != 4 { // one per successful write call
		t.Errorf("writes %d, want 4", f.writes)
	}
	if got := fails(t, f.cs, "article_set_status", map[string]any{"ref": f.note.ID, "status": "published"}); !strings.Contains(got, "not a article") {
		t.Errorf("a note: %q", got)
	}
}
