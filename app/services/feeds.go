package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"life/core/feeds"
	"life/core/model"
	"life/core/render"
	"life/core/store"
	lsync "life/core/sync"
)

// FeedService is the Feeds screen's (decision 0117): the feeds with their
// unread counts, their entries page by page, one entry's sanitised HTML,
// and the read and starred state, which syncs. The server reads the feeds
// (decision 0116); Refresh asks it to read now.
type FeedService struct{ a *App }

// FeedsView is the feeds' list: every feed (archived ones too, marked), the
// unread entries of all of them and the starred ones.
type FeedsView struct {
	Feeds   []feeds.Subscription `json:"feeds"`
	Unread  int                  `json:"unread"`
	Starred int                  `json:"starred"`
}

// EntryQuery selects the entries shown: of a feed or a category (neither =
// all feeds), unread ones (State "unread", the default), all, or starred.
// Before pages on (the Next of the page before); Limit is 50 when 0.
type EntryQuery struct {
	Feed     string `json:"feed"`
	Category string `json:"category"`
	State    string `json:"state"`
	Before   string `json:"before"`
	Limit    int    `json:"limit"`
}

// EntryRow is an entry in the list.
type EntryRow struct {
	ID        string `json:"id"`
	FeedID    string `json:"feed_id"`
	Feed      string `json:"feed"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Author    string `json:"author"`
	Published string `json:"published"` // RFC 3339, local
	Read      bool   `json:"read"`
	Starred   bool   `json:"starred"`
	Excerpt   string `json:"excerpt"`
	Image     string `json:"image"`
}

// EntryPage is a page of entries; Next pages on ("" = the last page).
type EntryPage struct {
	Entries []EntryRow `json:"entries"`
	Next    string     `json:"next"`
}

// EntryView is one entry to read: HTML is its content (else its summary),
// sanitised, with links and images absolute.
type EntryView struct {
	EntryRow
	HTML      string            `json:"html"`
	Enclosure *model.EntryMedia `json:"enclosure"`
}

// Feeds lists the feeds with their counts.
func (s *FeedService) Feeds() (*FeedsView, error) {
	ctx := context.Background()
	subs, err := feeds.Subscriptions(ctx, s.a.c.DB, true)
	if err != nil {
		return nil, err
	}
	out := &FeedsView{Feeds: subs}
	for _, f := range subs {
		out.Unread += f.Unread
	}
	starred, err := s.a.c.DB.Entries(ctx, store.EntryFilter{Starred: true})
	if err != nil {
		return nil, err
	}
	out.Starred = len(starred)
	return out, nil
}

// filter turns a query into the store's filter.
func (s *FeedService) filter(ctx context.Context, q EntryQuery) (store.EntryFilter, map[string]feeds.Subscription, error) {
	subs, err := feeds.Subscriptions(ctx, s.a.c.DB, true)
	if err != nil {
		return store.EntryFilter{}, nil, err
	}
	byID := make(map[string]feeds.Subscription, len(subs))
	for _, f := range subs {
		byID[f.ID] = f
	}
	var f store.EntryFilter
	switch {
	case q.Feed != "":
		f.FeedIDs = []string{q.Feed}
	case q.Category != "":
		f.FeedIDs = feeds.InCategory(subs, q.Category)
		if len(f.FeedIDs) == 0 {
			f.FeedIDs = []string{"-"} // a category with no feed left: nothing
		}
	}
	switch q.State {
	case "", "unread":
		f.Unread = true
	case "all":
	case "starred":
		f.Starred = true
	default:
		return f, nil, &model.ValidationError{Field: "state", Msg: fmt.Sprintf("%q: want unread, all or starred", q.State)}
	}
	if q.Before != "" {
		at, id, ok := strings.Cut(q.Before, "|")
		t, err := time.Parse(time.RFC3339Nano, at)
		if !ok || err != nil {
			return f, nil, &model.ValidationError{Field: "before", Msg: "not a page cursor"}
		}
		f.Before, f.BeforeID = t, id
	}
	return f, byID, nil
}

func (s *FeedService) row(e *model.Entry, subs map[string]feeds.Subscription) EntryRow {
	return EntryRow{ID: e.ID, FeedID: e.FeedID, Feed: subs[e.FeedID].Title, Title: e.Title, URL: e.URL, Author: e.Author,
		Published: s.a.ts(e.Published.Time), Read: e.Read, Starred: e.Starred, Excerpt: feeds.Excerpt(e, 240), Image: e.Image}
}

// Entries returns a page of the entries q selects, newest first.
func (s *FeedService) Entries(q EntryQuery) (*EntryPage, error) {
	ctx := context.Background()
	f, subs, err := s.filter(ctx, q)
	if err != nil {
		return nil, err
	}
	n := q.Limit
	if n <= 0 || n > 500 {
		n = 50
	}
	f.Limit = n + 1
	list, err := s.a.c.DB.Entries(ctx, f)
	if err != nil {
		return nil, err
	}
	out := &EntryPage{Entries: []EntryRow{}}
	for i, e := range list {
		if i == n {
			last := list[n-1]
			out.Next = last.Published.UTC().Format(time.RFC3339Nano) + "|" + last.ID
			break
		}
		out.Entries = append(out.Entries, s.row(e, subs))
	}
	return out, nil
}

// Entry returns one entry to read. It does not mark it read: the page does,
// with Mark, so that opening one by mistake can be undone.
func (s *FeedService) Entry(id string) (*EntryView, error) {
	ctx := context.Background()
	e, err := s.a.c.DB.Entry(ctx, id)
	if err != nil {
		return nil, err
	}
	subs := map[string]feeds.Subscription{}
	if it, err := s.a.c.DB.ItemAny(ctx, e.FeedID); err == nil {
		subs[e.FeedID] = feeds.Subscription{Title: it.Title}
	}
	html := render.FeedHTML(e.Content, e.URL)
	if html == "" {
		html = render.FeedHTML(e.Summary, e.URL)
	}
	return &EntryView{EntryRow: s.row(e, subs), HTML: html, Enclosure: e.Enclosure}, nil
}

// MarkEntries sets the read and/or starred state of entries (nil keeps it)
// and returns how many changed.
func (s *FeedService) MarkEntries(ids []string, mark feeds.Mark) (int, error) {
	n, err := feeds.MarkEntries(context.Background(), s.a.c.DB, ids, mark)
	if n > 0 {
		s.a.changed()
	}
	return n, err
}

// MarkAllRead marks every entry q selects read (its State, Before and Limit
// do not matter) and returns how many.
func (s *FeedService) MarkAllRead(q EntryQuery) (int, error) {
	ctx := context.Background()
	q.State, q.Before = "all", ""
	f, _, err := s.filter(ctx, q)
	if err != nil {
		return 0, err
	}
	n, err := feeds.MarkAllRead(ctx, s.a.c.DB, f)
	if n > 0 {
		s.a.changed()
	}
	return n, err
}

// Refresh asks the server to read a feed now, or every feed (id ""), then
// syncs after a moment so the new entries arrive. A device without a
// server gets "not paired": only the server reads feeds.
func (s *FeedService) Refresh(id string) error {
	ctx := context.Background()
	if id != "" {
		it, err := s.a.c.DB.Item(ctx, id)
		if err != nil {
			return err
		}
		if it.Rev == 0 {
			return s.a.fail(nil, "feeds.err.not_synced")
		}
	}
	h, err := (&ServerService{a: s.a}).transport(ctx)
	if err != nil {
		return err
	}
	if _, err := h.RefreshFeeds(ctx, id); err != nil {
		var he *lsync.HTTPError
		if errors.As(err, &he) && he.Status == http.StatusNotFound {
			return s.a.fail(err, "feeds.err.not_synced")
		}
		return err
	}
	go func() {
		// The server reads in the background: a feed takes a few seconds.
		time.Sleep(8 * time.Second)
		s.a.Sync.wakeLoop()
	}()
	return nil
}

// Discover finds the feeds of a page or site (decision 0116), for the Add
// feed dialog: a feed's own address gives that feed.
func (s *FeedService) Discover(raw string) ([]feeds.Candidate, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cands, err := feeds.Discover(ctx, s.web(), webAddress(raw))
	if errors.Is(err, feeds.ErrNoFeed) {
		return nil, s.a.fail(err, "feeds.err.no_feed")
	}
	return cands, err
}

// NewFeed is a feed the Add feed dialog saves: a candidate Discover found,
// with the category chosen.
type NewFeed struct {
	Candidate feeds.Candidate `json:"candidate"`
	Category  string          `json:"category"`
}

// Add saves a feed in the notebook feeds (decision 0116). A feed saved
// already (same URL) is refused with its title.
func (s *FeedService) Add(in NewFeed) (*ItemSummary, error) {
	ctx := context.Background()
	if found, err := s.a.c.Items.ByURL(ctx, model.TypeFeed, in.Candidate.URL, ""); err != nil {
		return nil, err
	} else if found != nil {
		return nil, s.a.fail(nil, "feeds.err.exists", "title", found.Title)
	}
	it, err := s.a.c.Items.NewItem(model.TypeFeed)
	if err != nil {
		return nil, err
	}
	m := it.Meta.(*model.FeedMeta)
	m.URL, it.Title = in.Candidate.URL, in.Candidate.URL
	feeds.Fill(it, in.Candidate)
	m.Category = in.Category
	if err := feeds.Save(ctx, s.a.c.Items, it, ""); err != nil {
		return nil, err
	}
	s.a.changed()
	sum := s.a.Items.summary(it, s.a.Items.notebooks(ctx), nil)
	return &sum, nil
}

// ImportOPML imports the feeds of an OPML file (decision 0116); with dryRun,
// only what would happen. Desktop only: the phone has no file to read.
func (s *FeedService) ImportOPML(file string, dryRun bool) (*feeds.Report, error) {
	if !s.a.opts.Platform.Browsers {
		return nil, ErrNotOnPlatform
	}
	ctx := context.Background()
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	outs, err := feeds.ReadOPML(f)
	if err != nil {
		return nil, &model.ValidationError{Field: "file", Msg: err.Error()}
	}
	rep, err := feeds.Import(ctx, s.a.c.Items, outs, feeds.ImportOptions{DryRun: dryRun})
	if err != nil {
		return nil, err
	}
	if !dryRun && rep.Added > 0 {
		s.a.changed()
	}
	return rep, nil
}

// ExportOPML is the feeds (not archived ones) as an OPML file, for the shell
// to save.
func (s *FeedService) ExportOPML() (string, error) {
	its, err := s.a.c.DB.Items(context.Background(), store.ItemFilter{Type: model.TypeFeed, Sort: "created-asc"})
	if err != nil {
		return "", err
	}
	outs := feeds.FromItems(its)
	feeds.SortOutlines(outs)
	var b bytes.Buffer
	if err := feeds.WriteOPML(&b, "Life feeds", outs, time.Now()); err != nil {
		return "", err
	}
	return b.String(), nil
}

// web reads pages and feeds for Discover: the bookmarks' client (10 s).
func (s *FeedService) web() *http.Client { return s.a.Bookmarks.client }
