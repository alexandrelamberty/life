package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"life/core/exportfmt"
	"life/core/items"
	"life/core/model"
	"life/core/render"
)

// With layout domains the build writes the feed of every section's items
// for the home site's Everything feed, newest first.
func TestGenerateFeed(t *testing.T) {
	f, dir, cfg := domainsSite(t)
	cfg.Sections = append(cfg.Sections, Section{Name: "articles", Types: []string{"article"}})
	if err := EnsureSectionSites(dir, cfg); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "sections", "notes", "config.yaml"), []byte("baseURL: https://notes.example.org/\n"), 0o644)
	f.item(t, "garden", "Bee", "Bees *make* honey.\n\nMore.", true, func(it *model.Item) {
		it.Tags = []string{"insects"}
		it.Extra[AnnounceKey] = true
	})
	f.item(t, "garden", "Plan", "", true, func(it *model.Item) {
		if err := items.Convert(it, model.TypeProject); err != nil {
			t.Fatal(err)
		}
		it.Extra[DescriptionKey] = "The plan."
	})
	f.item(t, "garden", "Old news", "", false, func(it *model.Item) {
		if err := items.Convert(it, model.TypeArticle); err != nil {
			t.Fatal(err)
		}
		w := it.Meta.(model.WebMeta).Web()
		w.Status, w.Published, w.Summary = model.WebPublished, "2020-03-04", "From 2020."
	})
	cfg.Today = "2026-12-21"
	if _, err := Generate(ctx, f.db, dir, cfg, exportfmt.Files{}, false); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "sections", "home", "data", "feed.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := yaml.Unmarshal(b, &got); err != nil || len(got) != 3 {
		t.Fatalf("feed.yaml (%v):\n%s", err, b)
	}
	last := got[2]
	if last["title"] != "Old news" || last["url"] != "http://localhost:1317/articles/old-news/" ||
		last["date"] != "2020-03-04T00:00:00Z" || last["section"] != "article" || last["summary"] != "From 2020." {
		t.Errorf("article entry %v", last)
	}
	var bee map[string]any
	for _, e := range got[:2] {
		if e["title"] == "Bee" {
			bee = e
		}
	}
	if bee == nil || bee["url"] != "https://notes.example.org/notes/bee/" || bee["summary"] != "Bees make honey." ||
		bee["announce"] != true || bee["section"] != "note" || len(bee["tags"].([]any)) != 1 || bee["updated"] == "" {
		t.Errorf("note entry %v\n%s", bee, b)
	}
	if _, err := time.Parse(time.RFC3339, bee["date"].(string)); err != nil {
		t.Errorf("date %v", bee["date"])
	}
	note, _ := os.ReadFile(filepath.Join(dir, "sections", "notes", "content", "notes", "bee", "index.md"))
	if !strings.Contains(string(note), "announce: true") {
		t.Errorf("announce not in the page:\n%s", note)
	}

	// A one-site layout has no such file.
	single := t.TempDir()
	if _, err := Generate(ctx, f.db, single, &Config{Today: "2026-12-21", Sections: []Section{{Name: "notes", Types: []string{"note"}}}}, exportfmt.Files{}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(single, "data", "feed.yaml")); err == nil {
		t.Error("feed.yaml in a single site")
	}
}

func TestFeedItemImage(t *testing.T) {
	r := render.New()
	p := Page{Item: &model.Item{}, Section: "photos", Slug: "summer"}
	fs := []File{{Name: "b.jpg"}, {Name: "a dock.JPG"}, {Name: "t.json", Sheet: &SheetSource{}}}
	cases := []struct {
		cover any
		want  string
	}{
		{"b.jpg", "https://p.example/photos/summer/b.jpg"},
		{true, "https://p.example/photos/summer/a%20dock.JPG"},
		{"gone.jpg", ""},
		{nil, ""},
	}
	for _, c := range cases {
		f := front{Title: "Summer", Date: "2026-08-01", Params: map[string]any{"life_type": "gallery", CoverKey: c.cover}}
		e, ok := feedItem(p, f, fs, "https://p.example/", r)
		if !ok || e.Image != c.want {
			t.Errorf("cover %v: %q, want %q", c.cover, e.Image, c.want)
		}
	}
	// A section's own page is not an item of the feed.
	if _, ok := feedItem(Page{Item: &model.Item{}, Index: true}, front{Date: "2026-08-01", Params: map[string]any{"life_type": "page"}}, nil, "https://p.example/", r); ok {
		t.Error("index page in the feed")
	}
}
