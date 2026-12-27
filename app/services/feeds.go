package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"life/core/feeds"
	"life/core/items"
	"life/core/model"
	"life/core/player"
	"life/core/render"
	"life/core/store"
	lsync "life/core/sync"
	"life/core/syncapi"
)

// FeedService is the Feeds screen's (decision 0117): the feeds with their
// unread counts, their entries page by page, one entry's sanitised HTML,
// and the read and starred state, which syncs. The server reads the feeds
// (decision 0116); Refresh asks it to read now.
type FeedService struct {
	a      *App
	player player.Launcher // the zero value plays for real; tests replace it

	keysMu  sync.Mutex
	urlKeys map[string]string // the items.URLKey of each entry's address, for later
}

// FeedsView is the feeds' list: every feed (archived ones too, marked), and
// the counts of the views: the unread entries of the feeds not muted, those
// of them published today, the starred ones and the read-later ones
// (decision 0118).
type FeedsView struct {
	Feeds   []feeds.Subscription `json:"feeds"`
	Unread  int                  `json:"unread"`
	Today   int                  `json:"today"`
	Starred int                  `json:"starred"`
	Later   int                  `json:"later"`
	// Player: entries with a Play address play in the local player here,
	// as [player] in config.toml sets it (decision 0120); false = they open
	// in the browser.
	Player bool `json:"player"`
}

// EntryQuery selects the entries shown: of a feed or a category (neither =
// every feed but the muted ones), unread ones (State "unread", the
// default), all, or starred. View "today" keeps those published since
// midnight; view "later" lists the entries saved for later (a bookmark of
// theirs on the read-later list, whatever their state). Query searches the
// title and summary; Sort "oldest" lists oldest first. Since and Until
// (RFC 3339) bound the published time, for marking a day read. Before
// pages on (the Next of the page before); Limit is 50 when 0 (decision 0118).
type EntryQuery struct {
	Feed     string `json:"feed"`
	Category string `json:"category"`
	State    string `json:"state"`
	View     string `json:"view"`
	Query    string `json:"query"`
	Sort     string `json:"sort"`
	Since    string `json:"since"`
	Until    string `json:"until"`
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
	Later     bool   `json:"later"` // saved for later (decision 0118)
	// Play is the address the local player plays: the video or audio
	// attachment, else the YouTube video; "" = none (decision 0120).
	Play string `json:"play"`
}

// EntryPage is a page of entries; Next pages on ("" = the last page).
// Total is how many the query selects in all.
type EntryPage struct {
	Entries []EntryRow `json:"entries"`
	Next    string     `json:"next"`
	Total   int        `json:"total"`
}

// EntryView is one entry to read: HTML is its content (else its summary),
// sanitised, with links and images absolute; Minutes its reading time;
// Open how its feed is shown (reader or original, decision 0118).
type EntryView struct {
	EntryRow
	HTML      string            `json:"html"`
	Enclosure *model.EntryMedia `json:"enclosure"`
	Minutes   int               `json:"minutes"`
	Open      string            `json:"open"`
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
		if !f.Muted {
			out.Unread += f.Unread
		}
	}
	db := s.a.c.DB
	if out.Starred, err = db.CountEntries(ctx, store.EntryFilter{Starred: true}); err != nil {
		return nil, err
	}
	if out.Today, err = db.CountEntries(ctx, store.EntryFilter{FeedIDs: feeds.Unmuted(subs), Unread: true, Since: s.midnight()}); err != nil {
		return nil, err
	}
	later, err := s.later(ctx)
	if err != nil {
		return nil, err
	}
	out.Later = len(later)
	out.Player = s.playerOn()
	return out, nil
}

// playerOn reports whether entries play in the local player here: the
// desktop, [player] on and its program found.
func (s *FeedService) playerOn() bool {
	_ = s.a.reloadConfig(false) // config.toml changed by hand; a broken file keeps the settings in use
	return s.a.opts.Platform.Player && s.player.Available(s.a.c.Config().Config.Player)
}

// Play plays the entry id in the local player of [player], mpv by
// default, and marks it read (decision 0120): its video or audio
// attachment, else its YouTube video, which mpv reads through yt-dlp. The
// player runs on its own; closing the app leaves it playing.
func (s *FeedService) Play(id string) error {
	if !s.a.opts.Platform.Player {
		return ErrNotOnPlatform
	}
	ctx := context.Background()
	e, err := s.a.c.DB.Entry(ctx, id)
	if err != nil {
		return err
	}
	u := player.EntryURL(e)
	if u == "" {
		return s.a.fail(player.ErrNotPlayable, "feeds.err.not_playable")
	}
	_ = s.a.reloadConfig(false)
	p := s.a.c.Config().Config.Player
	var nf *player.NotFoundError
	switch err := s.player.Play(p, u); {
	case errors.Is(err, player.ErrOff):
		return s.a.fail(err, "feeds.err.player_off")
	case errors.As(err, &nf):
		return s.a.fail(err, "feeds.err.no_player", "program", nf.Program)
	case err != nil:
		return err
	}
	s.a.log.Info("feed entry playing", "entry", e.ID, "player", p.Program()[0])
	if !e.Read {
		yes := true
		if _, err := s.MarkEntries([]string{e.ID}, feeds.Mark{Read: &yes}); err != nil {
			return err
		}
	}
	return nil
}

// midnight is the start of today where the device is.
func (s *FeedService) midnight() time.Time {
	now := time.Now().In(s.a.loc())
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.a.loc())
}

// laterKeys are the URL keys (items.URLKey) of the bookmarks on the
// read-later list, with their IDs.
func (s *FeedService) laterKeys(ctx context.Context) (map[string]string, error) {
	its, err := s.a.c.DB.Items(ctx, store.ItemFilter{Type: model.TypeBookmark, Status: string(model.ReadUnread)})
	if err != nil {
		return nil, err
	}
	keys := make(map[string]string, len(its))
	for _, it := range its {
		if m, ok := it.Meta.(*model.BookmarkMeta); ok && m.ReadStatus == model.ReadUnread {
			if k := items.URLKey(m.URL); k != "" {
				keys[k] = it.ID
			}
		}
	}
	return keys, nil
}

// later lists the IDs of the entries saved for later: those whose address
// a read-later bookmark has (decision 0118).
func (s *FeedService) later(ctx context.Context) (map[string]bool, error) {
	keys, err := s.laterKeys(ctx)
	if err != nil || len(keys) == 0 {
		return map[string]bool{}, err
	}
	urls, err := s.a.c.DB.EntryURLs(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	// Parsing thousands of addresses each time is slow: their keys are kept.
	s.keysMu.Lock()
	defer s.keysMu.Unlock()
	known := make(map[string]string, len(urls))
	for _, e := range urls {
		k, ok := s.urlKeys[e.URL]
		if !ok {
			k = items.URLKey(e.URL)
		}
		known[e.URL] = k
		if keys[k] != "" {
			out[e.ID] = true
		}
	}
	s.urlKeys = known
	return out, nil
}

// laterOf is later for the entries given only, without reading the others.
func (s *FeedService) laterOf(ctx context.Context, list ...*model.Entry) (map[string]bool, error) {
	keys, err := s.laterKeys(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, e := range list {
		if len(keys) > 0 && e.URL != "" && keys[items.URLKey(e.URL)] != "" {
			out[e.ID] = true
		}
	}
	return out, nil
}

// filter turns a query into the store's filter.
func (s *FeedService) filter(ctx context.Context, q EntryQuery) (store.EntryFilter, map[string]feeds.Subscription, error) {
	subs, err := feeds.List(ctx, s.a.c.DB, true)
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
	switch q.View {
	case "":
	case "today":
		f.Since = s.midnight()
	case "later":
		later, err := s.later(ctx)
		if err != nil {
			return f, nil, err
		}
		f.IDs = []string{"-"}
		for id := range later {
			f.IDs = append(f.IDs, id)
		}
		q.State = "all" // saved for later whether read or not
	default:
		return f, nil, &model.ValidationError{Field: "view", Msg: fmt.Sprintf("%q: want today or later", q.View)}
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
	if q.Feed == "" && q.Category == "" && q.View != "later" {
		f.FeedIDs = feeds.Scope(subs, nil, f.Starred)
	}
	switch q.Sort {
	case "", "newest":
	case "oldest":
		f.Oldest = true
	default:
		return f, nil, &model.ValidationError{Field: "sort", Msg: fmt.Sprintf("%q: want newest or oldest", q.Sort)}
	}
	f.Query = q.Query
	for _, b := range []struct {
		field, v string
		to       *time.Time
	}{{"since", q.Since, &f.Since}, {"until", q.Until, &f.Until}} {
		if b.v == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, b.v)
		if err != nil {
			return f, nil, &model.ValidationError{Field: b.field, Msg: "want an RFC 3339 time"}
		}
		*b.to = t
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

func (s *FeedService) row(e *model.Entry, subs map[string]feeds.Subscription, later map[string]bool) EntryRow {
	return EntryRow{ID: e.ID, FeedID: e.FeedID, Feed: subs[e.FeedID].Title, Title: e.Title, URL: e.URL, Author: e.Author,
		Published: s.a.ts(e.Published.Time), Read: e.Read, Starred: e.Starred, Excerpt: feeds.Excerpt(e, 240), Image: e.Image,
		Later: later[e.ID], Play: player.EntryURL(e)}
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
	later, err := s.laterOf(ctx, list...)
	if err != nil {
		return nil, err
	}
	out := &EntryPage{Entries: []EntryRow{}}
	if out.Total, err = s.a.c.DB.CountEntries(ctx, f); err != nil {
		return nil, err
	}
	for i, e := range list {
		if i == n {
			last := list[n-1]
			out.Next = last.Published.UTC().Format(time.RFC3339Nano) + "|" + last.ID
			break
		}
		out.Entries = append(out.Entries, s.row(e, subs, later))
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
	open := ""
	if it, err := s.a.c.DB.ItemAny(ctx, e.FeedID); err == nil {
		subs[e.FeedID] = feeds.Subscription{Title: it.Title}
		if m, ok := it.Meta.(*model.FeedMeta); ok {
			open = m.Open
		}
	}
	src := e.Content
	if render.FeedHTML(src, e.URL) == "" {
		src = e.Summary
	}
	html := render.FeedHTML(src, e.URL)
	later, err := s.laterOf(ctx, e)
	if err != nil {
		return nil, err
	}
	return &EntryView{EntryRow: s.row(e, subs, later), HTML: html, Enclosure: e.Enclosure,
		Minutes: ReadingMinutes(render.FeedWords(src)), Open: open}, nil
}

// wordsPerMinute is the reading speed of the reading time.
const wordsPerMinute = 220

// ReadingMinutes is the time to read text, in whole minutes, at least 1
// when there is any text (decision 0118).
func ReadingMinutes(text string) int {
	n := len(strings.Fields(text))
	if n == 0 {
		return 0
	}
	return max(1, (n+wordsPerMinute/2)/wordsPerMinute)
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

// MarkAllRead marks every entry q selects read (its State, Sort, Before and
// Limit do not matter) and returns how many: of a feed, a category, a view,
// a day (Since, Until) or older than a time (Until alone).
func (s *FeedService) MarkAllRead(q EntryQuery) (int, error) {
	ctx := context.Background()
	q.State, q.Before, q.Sort = "all", "", ""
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

// FeedHealth is how the server last read a feed (GET /api/v1/feeds,
// decision 0118), for the Manage feeds table: times in RFC 3339, local.
type FeedHealth struct {
	FeedID    string `json:"feed_id"`
	LastFetch string `json:"last_fetch"`
	LastOK    string `json:"last_ok"`
	LastError string `json:"last_error"`
	Errors    int    `json:"errors"` // failures in a row
	Gone      bool   `json:"gone"`
}

// FeedsHealth is the server's view of the feeds. Online is false when it
// could not be asked (not paired, offline): Error says why, and the screen
// shows what the device knows.
type FeedsHealth struct {
	Online  bool         `json:"online"`
	Enabled bool         `json:"enabled"` // the server reads feeds (lifed.toml feeds.enabled)
	Error   string       `json:"error"`
	Feeds   []FeedHealth `json:"feeds"`
}

// Health asks the server how it last read each feed.
func (s *FeedService) Health() (*FeedsHealth, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out := &FeedsHealth{Feeds: []FeedHealth{}}
	h, err := (&ServerService{a: s.a}).transport(ctx)
	if err == nil {
		var st *syncapi.Feeds
		if st, err = h.Feeds(ctx); err == nil {
			out.Online, out.Enabled = true, st.Enabled
			t := func(p *time.Time) string {
				if p == nil {
					return ""
				}
				return s.a.ts(*p)
			}
			for _, f := range st.Feeds {
				out.Feeds = append(out.Feeds, FeedHealth{FeedID: f.FeedID, LastFetch: t(f.LastFetch), LastOK: t(f.LastOK),
					LastError: f.LastError, Errors: f.Errors, Gone: f.Gone})
			}
			return out, nil
		}
	}
	if err != nil {
		out.Error = err.Error()
	}
	return out, nil
}

// statWeeks is how many weeks the posts-a-week line covers.
const statWeeks = 8

// FeedStat is how often a feed posts, from the entries on this device:
// Weeks counts its entries a week, oldest week first, the last being the
// last 7 days; Last is its newest entry ("" = none kept).
type FeedStat struct {
	FeedID string `json:"feed_id"`
	Weeks  []int  `json:"weeks"`
	Last   string `json:"last"`
}

// FeedStats are the feeds' posting rates, and the oldest unread entry of
// the feeds not muted (decision 0118).
type FeedStats struct {
	Feeds        []FeedStat `json:"feeds"`
	OldestUnread string     `json:"oldest_unread"`
}

// Stats counts the entries of each feed a week over the last weeks.
func (s *FeedService) Stats() (*FeedStats, error) {
	ctx := context.Background()
	now := time.Now()
	subs, err := feeds.Subscriptions(ctx, s.a.c.DB, true)
	if err != nil {
		return nil, err
	}
	dates, err := s.a.c.DB.EntryDates(ctx, time.Time{})
	if err != nil {
		return nil, err
	}
	out := &FeedStats{Feeds: make([]FeedStat, 0, len(subs))}
	for _, f := range subs {
		st := FeedStat{FeedID: f.ID, Weeks: WeekCounts(dates[f.ID], now, statWeeks)}
		var last time.Time
		for _, d := range dates[f.ID] {
			if d.After(last) {
				last = d
			}
		}
		st.Last = s.a.ts(last)
		out.Feeds = append(out.Feeds, st)
	}
	oldest, err := s.a.c.DB.EntryOldestUnread(ctx, feeds.Unmuted(subs))
	if err != nil {
		return nil, err
	}
	out.OldestUnread = s.a.ts(oldest)
	return out, nil
}

// WeekCounts counts dates in each of the n weeks before now, oldest week
// first; the last week is the 7 days up to now. Dates outside are left out.
func WeekCounts(dates []time.Time, now time.Time, n int) []int {
	out := make([]int, n)
	for _, d := range dates {
		age := now.Sub(d)
		if age < 0 {
			age = 0
		}
		w := int(age / (7 * 24 * time.Hour))
		if w < n {
			out[n-1-w]++
		}
	}
	return out
}

// entryAndFeed returns an entry and its feed's title.
func (s *FeedService) entryAndFeed(ctx context.Context, id string) (*model.Entry, string, error) {
	e, err := s.a.c.DB.Entry(ctx, id)
	if err != nil {
		return nil, "", err
	}
	feed := ""
	if it, err := s.a.c.DB.ItemAny(ctx, e.FeedID); err == nil {
		feed = it.Title
	}
	return e, feed, nil
}

// SetLater puts an entry on the read-later list or takes it off (decision
// 0118): on adds a bookmark of its address marked unread (to the notebook
// bookmarks), or marks the bookmark that has it unread; off marks that
// bookmark read. An entry without an address cannot be saved.
func (s *FeedService) SetLater(id string, on bool) error {
	ctx := context.Background()
	e, _, err := s.entryAndFeed(ctx, id)
	if err != nil {
		return err
	}
	if e.URL == "" {
		return &model.ValidationError{Field: "url", Msg: "the entry has no address"}
	}
	found, err := s.a.c.Items.ByURL(ctx, model.TypeBookmark, e.URL, "")
	if err != nil {
		return err
	}
	if found == nil {
		if !on {
			return nil
		}
		_, err := s.a.Bookmarks.Add(NewBookmark{URL: e.URL, Title: e.Title, ReadLater: true, Via: model.ViaFeed})
		return err
	}
	status := model.ReadRead
	if on {
		status = model.ReadUnread
	}
	if m, ok := found.Meta.(*model.BookmarkMeta); ok && m.ReadStatus == status {
		return nil
	}
	_, err = s.a.Items.Set(found.ID, []string{"read_status=" + string(status)})
	return err
}

// SaveBookmark bookmarks an entry's address (decision 0118); a bookmark
// that has it already is returned (Existing).
func (s *FeedService) SaveBookmark(id string) (*AddedBookmark, error) {
	e, _, err := s.entryAndFeed(context.Background(), id)
	if err != nil {
		return nil, err
	}
	if e.URL == "" {
		return nil, &model.ValidationError{Field: "url", Msg: "the entry has no address"}
	}
	return s.a.Bookmarks.Add(NewBookmark{URL: e.URL, Title: e.Title, Via: model.ViaFeed})
}

// SaveNote makes a note of an entry (decision 0118): its title, its text
// as render.FeedText gives it, and its address as the note's source, in the
// default notebook.
func (s *FeedService) SaveNote(id string) (*ItemSummary, error) {
	ctx := context.Background()
	e, feed, err := s.entryAndFeed(ctx, id)
	if err != nil {
		return nil, err
	}
	it, err := s.a.c.Items.NewItem(model.TypeNote)
	if err != nil {
		return nil, err
	}
	it.Title = strings.Join(strings.Fields(e.Title), " ")
	if it.Title == "" {
		it.Title = feed
	}
	if m, ok := it.Meta.(*model.NoteMeta); ok && len(e.URL) <= 2048 && strings.HasPrefix(e.URL, "http") {
		m.Source = e.URL
	}
	text := render.FeedText(e.Content, e.URL)
	if text == "" {
		text = render.FeedText(e.Summary, e.URL)
	}
	var b strings.Builder
	if feed != "" || e.Author != "" {
		by := strings.TrimPrefix(strings.Join([]string{feed, e.Author}, " · "), " · ")
		b.WriteString("*" + strings.TrimSuffix(by, " · ") + "*\n\n")
	}
	b.WriteString(text)
	if e.URL != "" {
		b.WriteString("\n\n<" + e.URL + ">\n")
	}
	it.Body = b.String()
	if err := it.Meta.Validate(); err != nil {
		it.Meta.(*model.NoteMeta).Source = ""
	}
	if err := s.a.c.Items.Save(ctx, it, ""); err != nil {
		return nil, err
	}
	s.a.changed()
	sum := s.a.Items.summary(it, s.a.Items.notebooks(ctx), nil)
	return &sum, nil
}

// FeedSettings are what the Manage feeds table changes on one feed
// (decision 0118). Hide holds whole rules: spaces in a rule are kept, as
// `life feed set hide=…` cannot.
type FeedSettings struct {
	Title    string   `json:"title"`
	URL      string   `json:"url"`
	Category string   `json:"category"`
	Refresh  int      `json:"refresh"`
	Open     string   `json:"open"`
	Muted    bool     `json:"muted"`
	Hide     []string `json:"hide"`
}

// SetFeed changes a feed's settings. A URL another feed has is refused.
func (s *FeedService) SetFeed(id string, in FeedSettings) (*ItemSummary, error) {
	ctx := context.Background()
	it, err := s.a.c.Items.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	m, ok := it.Meta.(*model.FeedMeta)
	if !ok {
		return nil, &model.ValidationError{Field: "type", Msg: "not a feed"}
	}
	if title := strings.Join(strings.Fields(in.Title), " "); title != "" {
		it.Title = title
	}
	if u := strings.TrimSpace(in.URL); u != "" && u != m.URL {
		if found, err := s.a.c.Items.ByURL(ctx, model.TypeFeed, u, it.ID); err != nil {
			return nil, err
		} else if found != nil {
			return nil, s.a.fail(nil, "feeds.err.exists", "title", found.Title)
		}
		m.URL = u
	}
	m.Category, m.Refresh, m.Open = model.NormalizeCategory(in.Category), in.Refresh, in.Open
	m.Muted = ""
	if in.Muted {
		m.Muted = "true"
	}
	var hide []string
	for _, r := range in.Hide {
		if r = strings.Join(strings.Fields(r), " "); r != "" && !slices.Contains(hide, r) {
			hide = append(hide, r)
		}
	}
	m.Hide = hide
	if err := m.Validate(); err != nil {
		return nil, err
	}
	it.Updated = model.Now()
	if err := s.a.c.Items.Save(ctx, it, ""); err != nil {
		return nil, err
	}
	s.a.changed()
	sum := s.a.Items.summary(it, s.a.Items.notebooks(ctx), nil)
	return &sum, nil
}
