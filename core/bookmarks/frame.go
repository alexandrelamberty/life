package bookmarks

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// Framable reports whether a page sent with the headers h lets another
// page show it in a frame (decision 0119: triage's live preview). It does
// not when X-Frame-Options is set (DENY, SAMEORIGIN, or the old ALLOW-FROM),
// or when a Content-Security-Policy has frame-ancestors without "*".
func Framable(h http.Header) bool {
	for _, v := range h.Values("X-Frame-Options") {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	for _, v := range h.Values("Content-Security-Policy") {
		for _, policy := range strings.Split(v, ",") {
			for _, dir := range strings.Split(policy, ";") {
				f := strings.Fields(strings.ToLower(dir))
				if len(f) == 0 || f[0] != "frame-ancestors" {
					continue
				}
				open := false
				for _, src := range f[1:] {
					if src == "*" {
						open = true
					}
				}
				if !open {
					return false
				}
			}
		}
	}
	return true
}

// FrameCheck asks the page at raw whether it may be shown in a frame: one
// GET with the bookmarks' user agent, redirects followed, the body not
// read. A page that fails, answers 400 or more, or is not HTML says no.
func FrameCheck(ctx context.Context, client *http.Client, raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	ct := resp.Header.Get("Content-Type")
	return resp.StatusCode < 400 && (ct == "" || strings.Contains(ct, "html")) && Framable(resp.Header)
}
