package feeds

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// UserAgent is what Life calls itself when it reads a feed or a page.
const UserAgent = "Mozilla/5.0 (compatible; Life Suite feeds)"

// MaxFeed is the most of a feed that is read; a longer one fails.
const MaxFeed = 10 << 20

// maxPage is the most of a web page that discovery reads: YouTube's pages
// put their feed link after a MiB of scripts.
const maxPage = 4 << 20

var (
	// ErrGone: the feed answers 410 Gone, it has ended for good.
	ErrGone = errors.New("feed gone (410)")
	// ErrTooLarge: longer than MaxFeed.
	ErrTooLarge = errors.New("feed larger than 10 MiB")
)

// Validators are what an earlier read of a feed answered, for a
// conditional request.
type Validators struct {
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
}

// Result is one read of a feed.
type Result struct {
	Feed        *Feed      // nil when NotModified
	NotModified bool       // 304: nothing new since the validators given
	Validators  Validators // for the next read
	// Moved is where every redirect led when all of them were permanent
	// (301, 308): the feed's new address. "" otherwise.
	Moved string
}

// Fetch reads the feed at raw (http or https), conditionally when v is not
// empty. The client's timeout applies; redirects are followed as it does.
func Fetch(ctx context.Context, client *http.Client, raw string, v Validators) (*Result, error) {
	resp, moved, err := get(ctx, client, raw, func(h http.Header) {
		h.Set("Accept", "application/rss+xml, application/atom+xml, application/feed+json, application/json;q=0.9, application/xml;q=0.9, text/xml;q=0.9, */*;q=0.5")
		if v.ETag != "" {
			h.Set("If-None-Match", v.ETag)
		}
		if v.LastModified != "" {
			h.Set("If-Modified-Since", v.LastModified)
		}
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	res := &Result{Moved: moved, Validators: Validators{ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified")}}
	switch {
	case resp.StatusCode == http.StatusNotModified:
		res.NotModified = true
		if res.Validators == (Validators{}) {
			res.Validators = v
		}
		return res, nil
	case resp.StatusCode == http.StatusGone:
		return nil, fmt.Errorf("%s: %w", raw, ErrGone)
	case resp.StatusCode/100 != 2:
		return nil, fmt.Errorf("%s: %s", raw, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxFeed+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", raw, err)
	}
	if len(data) > MaxFeed {
		return nil, fmt.Errorf("%s: %w", raw, ErrTooLarge)
	}
	addr := resp.Request.URL.String()
	if res.Feed, err = Parse(data, addr); err != nil {
		return nil, fmt.Errorf("%s: %w", raw, err)
	}
	return res, nil
}

// get sends a GET for raw with the headers set by header, following
// redirects. moved is the final address when every redirect was permanent.
// The response may have any status; the caller closes its body.
func get(ctx context.Context, client *http.Client, raw string, header func(http.Header)) (resp *http.Response, moved string, err error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, "", fmt.Errorf("feeds: %q is not a web address", raw)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", UserAgent)
	if header != nil {
		header(req.Header)
	}
	if IsYouTube(u.String()) {
		// Skips the cookie consent page YouTube shows in Europe instead
		// of the channel's page.
		req.Header.Set("Cookie", "SOCS=CAI")
	}
	c := *client
	permanent, redirected := true, false
	next := client.CheckRedirect
	c.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		redirected = true
		if s := r.Response.StatusCode; s != http.StatusMovedPermanently && s != http.StatusPermanentRedirect {
			permanent = false
		}
		if next != nil {
			return next(r, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	resp, err = c.Do(req)
	if err != nil {
		return nil, "", err
	}
	if redirected && permanent {
		moved = resp.Request.URL.String()
	}
	return resp, moved, nil
}

// webAddress is raw as a web address: https:// added when it has no scheme.
func webAddress(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("feeds: %q is not a web address", raw)
	}
	return u, nil
}
