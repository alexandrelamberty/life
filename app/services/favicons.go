package services

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"life/core/bookmarks"
)

// FaviconPrefix is where the app serves the sites' icons: /favicon/<host>
// (decision 0114).
const FaviconPrefix = "/favicon/"

// How long a site's icon, or its lack of one, is kept before the site is
// asked again.
const (
	faviconKeep   = 30 * 24 * time.Hour
	faviconNoneOK = 7 * 24 * time.Hour
)

// validHost is a host name or address with an optional port: nothing that
// could leave the cache folder.
var validHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:[0-9]{1,5})?$`)

// faviconCache keeps sites' icons in the state folder, on this device only
// (never synced): <host>.icon, or <host>.none when the site has none.
// Six fetches at most run at once, and one per host.
type faviconCache struct {
	dir   string
	mu    sync.Mutex
	busy  map[string]*sync.WaitGroup
	slots chan struct{}
}

func (c *faviconCache) paths(host string) (icon, none string) {
	name := strings.ReplaceAll(host, ":", "_") // a port: no ":" in Windows file names
	return filepath.Join(c.dir, name+".icon"), filepath.Join(c.dir, name+".none")
}

// cached returns a kept icon and whether it is still fresh, or that the
// site is known to have none.
func (c *faviconCache) cached(host string, now time.Time) (icon []byte, fresh, none bool) {
	ip, np := c.paths(host)
	if fi, err := os.Stat(ip); err == nil {
		if b, err := os.ReadFile(ip); err == nil {
			return b, now.Sub(fi.ModTime()) < faviconKeep, false
		}
	}
	if fi, err := os.Stat(np); err == nil && now.Sub(fi.ModTime()) < faviconNoneOK {
		return nil, false, true
	}
	return nil, false, false
}

// get returns host's icon: kept, or fetched (https, then http) and kept.
// An old icon is served when fetching fails.
func (c *faviconCache) get(ctx context.Context, client *http.Client, host string) ([]byte, bool) {
	for {
		b, fresh, none := c.cached(host, time.Now())
		if fresh {
			return b, true
		}
		if none {
			return nil, false
		}
		c.mu.Lock()
		if wg := c.busy[host]; wg != nil { // another request fetches it: wait, then read the cache
			c.mu.Unlock()
			wg.Wait()
			if b, _, none := c.cached(host, time.Now()); b != nil || none {
				return b, b != nil
			}
			if ctx.Err() != nil {
				return nil, false
			}
			continue
		}
		wg := &sync.WaitGroup{}
		wg.Add(1)
		c.busy[host] = wg
		c.mu.Unlock()
		got, ok := c.fetch(ctx, client, host, b)
		c.mu.Lock()
		delete(c.busy, host)
		c.mu.Unlock()
		wg.Done()
		return got, ok
	}
}

func (c *faviconCache) fetch(ctx context.Context, client *http.Client, host string, old []byte) ([]byte, bool) {
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return old, old != nil
	}
	b, _, err := bookmarks.Favicon(ctx, client, "https", host)
	if err != nil && ctx.Err() == nil {
		b, _, err = bookmarks.Favicon(ctx, client, "http", host)
	}
	if ctx.Err() != nil { // the page no longer wants it: nothing learnt
		return old, old != nil
	}
	ip, np := c.paths(host)
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return b, b != nil
	}
	if err != nil {
		if old != nil {
			now := time.Now()
			os.Chtimes(ip, now, now) // keep the old one a while longer
			return old, true
		}
		os.WriteFile(np, nil, 0o600)
		return nil, false
	}
	tmp := ip + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, ip)
		os.Remove(np)
	}
	return b, true
}

// FaviconHandler serves /favicon/<host>: the site's icon, from the cache
// or fetched once (decision 0114); 404 when it has none or app.favicons is
// off.
func (a *App) FaviconHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, err := url.PathUnescape(strings.TrimPrefix(r.URL.EscapedPath(), FaviconPrefix))
		host = strings.ToLower(host)
		if err != nil || !validHost.MatchString(host) || !a.c.Config().Config.App.Favicons {
			http.NotFound(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		b, ok := a.Bookmarks.icons.get(ctx, a.Bookmarks.client, host)
		if !ok {
			w.Header().Set("Cache-Control", "max-age=3600")
			http.NotFound(w, r)
			return
		}
		typ, _ := bookmarks.IconType(b)
		w.Header().Set("Content-Type", typ)
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(b)
	})
}
