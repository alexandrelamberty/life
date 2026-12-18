// Package feedreader is lifed's job that reads the feed items' feeds and
// writes their entries (decision 0116): each feed every refresh minutes,
// conditionally, backing off after errors; entries older than keep_days
// (not starred) are removed.
package feedreader

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"life/core/feeds"
	"life/core/model"
	"life/core/store"
	"life/server/config"
)

// maxNewPerRead bounds the entries one read of a feed adds: a feed that
// lists its whole archive does not flood every device at once.
const maxNewPerRead = 200

// pruneEvery is how often expired entries are removed.
const pruneEvery = time.Hour

// maxBackoff is the longest wait after errors.
const maxBackoff = 24 * time.Hour

// Reader reads feeds into a server database.
type Reader struct {
	Cfg    config.Feeds
	Client *http.Client // nil = one with a 30 s timeout
	Log    *slog.Logger
	// Do runs fn on the live database (live.Server.Do): a restore waits for
	// it. Network reads happen outside it.
	Do  func(fn func(*store.DB) error) error
	Now func() time.Time // nil = time.Now

	once sync.Once
	wake chan struct{}
}

// Stats is what one pass did.
type Stats struct {
	Read, NotModified, Failed int
	Added, Updated            int
}

func (r *Reader) init() {
	r.once.Do(func() {
		r.wake = make(chan struct{}, 1)
		if r.Client == nil {
			r.Client = &http.Client{Timeout: 30 * time.Second}
		}
		if r.Log == nil {
			r.Log = slog.New(slog.DiscardHandler)
		}
		if r.Now == nil {
			r.Now = time.Now
		}
	})
}

// Wake asks the running reader to look now (POST /api/v1/feeds/refresh).
func (r *Reader) Wake() {
	r.init()
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Run reads due feeds once a minute, or when woken, and prunes entries
// hourly, until ctx ends. It returns at once when feeds are off.
func (r *Reader) Run(ctx context.Context) {
	r.init()
	if !r.Cfg.Enabled {
		return
	}
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	var pruned time.Time
	for {
		if r.Now().Sub(pruned) >= pruneEvery {
			if n, err := r.Prune(ctx); err != nil && ctx.Err() == nil {
				r.Log.Error("feeds: remove old entries", "err", err)
			} else if n > 0 {
				r.Log.Info("feeds: removed old entries", "entries", n)
			}
			pruned = r.Now()
		}
		if s, err := r.Pass(ctx); err != nil && ctx.Err() == nil {
			r.Log.Error("feeds: read", "err", err)
		} else if s.Read+s.Failed > 0 {
			r.Log.Info("feeds: read", "read", s.Read, "not_modified", s.NotModified, "failed", s.Failed,
				"added", s.Added, "updated", s.Updated)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-r.wake:
		}
	}
}

// job is one feed to read.
type job struct {
	item  *model.Item
	url   string
	state store.FeedState
}

// Pass reads every feed that is due, Cfg.Workers at a time.
func (r *Reader) Pass(ctx context.Context) (Stats, error) {
	r.init()
	var jobs []job
	err := r.Do(func(db *store.DB) error {
		var err error
		jobs, err = r.due(ctx, db)
		return err
	})
	if err != nil {
		return Stats{}, err
	}
	var mu sync.Mutex
	var stats Stats
	ch := make(chan job)
	var wg sync.WaitGroup
	for range max(1, r.Cfg.Workers) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				s := r.read(ctx, j)
				mu.Lock()
				stats.Read += s.Read
				stats.NotModified += s.NotModified
				stats.Failed += s.Failed
				stats.Added += s.Added
				stats.Updated += s.Updated
				mu.Unlock()
			}
		}()
	}
	for _, j := range jobs {
		select {
		case ch <- j:
		case <-ctx.Done():
		}
	}
	close(ch)
	wg.Wait()
	return stats, ctx.Err()
}

// due lists the live, not archived feed items with a URL whose next read
// has come, and forgets the state of feeds that are gone from the list.
func (r *Reader) due(ctx context.Context, db *store.DB) ([]job, error) {
	its, err := db.Items(ctx, store.ItemFilter{Type: model.TypeFeed})
	if err != nil {
		return nil, err
	}
	states, err := db.FeedStates(ctx)
	if err != nil {
		return nil, err
	}
	now := r.Now()
	var out []job
	live := map[string]bool{}
	for _, it := range its {
		u := model.URLOf(it.Meta)
		if it.Archived || u == "" {
			continue
		}
		live[it.ID] = true
		st := states[it.ID]
		if st == nil || st.URL != u {
			// New, or its address was changed: read it at once, afresh.
			st = &store.FeedState{FeedID: it.ID, URL: u}
		}
		if st.Gone || (!st.NextFetch.IsZero() && st.NextFetch.After(now)) {
			continue
		}
		out = append(out, job{item: it, url: u, state: *st})
	}
	var stale []string
	for id := range states {
		if !live[id] {
			stale = append(stale, id)
		}
	}
	if len(stale) > 0 {
		err = db.ServerUpdate(ctx, func(tx *store.Tx) error {
			for _, id := range stale {
				if err := tx.DeleteFeedState(id); err != nil {
					return err
				}
			}
			return nil
		})
	}
	return out, err
}

// interval is how long until a feed's next read.
func (r *Reader) interval(it *model.Item) time.Duration {
	if m, ok := it.Meta.(*model.FeedMeta); ok && m.Refresh > 0 {
		return time.Duration(m.Refresh) * time.Minute
	}
	return time.Duration(r.Cfg.RefreshMinutes) * time.Minute
}

// backoff is the wait after n failures in a row: the interval doubled for
// each, at most a day.
func backoff(interval time.Duration, n int) time.Duration {
	d := interval
	for i := 1; i < n && d < maxBackoff; i++ {
		d *= 2
	}
	return min(d, maxBackoff)
}

// read fetches one feed and writes what it found.
func (r *Reader) read(ctx context.Context, j job) Stats {
	st := j.state
	v := feeds.Validators{ETag: st.ETag, LastModified: st.LastModified}
	res, ferr := feeds.Fetch(ctx, r.Client, j.url, v)
	if ctx.Err() != nil {
		return Stats{}
	}
	var s Stats
	err := r.Do(func(db *store.DB) error {
		return db.ServerUpdate(ctx, func(tx *store.Tx) error {
			var err error
			s, err = r.save(tx, j, res, ferr)
			return err
		})
	})
	if err != nil {
		r.Log.Error("feeds: save", "feed", j.item.ID, "err", err)
	}
	return s
}

// save writes one read of a feed in the caller's transaction: its state,
// its new and changed entries, and what it tells about the feed item.
func (r *Reader) save(tx *store.Tx, j job, res *feeds.Result, ferr error) (Stats, error) {
	now := r.Now().UTC()
	st := j.state
	st.LastFetch = now
	interval := r.interval(j.item)
	if ferr != nil {
		st.Errors++
		st.LastError = ferr.Error()
		st.Gone = errors.Is(ferr, feeds.ErrGone)
		st.NextFetch = now.Add(backoff(interval, st.Errors))
		return Stats{Failed: 1}, tx.PutFeedState(&st)
	}
	st.Errors, st.LastError, st.LastOK = 0, "", now
	st.ETag, st.LastModified = res.Validators.ETag, res.Validators.LastModified
	st.NextFetch = now.Add(interval)
	if res.NotModified {
		return Stats{NotModified: 1}, tx.PutFeedState(&st)
	}
	it, err := tx.Item(j.item.ID)
	if errors.Is(err, store.ErrNotFound) {
		return Stats{}, nil // deleted meanwhile; due forgets its state
	}
	if err != nil {
		return Stats{}, err
	}
	if res.Moved != "" && res.Moved != j.url {
		st.URL = res.Moved
	}
	if err := r.updateFeedItem(tx, it, res); err != nil {
		return Stats{}, err
	}
	s := Stats{Read: 1}
	first := j.state.LastOK.IsZero() // never read before, or read afresh after a URL change
	var hide []string
	if m, ok := it.Meta.(*model.FeedMeta); ok {
		hide = m.Hide
	}
	added, updated, err := r.saveEntries(tx, it.ID, res.Feed.Entries, now, first, hide)
	if err != nil {
		return s, err
	}
	s.Added, s.Updated = added, updated
	return s, tx.PutFeedState(&st)
}

// updateFeedItem sets what the read tells on the feed item: its kind, its
// site when it has none, and its new address after a permanent redirect.
// It writes the item only when something changed.
func (r *Reader) updateFeedItem(tx *store.Tx, it *model.Item, res *feeds.Result) error {
	m, ok := it.Meta.(*model.FeedMeta)
	if !ok {
		return nil
	}
	changed := false
	if k := model.FeedKind(res.Feed.Kind); k != "" && m.Kind != k {
		m.Kind, changed = k, true
	}
	if m.Site == "" && res.Feed.Site != "" {
		m.Site, changed = res.Feed.Site, true
	}
	if res.Moved != "" && res.Moved != m.URL && len(res.Moved) <= model.MaxURLLength {
		m.URL, changed = res.Moved, true
	}
	if !changed {
		return nil
	}
	it.Updated = model.Now()
	if err := tx.PutItem(it); err != nil {
		var ve *model.ValidationError
		if errors.As(err, &ve) {
			r.Log.Warn("feeds: feed not updated", "feed", it.ID, "err", err)
			return nil
		}
		return err
	}
	return nil
}

// saveEntries adds the new entries of a read and updates the changed ones.
// An entry the server removed (a tombstone) is not added again. A feed's
// first read adds what it lists, whatever its age, so a feed that posts
// rarely does not look empty; later reads skip new entries published
// before keep_days. A new entry whose title matches one of the feed's hide
// rules arrives read (decision 0118).
func (r *Reader) saveEntries(tx *store.Tx, feedID string, entries []feeds.Entry, now time.Time, first bool, hide []string) (added, updated int, err error) {
	cutoff := now.AddDate(0, 0, -r.Cfg.KeepDays)
	seen := map[string]bool{}
	for _, fe := range entries {
		key := entryKey(fe.Key)
		if seen[key] {
			continue
		}
		seen[key] = true
		cur, err := tx.EntryByKey(feedID, key)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return added, updated, err
		}
		if cur != nil && cur.Deleted {
			continue
		}
		if cur == nil && (added >= maxNewPerRead || (!first && !fe.Published.IsZero() && fe.Published.Before(cutoff))) {
			continue
		}
		e := toEntry(fe, feedID, key, now)
		if cur != nil {
			e.ID, e.Created = cur.ID, cur.Created
			if fe.Published.IsZero() {
				e.Published = cur.Published
			}
			if e.Updated.IsZero() {
				e.Updated = e.Published
			}
			if sameContent(cur, e) {
				continue
			}
		} else {
			e.ID = model.NewID()
			e.Read = feeds.Hidden(e.Title, hide)
		}
		if err := tx.PutEntry(e); err != nil {
			var ve *model.ValidationError
			if errors.As(err, &ve) {
				r.Log.Debug("feeds: entry skipped", "feed", feedID, "key", key, "err", err)
				continue
			}
			return added, updated, err
		}
		if cur == nil {
			added++
		} else {
			updated++
		}
	}
	return added, updated, nil
}

// entryKey is the feed's key, hashed when too long to keep.
func entryKey(k string) string {
	k = strings.Map(func(r rune) rune {
		if r < ' ' {
			return -1
		}
		return r
	}, k)
	if k == "" || len(k) > model.MaxEntryKey {
		sum := sha256.Sum256([]byte(k))
		return "sha256:" + hex.EncodeToString(sum[:16])
	}
	return k
}

// toEntry makes the entry of a parsed one, within the limits: a field too
// long to keep is dropped (the reader opens the link instead).
func toEntry(fe feeds.Entry, feedID, key string, now time.Time) *model.Entry {
	ts := func(t time.Time) model.Timestamp { return model.Timestamp{Time: t.UTC().Truncate(time.Millisecond)} }
	e := &model.Entry{FeedID: feedID, Key: key, URL: fe.URL, Title: fe.Title, Author: fe.Author,
		Summary: fe.Summary, Content: fe.Content, Image: fe.Image, Created: ts(now)}
	if r := []rune(e.Title); len(r) > model.MaxEntryTitle {
		e.Title = string(r[:model.MaxEntryTitle-1]) + "…"
	}
	if len(e.Author) > 200 {
		e.Author = string([]rune(e.Author)[:100])
	}
	if !utf8.ValidString(e.Summary) || len(e.Summary) > model.MaxEntrySummary {
		e.Summary = ""
	}
	if !utf8.ValidString(e.Content) || len(e.Content) > model.MaxEntryContent {
		e.Content = ""
	}
	if len(e.URL) > model.MaxURLLength {
		e.URL = ""
	}
	if len(e.Image) > model.MaxURLLength {
		e.Image = ""
	}
	if fe.Enclosure != nil && len(fe.Enclosure.URL) <= model.MaxURLLength {
		e.Enclosure = &model.EntryMedia{URL: fe.Enclosure.URL, Type: fe.Enclosure.Type, Length: fe.Enclosure.Length}
	}
	pub := fe.Published
	if pub.IsZero() {
		pub = now
	}
	e.Published = ts(pub)
	if !fe.Updated.IsZero() {
		e.Updated = ts(fe.Updated)
	} else {
		e.Updated = e.Published
	}
	return e
}

// sameContent reports whether a new read of an entry changes nothing the
// devices show.
func sameContent(a, b *model.Entry) bool {
	same := a.URL == b.URL && a.Title == b.Title && a.Author == b.Author && a.Summary == b.Summary &&
		a.Content == b.Content && a.Image == b.Image && a.Published.Equal(b.Published.Time) && a.Updated.Equal(b.Updated.Time)
	if !same {
		return false
	}
	switch {
	case a.Enclosure == nil && b.Enclosure == nil:
		return true
	case a.Enclosure == nil || b.Enclosure == nil:
		return false
	}
	return *a.Enclosure == *b.Enclosure
}

// Prune removes expired entries (store.ExpiredEntries), in batches.
func (r *Reader) Prune(ctx context.Context) (int, error) {
	r.init()
	cutoff := r.Now().AddDate(0, 0, -r.Cfg.KeepDays)
	total := 0
	for {
		var n int
		err := r.Do(func(db *store.DB) error {
			ids, err := db.ExpiredEntries(ctx, cutoff, 500)
			if err != nil || len(ids) == 0 {
				return err
			}
			n = len(ids)
			return db.ServerUpdate(ctx, func(tx *store.Tx) error {
				for _, id := range ids {
					if err := tx.DeleteEntry(id); err != nil {
						return err
					}
				}
				return nil
			})
		})
		total += n
		if err != nil || n == 0 {
			return total, err
		}
	}
}
