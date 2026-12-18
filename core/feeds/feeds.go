// Package feeds reads web feeds for the feed items (decision 0116): RSS
// (0.9x, 1.0, 2.0), Atom and JSON Feed through gofeed, YouTube's Atom feeds
// with their videos, discovery of a site's feeds, and OPML.
//
// It has no state: what it reads becomes feed items (Import, Save) and,
// from phase F, entries.
package feeds

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"
	ext "github.com/mmcdole/gofeed/extensions"
)

// Kinds of feed, the feed item's kind field.
const (
	KindRSS     = "rss"
	KindAtom    = "atom"
	KindJSON    = "json"
	KindYouTube = "youtube"
)

// Feed is a feed as read.
type Feed struct {
	URL         string  `json:"url"` // where it was read from
	Kind        string  `json:"kind"`
	Title       string  `json:"title"`
	Site        string  `json:"site,omitempty"` // the site's page, http(s)
	Description string  `json:"description,omitempty"`
	Image       string  `json:"image,omitempty"`
	Entries     []Entry `json:"entries"`
}

// Entry is one entry of a feed: a post, an episode, a video.
type Entry struct {
	// Key identifies the entry within its feed across reads: its id (guid),
	// else its link, else a hash of its title and date. YouTube entries use
	// the video ID ("yt:" and the ID).
	Key       string    `json:"key"`
	URL       string    `json:"url,omitempty"`
	Title     string    `json:"title"`
	Author    string    `json:"author,omitempty"`
	Published time.Time `json:"published,omitzero"` // zero when the feed gives none
	Updated   time.Time `json:"updated,omitzero"`
	Summary   string    `json:"summary,omitempty"` // as the feed gives it: HTML or text
	Content   string    `json:"content,omitempty"` // the full HTML, when the feed has it
	Image     string    `json:"image,omitempty"`   // a thumbnail
	Enclosure *Media    `json:"enclosure,omitempty"`
}

// Media is an entry's attached file: a podcast episode's audio.
type Media struct {
	URL    string `json:"url"`
	Type   string `json:"type,omitempty"`
	Length int64  `json:"length,omitempty"`
}

// ErrNotFeed: what was read is no feed (an HTML page, an image…).
var ErrNotFeed = errors.New("not a feed")

// Parse reads a feed from data, read from address feedURL. The encoding
// comes from the XML declaration (UTF-8 without one). Links are made absolute, text
// fields have their spaces tidied; entries keep the feed's order.
func Parse(data []byte, feedURL string) (*Feed, error) {
	gf, err := gofeed.NewParser().Parse(bytes.NewReader(data))
	if err != nil {
		if errors.Is(err, gofeed.ErrFeedTypeNotDetected) {
			return nil, ErrNotFeed
		}
		return nil, fmt.Errorf("feeds: %w", err)
	}
	base, _ := url.Parse(feedURL)
	f := &Feed{URL: feedURL, Kind: kindOf(gf.FeedType), Title: clean(gf.Title), Description: clean(gf.Description),
		Entries: make([]Entry, 0, len(gf.Items))}
	if IsYouTube(feedURL) {
		f.Kind = KindYouTube
	}
	f.Site = webURL(base, siteLink(gf, feedURL))
	if base == nil || base.Host == "" {
		base, _ = url.Parse(f.Site)
	}
	if gf.Image != nil {
		f.Image = webURL(base, gf.Image.URL)
	}
	for _, it := range gf.Items {
		f.Entries = append(f.Entries, entry(it, base))
	}
	return f, nil
}

func kindOf(t string) string {
	switch t {
	case KindAtom, KindJSON:
		return t
	}
	return KindRSS
}

// siteLink is the feed's own page: an RSS channel's link, an Atom feed's
// alternate link (gofeed puts it first), never the feed itself.
func siteLink(gf *gofeed.Feed, feedURL string) string {
	cands := append([]string{gf.Link}, gf.Links...)
	for _, l := range cands {
		if l = strings.TrimSpace(l); l != "" && l != feedURL && l != gf.FeedLink {
			return l
		}
	}
	return ""
}

func entry(it *gofeed.Item, base *url.URL) Entry {
	e := Entry{Title: clean(it.Title), Summary: strings.TrimSpace(it.Description), Content: strings.TrimSpace(it.Content)}
	e.URL = webURL(base, it.Link)
	if e.URL == "" {
		for _, l := range it.Links {
			if e.URL = webURL(base, l); e.URL != "" {
				break
			}
		}
	}
	if len(it.Authors) > 0 && it.Authors[0] != nil {
		e.Author = clean(it.Authors[0].Name)
		if e.Author == "" {
			e.Author = clean(it.Authors[0].Email)
		}
	}
	if e.Author == "" && it.DublinCoreExt != nil && len(it.DublinCoreExt.Creator) > 0 {
		e.Author = clean(it.DublinCoreExt.Creator[0])
	}
	if it.PublishedParsed != nil {
		e.Published = it.PublishedParsed.UTC()
	}
	if it.UpdatedParsed != nil {
		e.Updated = it.UpdatedParsed.UTC()
	}
	if e.Published.IsZero() {
		e.Published = e.Updated
	}
	if it.Image != nil {
		e.Image = webURL(base, it.Image.URL)
	}
	for _, enc := range it.Enclosures {
		if enc == nil {
			continue
		}
		u := webURL(base, enc.URL)
		if u == "" {
			continue
		}
		if e.Image == "" && strings.HasPrefix(enc.Type, "image/") {
			e.Image = u
			continue
		}
		if e.Enclosure == nil && !strings.HasPrefix(enc.Type, "image/") {
			m := &Media{URL: u, Type: strings.TrimSpace(enc.Type)}
			fmt.Sscan(enc.Length, &m.Length)
			if m.Length < 0 {
				m.Length = 0
			}
			e.Enclosure = m
		}
	}
	media(it.Extensions, &e, base)
	if id := extValue(it.Extensions, "yt", "videoId"); id != "" {
		e.Key = "yt:" + id
	}
	if e.Key == "" {
		e.Key = strings.TrimSpace(it.GUID)
	}
	if e.Key == "" {
		e.Key = e.URL
	}
	if e.Key == "" {
		// The title and date; the text only when it has neither, as a feed
		// may correct a text later.
		basis := e.Title + "\x00" + e.Published.Format(time.RFC3339)
		if e.Title == "" && e.Published.IsZero() {
			basis += "\x00" + e.Summary
		}
		sum := sha256.Sum256([]byte(basis))
		e.Key = "sha256:" + hex.EncodeToString(sum[:16])
	}
	if e.Title == "" {
		e.Title = untitled(e)
	}
	return e
}

// media takes Media RSS (YouTube, many podcasts): a thumbnail, and the
// description when the entry has no summary.
func media(exts ext.Extensions, e *Entry, base *url.URL) {
	m := exts["media"]
	if m == nil {
		return
	}
	var all []ext.Extension
	for _, g := range m["group"] {
		for _, k := range []string{"thumbnail", "description", "content"} {
			all = append(all, g.Children[k]...)
		}
	}
	for _, k := range []string{"thumbnail", "description", "content"} {
		all = append(all, m[k]...)
	}
	for _, x := range all {
		switch x.Name {
		case "thumbnail":
			if e.Image == "" {
				e.Image = webURL(base, x.Attrs["url"])
			}
		case "content":
			if e.Image == "" && (x.Attrs["medium"] == "image" || strings.HasPrefix(x.Attrs["type"], "image/")) {
				e.Image = webURL(base, x.Attrs["url"])
			}
		case "description":
			if e.Summary == "" {
				e.Summary = strings.TrimSpace(x.Value)
			}
		}
	}
}

func extValue(exts ext.Extensions, ns, name string) string {
	if xs := exts[ns][name]; len(xs) > 0 {
		return strings.TrimSpace(xs[0].Value)
	}
	return ""
}

// untitled is the title of an entry without one: the start of its text, or
// its date.
func untitled(e Entry) string {
	t := clean(stripTags(e.Summary))
	if r := []rune(t); len(r) > 80 {
		t = strings.TrimSpace(string(r[:80])) + "…"
	}
	if t == "" && !e.Published.IsZero() {
		t = e.Published.Format("2006-01-02")
	}
	if t == "" {
		t = "Untitled"
	}
	return t
}

func stripTags(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>' && in:
			in = false
			b.WriteByte(' ')
		case !in:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// webURL is ref made absolute against base, when it is http(s); "" else.
func webURL(base *url.URL, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	if base != nil && !u.IsAbs() {
		u = base.ResolveReference(u)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.String()
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }
