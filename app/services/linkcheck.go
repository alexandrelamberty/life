package services

// Link checks in the background (decision 0119): on the desktop, a few
// bookmarked links at a time, each about once a month, while the app is
// open and app.link_checks is on. The Bookmarks screen can ask for checks
// at once. Results go to the client's bookmark_state; the screen hears of
// them through EventLinkChecks.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"life/core/bookmarks"
	"life/core/items"
	"life/core/model"
	"life/core/store"
)

// EventLinkChecks carries LinkChecks: a run started, moved on or ended.
const EventLinkChecks = "bookmarks:checks"

// Pacing of the background checks.
const (
	linkStartDelay = 2 * time.Minute  // after the app starts: let it settle and sync first
	linkBatch      = 40               // addresses a run checks
	linkBetween    = 30 * time.Second // between runs while some are due
	linkIdle       = time.Hour        // when none is due, or checks are off
	linkOffline    = 10 * time.Minute // after a run that reached no site
	linkSitePause  = time.Second      // between two addresses of one site
)

// linkChecker runs the checks. It is idle until started (App.Start on a
// platform with LinkChecks).
type linkChecker struct {
	a       *App
	mu      sync.Mutex
	started bool
	st      LinkChecks
	asked   chan []bookmarks.Target
	sleep   func(context.Context, time.Duration) bool // tests shorten it
}

func newLinkChecker(a *App) *linkChecker {
	return &linkChecker{a: a, asked: make(chan []bookmarks.Target, 8), sleep: sleepCtx}
}

// sleepCtx waits d; false when ctx ended first.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (c *linkChecker) state() LinkChecks {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.st
	st.Available = c.started
	st.Enabled = c.a.c.Config().Config.App.LinkChecks
	return st
}

func (c *linkChecker) set(f func(*LinkChecks)) {
	c.mu.Lock()
	f(&c.st)
	c.mu.Unlock()
	c.a.emit.Emit(EventLinkChecks, c.state())
}

// run checks due links until ctx ends; asked checks go first.
func (c *linkChecker) run(ctx context.Context) {
	c.mu.Lock()
	c.started = true
	c.mu.Unlock()
	wait := linkStartDelay
	for {
		var asked []bookmarks.Target
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case asked = <-c.asked:
			t.Stop()
		case <-t.C:
		}
		if asked != nil {
			c.check(ctx, asked)
			wait = linkBetween
			continue
		}
		if !c.a.c.Config().Config.App.LinkChecks {
			wait = linkIdle
			continue
		}
		due, err := c.due(ctx)
		if err != nil || len(due) == 0 {
			wait = linkIdle
			continue
		}
		if errors.Is(c.check(ctx, due), bookmarks.ErrOffline) {
			wait = linkOffline
		} else {
			wait = linkBetween
		}
	}
}

// due lists the addresses to check now.
func (c *linkChecker) due(ctx context.Context) ([]bookmarks.Target, error) {
	l, err := bookmarks.LoadLibrary(ctx, c.a.c.DB)
	if err != nil {
		return nil, err
	}
	states, err := c.a.c.DB.BookmarkStates(ctx)
	if err != nil {
		return nil, err
	}
	return bookmarks.Due(l.Saved(), states, time.Now(), linkBatch, false), nil
}

// check runs one batch, telling the screen as it goes.
func (c *linkChecker) check(ctx context.Context, ts []bookmarks.Target) error {
	c.set(func(s *LinkChecks) { s.Running, s.Done, s.Total, s.Offline = true, 0, len(ts), false })
	ch := &bookmarks.Checker{DB: c.a.c.DB, Client: c.a.Bookmarks.client, Pause: linkSitePause}
	_, err := ch.Run(ctx, ts, func(done, total int) {
		if done%5 == 0 || done == total {
			c.set(func(s *LinkChecks) { s.Done = done })
		}
	})
	c.set(func(s *LinkChecks) {
		s.Running, s.Last, s.Offline = false, c.a.ts(time.Now()), errors.Is(err, bookmarks.ErrOffline)
	})
	if err != nil && !errors.Is(err, bookmarks.ErrOffline) && ctx.Err() == nil {
		c.a.log.Warn("link checks", "err", err)
	}
	return err
}

// CheckLinks checks the links q picks at once, however recently they were
// checked (decision 0119), and returns how many addresses. Desktop only:
// checks need the app's background work.
func (s *BookmarkService) CheckLinks(q BookmarkQuery) (int, error) {
	if !s.checks.state().Available {
		return 0, ErrNotOnPlatform
	}
	ctx := context.Background()
	l, err := s.library(ctx)
	if err != nil {
		return 0, err
	}
	rs, err := s.rows(ctx, l, q)
	if err != nil {
		return 0, err
	}
	saved := make([]bookmarks.Saved, len(rs))
	for i, r := range rs {
		saved[i] = r.Saved
	}
	ts := bookmarks.Due(saved, nil, time.Now(), 0, true)
	if len(ts) == 0 {
		return 0, nil
	}
	select {
	case s.checks.asked <- ts:
	default:
		return 0, errors.New("link checks: busy; try again in a moment")
	}
	return len(ts), nil
}

// LinkChecks returns the state of the link checks.
func (s *BookmarkService) LinkChecks() LinkChecks { return s.checks.state() }

// PreviewPrefix is where the app serves bookmarks' preview pictures:
// /preview/<bookmark ID> (decision 0119).
const PreviewPrefix = "/preview/"

// Preview pictures: the page's og:image, kept in the state folder.
const (
	maxPreview  = 1 << 20
	previewKeep = 30 * 24 * time.Hour
)

// previewFile is where the picture at u is kept.
func (s *BookmarkService) previewFile(u string) string {
	h := sha256.Sum256([]byte(u))
	return filepath.Join(s.a.c.Config().Paths.StateDir, "previews", hex.EncodeToString(h[:16])+".img")
}

// checksOn reports whether this device checks links: a platform that
// does (the desktop) with app.link_checks on.
func (s *BookmarkService) checksOn() bool {
	return s.a.opts.Platform.LinkChecks && s.a.c.Config().Config.App.LinkChecks
}

// peekTimeout bounds one check made because a bookmark is shown.
const peekTimeout = 15 * time.Second

// peek checks the address raw now when it was never checked and this
// device checks links, so a bookmark on screen gets its picture and
// description without waiting for the background run (decision 0119). A
// few run at once (s.peeks); the state after it is returned.
func (s *BookmarkService) peek(ctx context.Context, raw string) (*store.BookmarkState, error) {
	key := items.URLKey(raw)
	st, err := s.a.c.DB.BookmarkState(ctx, key)
	if err != nil || st.Checked != "" || !s.checksOn() || !webURL(raw) {
		return st, err
	}
	select {
	case s.peeks <- struct{}{}:
		defer func() { <-s.peeks }()
	case <-ctx.Done():
		return st, ctx.Err()
	}
	// Another request may have checked it while this one waited.
	if st, err = s.a.c.DB.BookmarkState(ctx, key); err != nil || st.Checked != "" {
		return st, err
	}
	cctx, cancel := context.WithTimeout(ctx, peekTimeout)
	res := bookmarks.Check(cctx, s.client, raw)
	cancel()
	if ctx.Err() != nil {
		return st, ctx.Err()
	}
	err = s.a.c.DB.PutLinkCheck(context.WithoutCancel(ctx), key, store.LinkCheck{
		Status: string(res.Status), Code: res.Code, FinalURL: res.FinalURL, Error: res.Err,
		Description: res.Description, Image: res.Image,
	}, time.Now())
	if err != nil {
		return st, err
	}
	return s.a.c.DB.BookmarkState(ctx, key)
}

// warm peeks at the bookmarks ids in the background, one after another:
// the next ones in triage, so their cards are ready when reached.
func (s *BookmarkService) warm(urls []string) {
	if len(urls) == 0 || !s.checksOn() {
		return
	}
	go func() {
		for _, u := range urls {
			s.peek(context.Background(), u)
		}
	}()
}

// frameKeep is how long an answer of Framable is kept.
const frameKeep = 24 * time.Hour

type frameAnswer struct {
	ok bool
	at time.Time
}

// Framable reports whether the page at raw lets the app show it live, in a
// frame (decision 0119: the website preview of triage and the details
// column). It asks the site once a day at most, and only on a device that
// checks links: showing the page reads it from the site, as a check does.
func (s *BookmarkService) Framable(raw string) bool {
	if !s.checksOn() || !webURL(raw) {
		return false
	}
	if v, ok := s.frames.Load(raw); ok {
		if a := v.(frameAnswer); time.Since(a.at) < frameKeep {
			return a.ok
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), peekTimeout)
	defer cancel()
	ok := bookmarks.FrameCheck(ctx, s.client, raw)
	s.frames.Store(raw, frameAnswer{ok: ok, at: time.Now()})
	return ok
}

func webURL(raw string) bool {
	return strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://")
}

// preview returns the picture of the bookmark id: kept, or fetched (the
// page checked first when it never was).
func (s *BookmarkService) preview(ctx context.Context, id string) ([]byte, string, bool) {
	it, err := s.a.c.DB.Item(ctx, id)
	if err != nil || it.Type != model.TypeBookmark {
		return nil, "", false
	}
	st, err := s.peek(ctx, model.URLOf(it.Meta))
	if err != nil || st.Image == "" {
		return nil, "", false
	}
	f := s.previewFile(st.Image)
	if fi, err := os.Stat(f); err == nil && time.Since(fi.ModTime()) < previewKeep {
		if b, err := os.ReadFile(f); err == nil {
			if typ, ok := bookmarks.IconType(b); ok {
				return b, typ, true
			}
		}
	}
	if !s.checksOn() {
		return nil, "", false
	}
	b, err := fetchPicture(ctx, s.client, st.Image)
	if err != nil {
		return nil, "", false
	}
	typ, ok := bookmarks.IconType(b)
	if !ok {
		return nil, "", false
	}
	if os.MkdirAll(filepath.Dir(f), 0o700) == nil {
		tmp := f + ".tmp"
		if os.WriteFile(tmp, b, 0o600) == nil {
			os.Rename(tmp, f)
		}
	}
	return b, typ, true
}

func fetchPicture(ctx context.Context, client *http.Client, u string) ([]byte, error) {
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return nil, errors.New("not a web address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", bookmarks.UserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, errors.New(resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPreview+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxPreview {
		return nil, errors.New("picture too large")
	}
	return b, nil
}

// PreviewHandler serves /preview/<bookmark ID>: the page's picture, from
// the cache or fetched once, the page checked first when it never was
// (decision 0119); 404 when it has none.
func (a *App) PreviewHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, PreviewPrefix)
		if !model.IsID(id) {
			http.NotFound(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), peekTimeout+20*time.Second)
		defer cancel()
		b, typ, ok := a.Bookmarks.preview(ctx, id)
		if !ok {
			// Not cached: a later check may find one.
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", typ)
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(b)
	})
}
