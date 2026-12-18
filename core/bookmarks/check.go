package bookmarks

// Link checks (decision 0119): does a bookmark still lead somewhere, has it
// moved for good, and what does its page say about itself (a description
// and a preview picture for the library and triage).

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"life/core/items"
)

// LinkStatus is what a link check found.
type LinkStatus string

const (
	LinkOK         LinkStatus = "ok"         // the page answered
	LinkMoved      LinkStatus = "moved"      // a permanent redirect to another address (301, 308)
	LinkGone       LinkStatus = "gone"       // 404 or 410
	LinkError      LinkStatus = "error"      // no answer, a TLS or DNS error, a server error
	LinkRestricted LinkStatus = "restricted" // 401, 403, 429…: there, but not for a robot
	LinkSkipped    LinkStatus = "skipped"    // not a web address (javascript:, file:, place:)
)

// Broken reports whether a link counts as broken in the library: gone, or
// failing at least twice in a row (one failure may be the network's).
func Broken(s LinkStatus, fails int) bool {
	return s == LinkGone || (s == LinkError && fails >= 2)
}

// CheckResult is the outcome of a link check.
type CheckResult struct {
	Status      LinkStatus
	Code        int    // the final HTTP status; 0 when none came
	FinalURL    string // where a moved link leads now
	Description string
	Image       string
	Err         string // what failed, for LinkError
}

// Hop is one redirect of a chain: its status code and where it leads.
type Hop struct {
	Code int
	To   string
}

// maxHops caps a redirect chain, as browsers do.
const maxHops = 10

// Check reads raw (decision 0119): one GET with the bookmarks' user agent,
// redirects followed, and of an HTML page only the first MiB of <head> for
// its description and preview picture. client's own redirect policy is not
// used; its transport and timeout are.
func Check(ctx context.Context, client *http.Client, raw string) CheckResult {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return CheckResult{Status: LinkSkipped}
	}
	var hops []Hop
	c := *client
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxHops {
			return errors.New("too many redirects")
		}
		code := 0
		if req.Response != nil {
			code = req.Response.StatusCode
		}
		hops = append(hops, Hop{Code: code, To: req.URL.String()})
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return CheckResult{Status: LinkSkipped}
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
	resp, err := c.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return CheckResult{Status: LinkError, Err: ctx.Err().Error()}
		}
		return CheckResult{Status: LinkError, Err: shortErr(err)}
	}
	defer resp.Body.Close()
	res := Classify(raw, resp.StatusCode, hops)
	if res.Status == LinkOK || res.Status == LinkMoved {
		if ct := resp.Header.Get("Content-Type"); ct == "" || strings.Contains(ct, "html") {
			p := parsePage(io.LimitReader(resp.Body, maxPage), resp.Request.URL)
			res.Description, res.Image = p.Description, p.Image
		}
	}
	return res
}

// Classify turns a check's final status code and redirect chain into its
// outcome. A link has moved when the chain starts with a permanent redirect
// and ends, answering, at another address than raw by items.URLKey (so
// http to https, www. and a trailing slash are not moves).
func Classify(raw string, code int, hops []Hop) CheckResult {
	res := CheckResult{Code: code}
	switch {
	case code == http.StatusNotFound || code == http.StatusGone:
		res.Status = LinkGone
	case code == http.StatusUnauthorized || code == http.StatusForbidden || code == http.StatusTooManyRequests ||
		code == http.StatusMethodNotAllowed || code == http.StatusNotAcceptable || code == 999: // 999: LinkedIn's "no robots"
		res.Status = LinkRestricted
	case code >= 500 || code < 200:
		res.Status = LinkError
		res.Err = http.StatusText(code)
	case code >= 400:
		res.Status = LinkError
		res.Err = http.StatusText(code)
	default:
		res.Status = LinkOK
	}
	if res.Status != LinkOK || len(hops) == 0 {
		return res
	}
	first := hops[0].Code
	if first != http.StatusMovedPermanently && first != http.StatusPermanentRedirect {
		return res
	}
	final := hops[len(hops)-1].To
	if items.URLKey(final) != items.URLKey(raw) {
		res.Status = LinkMoved
		res.FinalURL = final
	}
	return res
}

// shortErr is a network error without the request's URL in front of it.
func shortErr(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	s := err.Error()
	if len(s) > 200 {
		s = cut(s, 200)
	}
	return s
}
