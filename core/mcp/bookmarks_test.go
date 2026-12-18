package mcp

import (
	"strings"
	"testing"

	"life/core/model"
)

func TestBookmarksAndFeeds(t *testing.T) {
	c := openClient(t)
	writes := 0
	cs := connect(t, c, Options{Toolsets: []string{"bookmarks", "feeds"}, Wrote: func() { writes++ }})

	var b itemSummary
	decode(t, cs, "bookmark_create", map[string]any{"title": "Go docs",
		"fields": map[string]string{"url": "https://go.dev/doc/", "category": "toolbar/dev", "read_status": "unread"}}, &b)
	it, err := c.Items.Get(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if m := it.Meta.(*model.BookmarkMeta); it.Type != model.TypeBookmark || m.URL != "https://go.dev/doc/" ||
		m.Category != "toolbar / dev" || m.ReadStatus != model.ReadUnread {
		t.Errorf("bookmark %s %+v", it.Type, m)
	}
	var f itemSummary
	decode(t, cs, "feed_create", map[string]any{"title": "Go blog",
		"fields": map[string]string{"url": "https://go.dev/blog/feed.atom", "kind": "atom", "refresh": "60"}}, &f)
	if writes != 2 {
		t.Errorf("writes %d", writes)
	}
	if b.Notebook != "bookmarks" || f.Notebook != "feeds" {
		t.Errorf("notebooks: bookmark %q, feed %q", b.Notebook, f.Notebook)
	}

	var later listOutput
	decode(t, cs, "bookmarks_list", map[string]any{"read_status": "unread"}, &later)
	if len(later.Items) != 1 || later.Items[0].ID != b.ID {
		t.Errorf("read-later list %+v", later.Items)
	}
	var feeds listOutput
	decode(t, cs, "feeds_list", map[string]any{}, &feeds)
	if len(feeds.Items) != 1 || feeds.Items[0].ID != f.ID {
		t.Errorf("feeds %+v", feeds.Items)
	}

	tests := []struct {
		tool   string
		fields map[string]string
		err    string
	}{
		{"bookmark_create", map[string]string{"url": "https://go.dev/doc"}, "already saved: " + b.ID},
		{"bookmark_create", map[string]string{"url": "https://go.dev", "read_status": "later"}, "read_status"},
		{"feed_create", map[string]string{"url": " https://go.dev/blog/feed.atom/"}, "already saved: " + f.ID},
		{"feed_create", map[string]string{"url": "https://x.org/feed", "refresh": "1"}, "refresh"},
		{"feed_create", map[string]string{"url": "https://x.org/feed", "kind": "podcast"}, "kind"},
	}
	for _, tt := range tests {
		if got := fails(t, cs, tt.tool, map[string]any{"title": "x", "fields": tt.fields}); !strings.Contains(got, tt.err) {
			t.Errorf("%s %v: error %q, want %q", tt.tool, tt.fields, got, tt.err)
		}
	}
	// A bookmark and a feed may share a URL: the check is per type.
	decode(t, cs, "bookmark_create", map[string]any{"title": "Go blog feed",
		"fields": map[string]string{"url": "https://go.dev/blog/feed.atom"}}, &b)
}
