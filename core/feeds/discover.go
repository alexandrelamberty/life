package feeds

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"
)

// Candidate is a feed that discovery found.
type Candidate struct {
	URL     string `json:"url"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Site    string `json:"site,omitempty"`
	Entries int    `json:"entries"`
	// PerMonth is about how many entries it publishes a month, from the
	// dates it lists (0 when it lists fewer than two dated ones); Last is
	// its newest entry's date; Latest its newest few, for a preview
	// (decision 0118).
	PerMonth float64   `json:"per_month"`
	Last     time.Time `json:"last,omitzero"`
	Latest   []Preview `json:"latest,omitempty"`
}

// Preview is an entry of a feed found, before it is added.
type Preview struct {
	Title     string    `json:"title"`
	URL       string    `json:"url,omitempty"`
	Published time.Time `json:"published,omitzero"`
}

// previewCount is how many entries a candidate's preview has.
const previewCount = 5

// ErrNoFeed: the page names no feed and none is at the usual addresses.
var ErrNoFeed = errors.New("no feed found")

// commonPaths are where sites usually keep their feed, tried when a page
// names none.
var commonPaths = []string{"/feed", "/rss", "/feed.xml", "/rss.xml", "/atom.xml", "/index.xml", "/feed.json"}

// maxCandidates is how many of a page's feed links are read.
const maxCandidates = 8

// Discover finds the feeds of raw, an address a person gives (https:// is
// added without a scheme): a feed itself; a YouTube channel or playlist; a
// page's alternate links to feeds (each read to check it, its title and
// kind); else the usual feed addresses of the site. The first is the best.
func Discover(ctx context.Context, client *http.Client, raw string) ([]Candidate, error) {
	u, err := webAddress(raw)
	if err != nil {
		return nil, err
	}
	if yt := YouTubeFeed(u); yt != "" {
		c, err := candidate(ctx, client, yt)
		if err != nil {
			return nil, err
		}
		return []Candidate{c}, nil
	}
	resp, _, err := get(ctx, client, u.String(), func(h http.Header) {
		h.Set("Accept", "text/html, application/rss+xml, application/atom+xml, application/feed+json, */*;q=0.5")
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("%s: %s", u, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	if err != nil {
		return nil, err
	}
	final := resp.Request.URL
	if f, err := Parse(data, final.String()); err == nil {
		return []Candidate{fromFeed(f)}, nil
	}
	var out []Candidate
	seen := map[string]bool{}
	links := feedLinks(data, final)
	if len(links) == 0 && IsYouTube(final.String()) {
		if id := channelID(data); id != "" {
			links = []string{youtubeFeed + "?channel_id=" + id}
		}
	}
	for _, l := range links {
		if seen[l] || len(seen) == maxCandidates {
			continue
		}
		seen[l] = true
		if c, err := candidate(ctx, client, l); err == nil {
			out = append(out, c)
		} else if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	for _, p := range commonPaths {
		l := (&url.URL{Scheme: final.Scheme, Host: final.Host, Path: p}).String()
		if seen[l] {
			continue
		}
		if c, err := candidate(ctx, client, l); err == nil {
			return []Candidate{c}, nil
		} else if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, fmt.Errorf("%s: %w", u, ErrNoFeed)
}

func candidate(ctx context.Context, client *http.Client, u string) (Candidate, error) {
	res, err := Fetch(ctx, client, u, Validators{})
	if err != nil {
		return Candidate{}, err
	}
	return fromFeed(res.Feed), nil
}

func fromFeed(f *Feed) Candidate {
	c := Candidate{URL: f.URL, Kind: f.Kind, Title: f.Title, Site: f.Site, Entries: len(f.Entries)}
	es := slices.Clone(f.Entries)
	slices.SortStableFunc(es, func(a, b Entry) int { return b.Published.Compare(a.Published) })
	c.PerMonth, c.Last = Rate(es)
	for _, e := range es[:min(len(es), previewCount)] {
		c.Latest = append(c.Latest, Preview{Title: e.Title, URL: e.URL, Published: e.Published})
	}
	return c
}

// Rate is how many entries a month entries (newest first) were published
// at, over the span from the oldest dated one to the newest, and the newest
// date. Fewer than two dated entries give no rate.
func Rate(entries []Entry) (perMonth float64, last time.Time) {
	var dated []time.Time
	for _, e := range entries {
		if !e.Published.IsZero() {
			dated = append(dated, e.Published)
		}
	}
	if len(dated) == 0 {
		return 0, time.Time{}
	}
	last = dated[0]
	if len(dated) < 2 {
		return 0, last
	}
	days := last.Sub(dated[len(dated)-1]).Hours() / 24
	if days < 1 {
		days = 1
	}
	return float64(len(dated)-1) / days * 30, last
}

// feedTypes are the link types of feeds.
var feedTypes = map[string]bool{
	"application/rss+xml": true, "application/atom+xml": true, "application/feed+json": true,
	"application/rdf+xml": true, "application/json": true, "application/x.atom+xml": true, "text/xml": true,
	"application/xml": true,
}

// feedLinks are a page's <link rel="alternate"> to feeds, absolute, in
// page order (respecting <base href>), comment feeds last.
func feedLinks(page []byte, base *url.URL) []string {
	z := xhtml.NewTokenizer(bytes.NewReader(page))
	var main, comments []string
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			return append(main, comments...)
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			name, has := z.TagName()
			tag := string(name)
			if tag == "body" {
				return append(main, comments...)
			}
			if !has || (tag != "link" && tag != "base") {
				continue
			}
			a := map[string]string{}
			for {
				k, v, more := z.TagAttr()
				a[string(k)] = strings.TrimSpace(string(v))
				if !more {
					break
				}
			}
			if tag == "base" {
				if b, err := url.Parse(a["href"]); err == nil && a["href"] != "" {
					base = base.ResolveReference(b)
				}
				continue
			}
			rel := " " + strings.ToLower(a["rel"]) + " "
			typ := strings.ToLower(strings.TrimSpace(strings.Split(a["type"], ";")[0]))
			if !strings.Contains(rel, " alternate ") || !feedTypes[typ] {
				continue
			}
			l := webURL(base, a["href"])
			if l == "" {
				continue
			}
			t := strings.ToLower(a["title"])
			if strings.Contains(t, "comment") || strings.Contains(t, "commentaire") {
				comments = append(comments, l)
			} else {
				main = append(main, l)
			}
		}
	}
}

const youtubeFeed = "https://www.youtube.com/feeds/videos.xml"

// IsYouTube reports whether raw is on YouTube.
func IsYouTube(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	h = strings.TrimPrefix(h, "m.")
	return h == "youtube.com" || h == "youtu.be" || h == "music.youtube.com"
}

var channelRe = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)

// YouTubeFeed is the feed of a YouTube address that names its channel or
// playlist (/channel/UC…, ?list=…, the feed itself); "" for the others,
// such as @handles, which discovery reads the page of.
func YouTubeFeed(u *url.URL) string {
	if !IsYouTube(u.String()) {
		return ""
	}
	q := u.Query()
	if u.Path == "/feeds/videos.xml" {
		for _, k := range []string{"channel_id", "playlist_id", "user"} {
			if v := q.Get(k); v != "" {
				return youtubeFeed + "?" + k + "=" + url.QueryEscape(v)
			}
		}
		return ""
	}
	if l := q.Get("list"); l != "" && (u.Path == "/playlist" || u.Path == "/watch") {
		return youtubeFeed + "?playlist_id=" + url.QueryEscape(l)
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) >= 2 && parts[0] == "channel" && channelRe.MatchString(parts[1]) {
		return youtubeFeed + "?channel_id=" + parts[1]
	}
	return ""
}

var pageChannelRe = regexp.MustCompile(`(?:"(?:channelId|externalId|browseId)"\s*:\s*"|itemprop="(?:channelId|identifier)"\s+content="|/channel/)(UC[A-Za-z0-9_-]{22})`)

// channelID finds the channel of a YouTube page from its markup, for pages
// that have no feed link (or a consent page in between).
func channelID(page []byte) string {
	if m := pageChannelRe.FindSubmatch(page); m != nil {
		return string(m[1])
	}
	return ""
}
