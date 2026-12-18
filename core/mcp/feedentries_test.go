package mcp

import (
	"strings"
	"testing"
	"time"

	"life/core/model"
	"life/core/store"
)

// The feeds toolset lists entries, reads one as text and marks them
// (decision 0117).
func TestFeedEntryTools(t *testing.T) {
	c := openClient(t)
	writes := 0
	cs := connect(t, c, Options{Toolsets: []string{"feeds"}, Wrote: func() { writes++ }})
	var f, g itemSummary
	decode(t, cs, "feed_create", map[string]any{"title": "Go blog", "fields": map[string]string{"url": "https://go.dev/blog/feed.atom", "category": "Dev"}}, &f)
	decode(t, cs, "feed_create", map[string]any{"title": "Other", "fields": map[string]string{"url": "https://other.example/feed"}}, &g)
	writes = 0
	var es []*model.Entry
	for i, feed := range []string{f.ID, f.ID, g.ID} {
		at := model.Timestamp{Time: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).AddDate(0, 0, -10*(i+1))} // the test clock's day
		e := &model.Entry{ID: model.NewID(), FeedID: feed, Key: string(rune('a' + i)), Title: "Entry " + string(rune('A'+i)),
			URL: "https://go.dev/blog/" + string(rune('a'+i)), Published: at, Updated: at, Created: at, Rev: int64(i + 1),
			Content: `<p>Body with <a href="/x">a link</a>.</p>` + strings.Repeat("<p>word</p>", 10)}
		if err := c.DB.Update(ctx, func(tx *store.Tx) error { return tx.ApplyEntry(e) }); err != nil {
			t.Fatal(err)
		}
		es = append(es, e)
	}

	var list entriesListOutput
	decode(t, cs, "feed_entries_list", map[string]any{"limit": 2}, &list)
	if len(list.Entries) != 2 || list.Entries[0].ID != es[0].ID || list.Entries[0].Feed != "Go blog" || list.NextBefore == "" ||
		!strings.HasPrefix(list.Entries[0].Excerpt, "Body with a link") {
		t.Fatalf("first page: %+v", list)
	}
	var next entriesListOutput
	decode(t, cs, "feed_entries_list", map[string]any{"limit": 2, "before": list.NextBefore}, &next)
	if len(next.Entries) != 1 || next.Entries[0].ID != es[2].ID || next.NextBefore != "" {
		t.Errorf("second page: %+v", next)
	}
	decode(t, cs, "feed_entries_list", map[string]any{"category": "dev"}, &list)
	if len(list.Entries) != 2 {
		t.Errorf("category: %+v", list.Entries)
	}

	var full entryFull
	decode(t, cs, "feed_entry_get", map[string]any{"id": es[0].ID, "max_chars": 30}, &full)
	if !strings.HasPrefix(full.Text, "Body with a link <https://go.d") || !full.Truncated || full.NextOffset != 30 || full.Read {
		t.Errorf("get: %+v", full)
	}
	if writes != 0 {
		t.Errorf("reading wrote %d times", writes)
	}

	var res entriesMarkOutput
	decode(t, cs, "feed_entries_mark", map[string]any{"ids": []string{es[0].ID}, "read": true, "starred": true}, &res)
	if res.Changed != 1 {
		t.Errorf("mark: %+v", res)
	}
	decode(t, cs, "feed_entries_mark", map[string]any{"ids": []string{es[0].ID}, "read": true}, &res)
	if res.Changed != 0 {
		t.Errorf("marked twice: %+v", res)
	}
	decode(t, cs, "feed_entries_list", map[string]any{"state": "starred"}, &list)
	if len(list.Entries) != 1 || !list.Entries[0].Starred || !list.Entries[0].Read {
		t.Errorf("starred: %+v", list.Entries)
	}
	decode(t, cs, "feed_entries_mark", map[string]any{"all_read": true, "older_than_days": 25}, &res)
	if res.Changed != 1 {
		t.Errorf("older than 25 days: %+v", res)
	}
	decode(t, cs, "feed_entries_mark", map[string]any{"all_read": true, "feed": f.ID}, &res)
	if res.Changed != 1 {
		t.Errorf("all of a feed: %+v", res)
	}
	decode(t, cs, "feed_entries_list", map[string]any{}, &list)
	if len(list.Entries) != 0 {
		t.Errorf("unread left: %+v", list.Entries)
	}

	for _, tt := range []struct {
		tool string
		args map[string]any
		err  string
	}{
		{"feed_entries_list", map[string]any{"state": "new"}, "state"},
		{"feed_entries_list", map[string]any{"feed": "nope"}, "no feed"},
		{"feed_entries_list", map[string]any{"category": "Sport"}, "no feed in category"},
		{"feed_entries_list", map[string]any{"before": "x"}, "next_before"},
		{"feed_entry_get", map[string]any{"id": model.NewID()}, "no entry"},
		{"feed_entries_mark", map[string]any{"ids": []string{es[1].ID}}, "read, starred"},
		{"feed_entries_mark", map[string]any{"read": true}, "ids"},
		{"feed_entries_mark", map[string]any{"all_read": true, "ids": []string{es[1].ID}}, "all_read"},
		{"feed_entries_mark", map[string]any{"ids": []string{es[1].ID}, "read": true, "feed": f.ID}, "go with all_read"},
	} {
		if got := fails(t, cs, tt.tool, tt.args); !strings.Contains(got, tt.err) {
			t.Errorf("%s %v: error %q, want %q", tt.tool, tt.args, got, tt.err)
		}
	}
}
