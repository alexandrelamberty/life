package items

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"life/core/model"
	"life/core/store"
)

// SameURL reports whether two URLs name the same page (URLKey). Empty URLs
// never match.
func SameURL(a, b string) bool {
	ka, kb := URLKey(a), URLKey(b)
	return ka != "" && ka == kb
}

// trackingParams are query parameters that only say where a link was
// clicked; utm_* are matched by prefix.
var trackingParams = map[string]bool{"fbclid": true, "gclid": true, "dclid": true, "msclkid": true,
	"mc_cid": true, "mc_eid": true, "igshid": true, "yclid": true, "_ga": true}

// URLKey is a URL written the one way duplicates are found by (decisions
// 0112, 0113): spaces around it dropped; for http and https, the scheme
// (http and https count as one), a "www." before the host, the host's case,
// a default port, a trailing slash, an empty query or fragment and tracking
// parameters (utm_*, fbclid, gclid…) do not count, and the other query
// parameters are sorted. The path's case and the fragment count. Other
// schemes (file:, javascript:…) are compared as written.
func URLKey(s string) string {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return s
	}
	host := strings.ToLower(u.Hostname())
	host = strings.TrimPrefix(host, "www.")
	if p := u.Port(); p != "" && p != "80" && p != "443" {
		host += ":" + p
	}
	q := u.Query()
	for k := range q {
		if trackingParams[strings.ToLower(k)] || strings.HasPrefix(strings.ToLower(k), "utm_") {
			q.Del(k)
		}
	}
	key := "web://" + host + strings.TrimRight(u.EscapedPath(), "/")
	if enc := q.Encode(); enc != "" {
		key += "?" + enc
	}
	if u.Fragment != "" {
		key += "#" + u.EscapedFragment()
	}
	return key
}

// ByURL returns the live item of type t (archived ones included) whose URL
// is url, other than the item except; nil when there is none.
func (s *Service) ByURL(ctx context.Context, t model.ItemType, url, except string) (*model.Item, error) {
	if url == "" {
		return nil, nil
	}
	all, err := s.DB.Items(ctx, store.ItemFilter{Type: t, Archived: store.ArchivedInclude})
	if err != nil {
		return nil, err
	}
	for _, it := range all {
		if it.ID != except && SameURL(model.URLOf(it.Meta), url) {
			return it, nil
		}
	}
	return nil, nil
}

// DuplicateURLError says an item of the same type already has the URL.
type DuplicateURLError struct {
	URL   string
	Found *model.Item
}

func (e *DuplicateURLError) Error() string {
	return fmt.Sprintf("a %s with the URL %s is already saved: %s %q", e.Found.Type, e.URL, e.Found.ID, e.Found.DisplayTitle())
}

// NoDuplicateURL refuses a second item of it's type with its URL.
func (s *Service) NoDuplicateURL(ctx context.Context, it *model.Item) error {
	u := model.URLOf(it.Meta)
	found, err := s.ByURL(ctx, it.Type, u, it.ID)
	if err != nil || found == nil {
		return err
	}
	return &DuplicateURLError{URL: u, Found: found}
}
