package site

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"life/core/render"
)

// The feed of the whole site (layout domains). Every section is a Hugo
// site of its own, so the home site cannot see the other sections' pages
// to list them in its "Everything" RSS feed. The build writes them for it
// to sections/home/data/feed.yaml, one entry per published item, newest
// first; themes such as lunar read it as hugo.Data.feed and keep the
// services.rss.limit most recent. It is a generated file: every build
// replaces it.

// FeedDataPath is where the feed goes, from the home section's site.
const FeedDataPath = "data/feed.yaml"

// feedEntry is one item of the feed, as lunar reads it.
type feedEntry struct {
	Title    string   `yaml:"title"`
	URL      string   `yaml:"url"`
	Date     string   `yaml:"date"`    // published, RFC 3339
	Updated  string   `yaml:"updated"` // last change, RFC 3339
	Section  string   `yaml:"section"` // the item's type: note, article, gallery, …
	Summary  string   `yaml:"summary"`
	Image    string   `yaml:"image,omitempty"`
	Tags     []string `yaml:"tags"`
	Announce bool     `yaml:"announce"`

	at time.Time // Date, for sorting
}

// feedSummaryLen is the longest summary taken from a body, in characters,
// as lunar cuts one (item/summary.html).
const feedSummaryLen = 220

// feedImages are the pictures that can be a cover, as lunar matches them.
var feedImages = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true}

// feedItem is the feed entry of page p, rendered with frontmatter f and
// bundle files fs; false when the page is not an item (a section's own
// page) or its site has no address to link to.
func feedItem(p Page, f front, fs []File, base string, r *render.Renderer) (feedEntry, bool) {
	typ, _ := f.Params["life_type"].(string)
	if p.Index || typ == "" || base == "" {
		return feedEntry{}, false
	}
	at, ok := feedTime(f.Date)
	if !ok {
		return feedEntry{}, false
	}
	page := strings.TrimSuffix(base, "/") + p.URL()
	e := feedEntry{
		Title:   f.Title,
		URL:     page,
		Date:    at.Format(time.RFC3339),
		Section: typ,
		Summary: f.Description,
		Tags:    f.Tags,
		at:      at,
	}
	if e.Tags == nil {
		e.Tags = []string{}
	}
	if u, ok := feedTime(f.Lastmod); ok {
		e.Updated = u.Format(time.RFC3339)
	}
	e.Announce, _ = f.Params[AnnounceKey].(bool)
	if e.Summary == "" {
		e.Summary = firstParagraph(p.Item.Body, r)
	}
	if name := feedCover(f.Params[CoverKey], fs); name != "" {
		e.Image = page + escapePath(name)
	}
	return e, true
}

// feedTime reads a frontmatter date: RFC 3339, or a day (a website item's
// publish date), which Hugo takes as midnight UTC.
func feedTime(s string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// feedCover is the bundle name of a page's cover: params.cover names it,
// or is true for the first picture of the bundle, as Hugo orders them.
// "" when the page has none.
func feedCover(cover any, fs []File) string {
	var names []string
	for _, f := range fs {
		if f.Sheet == nil && f.Doc == nil {
			names = append(names, f.Name)
		}
	}
	switch c := cover.(type) {
	case string:
		if slices.Contains(names, c) {
			return c
		}
	case bool:
		if !c {
			return ""
		}
		slices.Sort(names)
		for _, n := range names {
			if feedImages[strings.ToLower(path.Ext(n))] {
				return n
			}
		}
	}
	return ""
}

// escapePath escapes each segment of a bundle path for a URL.
func escapePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

var paragraph = regexp.MustCompile(`(?s)<p>.*?</p>`)

// firstParagraph is the text of the first paragraph of a body with words
// in it, at most feedSummaryLen characters: a summary for an item without
// a description, as lunar makes one.
func firstParagraph(body string, r *render.Renderer) string {
	html, err := r.HTML(body, render.Options{})
	if err != nil {
		return ""
	}
	for _, p := range paragraph.FindAllString(html, -1) {
		if s := strings.Join(strings.Fields(render.FeedWords(p)), " "); s != "" {
			return truncateWords(s, feedSummaryLen)
		}
	}
	return ""
}

// truncateWords cuts s to at most n characters at a word's end, with an
// ellipsis.
func truncateWords(s string, n int) string {
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	cut := string(rs[:n])
	if i := strings.LastIndex(cut, " "); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:") + "…"
}

// feedYAML is the feed file: the entries newest first (by URL on the same
// date, so a build with nothing new writes the same bytes).
func feedYAML(es []feedEntry) ([]byte, error) {
	slices.SortFunc(es, func(a, b feedEntry) int {
		if c := b.at.Compare(a.at); c != 0 {
			return c
		}
		return strings.Compare(a.URL, b.URL)
	})
	if es == nil {
		es = []feedEntry{}
	}
	b, err := yaml.Marshal(es)
	if err != nil {
		return nil, err
	}
	head := "# Written by life site build: every published item of the site, newest first,\n" +
		"# for the home site's feed. Rewritten by every build: do not edit.\n"
	return append([]byte(head), b...), nil
}
