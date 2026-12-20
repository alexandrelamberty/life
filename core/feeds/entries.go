package feeds

import (
	"context"
	"sort"
	"strings"
	"time"

	"life/core/model"
	"life/core/render"
	"life/core/store"
)

// Reading entries on a device (decision 0117): the server writes the
// entries (decision 0116); a device lists them, and changes only their read
// and starred state. The CLI, the app and the MCP tools share these.

// Subscription is a feed item with its entry counts.
type Subscription struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	URL      string   `json:"url"`
	Kind     string   `json:"kind"`
	Site     string   `json:"site"`
	Category string   `json:"category"`
	Archived bool     `json:"archived"`
	Refresh  int      `json:"refresh"`        // minutes; 0 = the server's default
	Open     string   `json:"open"`           // "", reader or original (decision 0118)
	Muted    bool     `json:"muted"`          // out of the unread views and counts
	Hide     []string `json:"hide,omitempty"` // title rules: matching new entries arrive read
	Created  string   `json:"created"`        // when the feed was added (RFC 3339)
	Total    int      `json:"total"`
	Unread   int      `json:"unread"`
}

// Subscriptions lists the feed items, by category then title (case
// ignored), with their counts; archived ones only when asked.
func Subscriptions(ctx context.Context, db *store.DB, archived bool) ([]Subscription, error) {
	out, err := List(ctx, db, archived)
	if err != nil {
		return nil, err
	}
	counts, err := db.EntryCounts(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		c := counts[out[i].ID]
		out[i].Total, out[i].Unread = c.Total, c.Unread
	}
	return out, nil
}

// List is Subscriptions without the counts, which read every entry: for
// what needs the feeds only.
func List(ctx context.Context, db *store.DB, archived bool) ([]Subscription, error) {
	f := store.ItemFilter{Type: model.TypeFeed}
	if archived {
		f.Archived = store.ArchivedInclude
	}
	list, err := db.Items(ctx, f)
	if err != nil {
		return nil, err
	}
	out := make([]Subscription, 0, len(list))
	for _, it := range list {
		s := Subscription{ID: it.ID, Title: it.Title, Archived: it.Archived, Created: it.Created.Time.Format(time.RFC3339)}
		if m, ok := it.Meta.(*model.FeedMeta); ok {
			s.URL, s.Kind, s.Site, s.Category = m.URL, string(m.Kind), m.Site, m.Category
			s.Refresh, s.Open, s.Muted, s.Hide = m.Refresh, m.Open, m.IsMuted(), m.Hide
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Category), strings.ToLower(out[j].Category)
		if a != b {
			return a < b
		}
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out, nil
}

// InCategory returns the IDs of the subscriptions in category or below it
// (as items' categories nest, "News" holds "News / World"), case ignored.
func InCategory(subs []Subscription, category string) []string {
	c := strings.ToLower(strings.TrimSpace(category))
	var ids []string
	for _, s := range subs {
		sc := strings.ToLower(s.Category)
		if sc == c || strings.HasPrefix(sc, c+" / ") {
			ids = append(ids, s.ID)
		}
	}
	return ids
}

// Unmuted returns the IDs of the feeds that are not muted: the scope of
// "all feeds" but for starred entries (decision 0118). It
// is never empty, so that it cannot mean "every feed": a feed ID that
// cannot exist stands in when no feed is left.
func Unmuted(subs []Subscription) []string {
	var ids []string
	for _, s := range subs {
		if !s.Muted {
			ids = append(ids, s.ID)
		}
	}
	if len(ids) == 0 {
		return []string{"-"}
	}
	return ids
}

// Scope is the feed IDs of an entry list given the feeds picked (ids):
// those, else every feed but the muted ones, else (starred entries) every
// feed (nil).
func Scope(subs []Subscription, ids []string, starred bool) []string {
	if len(ids) > 0 || starred {
		return ids
	}
	return Unmuted(subs)
}

// Hidden reports whether an entry titled title matches one of a feed's
// hide rules: a rule matches when the title holds its text, case and
// spaces at the ends ignored (decision 0118). An empty rule matches nothing.
func Hidden(title string, rules []string) bool {
	t := strings.ToLower(title)
	for _, r := range rules {
		if r = strings.ToLower(strings.TrimSpace(r)); r != "" && strings.Contains(t, r) {
			return true
		}
	}
	return false
}

// Mark is a change of state: nil leaves a flag as it is.
type Mark struct {
	Read    *bool `json:"read,omitempty"`
	Starred *bool `json:"starred,omitempty"`
}

// MarkEntries changes the state of the entries ids in one transaction and
// returns how many changed. An entry that is not there (removed by the
// server since it was shown) is skipped.
func MarkEntries(ctx context.Context, db *store.DB, ids []string, m Mark) (int, error) {
	n := 0
	err := db.Update(ctx, func(tx *store.Tx) error {
		for _, id := range ids {
			e, err := tx.EntryAny(id)
			if err == store.ErrNotFound || (err == nil && e.Deleted) {
				continue
			}
			if err != nil {
				return err
			}
			s := e.State()
			if m.Read != nil {
				s.Read = *m.Read
			}
			if m.Starred != nil {
				s.Starred = *m.Starred
			}
			if s == e.State() {
				continue
			}
			if err := tx.SetEntryState(s); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// MarkAllRead marks every unread entry f selects read (f.Unread and
// f.Limit do not matter) and returns how many.
func MarkAllRead(ctx context.Context, db *store.DB, f store.EntryFilter) (int, error) {
	n := 0
	err := db.Update(ctx, func(tx *store.Tx) error {
		var err error
		n, err = tx.MarkEntriesRead(f, true)
		return err
	})
	return n, err
}

// Excerpt is the start of an entry's text, at most n characters, on one
// line: the summary, else the content.
func Excerpt(e *model.Entry, n int) string {
	src := e.Summary
	if strings.TrimSpace(src) == "" {
		src = e.Content
	}
	return Shorten(strings.Join(strings.Fields(plain(src)), " "), n)
}

// Shorten cuts s to n characters with an ellipsis.
func Shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimRight(string(r[:n-1]), " ") + "…"
}

// plain is the text of an entry's HTML for an excerpt: only its start is
// read, as an excerpt needs no more (the parser closes what is cut).
func plain(src string) string {
	if len(src) > 16<<10 {
		src = strings.ToValidUTF8(src[:16<<10], "")
	}
	return render.FeedWords(src)
}
