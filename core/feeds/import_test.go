package feeds

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"life/core/items"
	"life/core/model"
	"life/core/store"
)

func TestCategory(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{"Dev", "Go"}, "Dev / Go"},
		{[]string{" News ", "", "a/b"}, "News / a-b"},
	}
	for _, c := range cases {
		if got := Category(c.in); got != c.want {
			t.Errorf("%q: %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPlan(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	os := []Outline{
		{Title: "Go", URL: "https://go.dev/blog/feed.atom", Folder: []string{"Dev"}},
		{Title: "Known", URL: "https://known.example/rss"},
		{Title: "Go again", URL: "http://www.go.dev/blog/feed.atom/"},
		{Title: "Bad", URL: "ftp://x/feed"},
		{Title: "", URL: ""},
		{Title: "", URL: "https://untitled.example/feed"},
	}
	steps := plan(os, map[string]string{items.URLKey("https://known.example/rss"): "K"}, now)
	var got []Action
	for _, s := range steps {
		got = append(got, s.Action)
	}
	want := []Action{ActionAdd, ActionExists, ActionDuplicate, ActionFailed, ActionFailed, ActionAdd}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("actions %v, want %v", got, want)
	}
	if steps[1].ID != "K" || steps[2].ID != steps[0].ID {
		t.Errorf("IDs: exists %q, duplicate %q (first %q)", steps[1].ID, steps[2].ID, steps[0].ID)
	}
	m := steps[0].item.Meta.(*model.FeedMeta)
	if m.URL != "https://go.dev/blog/feed.atom" || m.Category != "Dev" || m.Kind != "" || steps[0].item.Title != "Go" {
		t.Errorf("item: %+v %+v", steps[0].item, m)
	}
	if steps[5].item.Title != "https://untitled.example/feed" {
		t.Errorf("untitled: %q", steps[5].item.Title)
	}
	if steps[0].item.ID >= steps[5].item.ID {
		t.Error("IDs out of the file's order")
	}
}

func TestImport(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := items.New(db, "inbox")
	f, err := os.Open("testdata/subscriptions.opml")
	if err != nil {
		t.Fatal(err)
	}
	outs, err := ReadOPML(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	dry, err := Import(ctx, svc, outs, ImportOptions{DryRun: true})
	if err != nil || dry.Added != 4 || dry.Duplicates != 1 {
		t.Fatalf("dry run %+v, %v", dry, err)
	}
	if n, _ := db.Items(ctx, store.ItemFilter{Type: model.TypeFeed}); len(n) != 0 {
		t.Fatalf("dry run wrote %d items", len(n))
	}
	rep, err := Import(ctx, svc, outs, ImportOptions{})
	if err != nil || rep.Added != 4 || rep.Notebook != DefaultNotebook {
		t.Fatalf("import %+v, %v", rep, err)
	}
	all, err := db.Items(ctx, store.ItemFilter{Type: model.TypeFeed})
	if err != nil || len(all) != 4 {
		t.Fatalf("%d feeds, %v", len(all), err)
	}
	nb, err := db.Collection(ctx, all[0].CollectionID)
	if err != nil || nb.Slug != "feeds" || nb.DisplayName != "Feeds" {
		t.Errorf("notebook %+v, %v", nb, err)
	}
	if ob, _ := db.Outbox(ctx); len(ob) != 5 {
		t.Errorf("outbox rows: %d, want the notebook and 4 feeds", len(ob))
	}
	again, err := Import(ctx, svc, outs, ImportOptions{})
	if err != nil || again.Added != 0 || again.Existing != 5 {
		t.Errorf("again: %+v, %v", again, err)
	}

	// Export: the folders come back from the categories.
	back := FromItems(all)
	SortOutlines(back)
	var gotFolders [][]string
	for _, o := range back {
		gotFolders = append(gotFolders, o.Folder)
	}
	wantFolders := [][]string{nil, {"Dev"}, {"Dev", "Go"}, {"News", "World"}}
	if !reflect.DeepEqual(gotFolders, wantFolders) {
		t.Errorf("export folders %v, want %v", gotFolders, wantFolders)
	}
}

func TestSaveAndFill(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := items.New(db, "inbox")
	it, err := svc.NewItem(model.TypeFeed)
	if err != nil {
		t.Fatal(err)
	}
	it.Meta.(*model.FeedMeta).URL, it.Title = "https://example.org/", "https://example.org/"
	Fill(it, Candidate{URL: "https://example.org/feed.xml", Kind: KindRSS, Title: "Example Blog", Site: "https://example.org/"})
	m := it.Meta.(*model.FeedMeta)
	if it.Title != "Example Blog" || m.URL != "https://example.org/feed.xml" || m.Kind != model.FeedRSS || m.Site != "https://example.org/" {
		t.Errorf("fill: %q %+v", it.Title, m)
	}
	it.Title = "Mine"
	Fill(it, Candidate{URL: "https://example.org/feed.xml", Kind: KindAtom, Title: "Theirs"})
	if it.Title != "Mine" || m.Kind != model.FeedAtom || m.Site != "https://example.org/" {
		t.Errorf("a title of the user's own is kept, the site too when the feed has none: %q %+v", it.Title, m)
	}
	if err := Save(ctx, svc, it, ""); err != nil {
		t.Fatal(err)
	}
	nb, err := db.Collection(ctx, it.CollectionID)
	if err != nil || nb.Slug != DefaultNotebook {
		t.Errorf("saved in %+v, %v", nb, err)
	}
	other, _ := svc.NewItem(model.TypeFeed)
	other.Meta.(*model.FeedMeta).URL, other.Title = "https://other.example/rss", "Other"
	if err := Save(ctx, svc, other, "inbox"); err != nil {
		t.Fatal(err)
	}
	if nb, _ := db.Collection(ctx, other.CollectionID); nb == nil || nb.Slug != "inbox" {
		t.Errorf("named notebook: %+v", nb)
	}
}
