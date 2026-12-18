package bookmarks

// The library's chores (decision 0119): which bookmarks are still to sort,
// which are saved twice, where a bookmark probably belongs and which tags
// it probably wants, and what merging two copies makes. All pure and
// deterministic: the same bookmarks give the same answers on every device.

import (
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode"

	"life/core/items"
	"life/core/model"
)

// Saved is what the library needs to know of a bookmark.
type Saved struct {
	ID       string
	Title    string
	URL      string
	Category string
	Tags     []string
	Created  time.Time
}

// Unsorted reports whether a bookmark in category is still to be sorted:
// it has no category, or it sits directly in Other or Mobile, the browsers'
// catch-all folders (Firefox's unfiled bookmarks, what phones add). A
// folder below them counts as sorted, as does anything on the toolbar or in
// the menu.
func Unsorted(category string) bool {
	c := strings.TrimSpace(category)
	return c == "" || strings.EqualFold(c, RootOther) || strings.EqualFold(c, RootMobile)
}

// Host is a web URL's host as people say it: lower case, without "www."
// and the port; "" for other URLs.
func Host(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// Duplicates groups the bookmarks saved more than once, by items.URLKey:
// each group's IDs oldest first (then by ID), the groups by their first
// ID. A bookmark without a URL is never a duplicate.
func Duplicates(bms []Saved) [][]string {
	by := map[string][]Saved{}
	for _, b := range bms {
		if k := items.URLKey(b.URL); k != "" {
			by[k] = append(by[k], b)
		}
	}
	var out [][]string
	for _, g := range by {
		if len(g) < 2 {
			continue
		}
		sort.Slice(g, func(i, j int) bool {
			if !g[i].Created.Equal(g[j].Created) {
				return g[i].Created.Before(g[j].Created)
			}
			return g[i].ID < g[j].ID
		})
		ids := make([]string, len(g))
		for i, b := range g {
			ids[i] = b.ID
		}
		out = append(out, ids)
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// Weights of what makes a folder a good suggestion: a bookmark of the same
// site in it counts far more than a word the titles share.
const (
	hostWeight = 10
	wordWeight = 1
)

// Index knows where the sorted bookmarks are: by site and by the words of
// their titles. Built once for a triage session; asking it is cheap.
type Index struct {
	hosts map[string]map[string]int // host -> category -> bookmarks
	words map[string]map[string]int // title word -> category -> bookmarks
	tags  map[string]map[string]int // host -> tag -> bookmarks
	paths map[string]string         // category (lower case) -> as written
}

// NewIndex indexes the sorted bookmarks of corpus; unsorted ones (Unsorted)
// teach nothing about folders but their tags still count.
func NewIndex(corpus []Saved) *Index {
	x := &Index{hosts: map[string]map[string]int{}, words: map[string]map[string]int{}, tags: map[string]map[string]int{}, paths: map[string]string{}}
	add := func(m map[string]map[string]int, k, v string) {
		if m[k] == nil {
			m[k] = map[string]int{}
		}
		m[k][v]++
	}
	for _, b := range corpus {
		h := Host(b.URL)
		if h != "" {
			for _, t := range b.Tags {
				add(x.tags, h, t)
			}
		}
		if Unsorted(b.Category) {
			continue
		}
		c := strings.ToLower(b.Category)
		if _, ok := x.paths[c]; !ok {
			x.paths[c] = b.Category
		}
		if h != "" {
			add(x.hosts, h, c)
		}
		for _, w := range titleWords(b.Title) {
			add(x.words, w, c)
		}
	}
	return x
}

// Folders suggests at most n folders for b, best first: those holding
// bookmarks of its site, then those whose titles share its words. Ties go
// to the folder with more such bookmarks, then by path.
func (x *Index) Folders(b Saved, n int) []string {
	score := map[string]int{}
	for c, k := range x.hosts[Host(b.URL)] {
		score[c] += k * hostWeight
	}
	for _, w := range titleWords(b.Title) {
		for c, k := range x.words[w] {
			score[c] += k * wordWeight
		}
	}
	own := strings.ToLower(b.Category)
	delete(score, own)
	keys := make([]string, 0, len(score))
	for c := range score {
		keys = append(keys, c)
	}
	sort.Slice(keys, func(i, j int) bool {
		if score[keys[i]] != score[keys[j]] {
			return score[keys[i]] > score[keys[j]]
		}
		return keys[i] < keys[j]
	})
	if len(keys) > n {
		keys = keys[:n]
	}
	out := make([]string, len(keys))
	for i, c := range keys {
		out[i] = x.paths[c]
	}
	return out
}

// Tags suggests at most n tags for b that it does not have: the tags other
// bookmarks of its site carry, most used first, then by name.
func (x *Index) Tags(b Saved, n int) []string {
	has := map[string]bool{}
	for _, t := range b.Tags {
		has[t] = true
	}
	counts := x.tags[Host(b.URL)]
	var keys []string
	for t := range counts {
		if !has[t] {
			keys = append(keys, t)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	if len(keys) > n {
		keys = keys[:n]
	}
	return keys
}

// SimilarMax is the most bookmarks Similar offers to file with one: a
// handful to look over, not the queue (batch triage groups the rest).
const SimilarMax = 8

// Similar returns the IDs of the bookmarks of queue other than b that can
// be filed with it, at most SimilarMax: those of the same site first, then
// those whose best folder is b's. Queue order is kept within each.
func (x *Index) Similar(b Saved, queue []Saved) []string {
	host := Host(b.URL)
	var best string
	if f := x.Folders(b, 1); len(f) > 0 {
		best = f[0]
	}
	var site, folder []string
	for _, q := range queue {
		if q.ID == b.ID || len(site) >= SimilarMax {
			continue
		}
		if host != "" && Host(q.URL) == host {
			site = append(site, q.ID)
			continue
		}
		if best != "" && len(site)+len(folder) < SimilarMax {
			if f := x.Folders(q, 1); len(f) > 0 && f[0] == best {
				folder = append(folder, q.ID)
			}
		}
	}
	out := append(site, folder...)
	if len(out) > SimilarMax {
		out = out[:SimilarMax]
	}
	return out
}

// stopWords are left out of the title words: they say nothing of a topic.
var stopWords = map[string]bool{
	"about": true, "after": true, "also": true, "from": true, "have": true, "here": true, "home": true,
	"into": true, "more": true, "page": true, "that": true, "their": true, "there": true, "this": true,
	"what": true, "when": true, "where": true, "which": true, "with": true, "your": true, "yours": true,
	"best": true, "free": true, "online": true, "official": true, "site": true, "welcome": true,
	"dans": true, "pour": true, "avec": true, "sans": true, "votre": true, "vous": true, "nous": true,
}

// titleWords are a title's words of four letters or more, lower case,
// each once, without the stop words.
func titleWords(title string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(w)) < 4 || stopWords[w] || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

// readRank orders read states from none to read: a merge keeps the one
// furthest along.
var readRank = map[model.ReadStatus]int{"": 0, model.ReadUnread: 1, model.ReadReading: 2, model.ReadRead: 3}

// MergeSeparator goes between the notes of merged bookmarks.
const MergeSeparator = "\n\n---\n\n"

// Merge is keep with what others add (decision 0119): their tags and links,
// their notes below keep's (each once, in order), the read state furthest
// along, and their category and origin when keep has none. Creation time is
// read-only: keep the oldest copy (Duplicates lists it first) to keep the
// earliest date. keep is not changed; the others are for the caller to
// delete.
func Merge(keep *model.Item, others []*model.Item) *model.Item {
	out := *keep
	out.Tags = append([]string(nil), keep.Tags...)
	out.Links = append([]model.Ref(nil), keep.Links...)
	m := model.BookmarkMeta{}
	if km, ok := keep.Meta.(*model.BookmarkMeta); ok && km != nil {
		m = *km
	}
	bodies := []string{strings.TrimSpace(keep.Body)}
	seenBody := map[string]bool{bodies[0]: true}
	seenLink := map[model.Ref]bool{}
	for _, l := range out.Links {
		seenLink[l] = true
	}
	for _, o := range others {
		out.Tags = append(out.Tags, o.Tags...)
		for _, l := range o.Links {
			if !seenLink[l] && l.ItemID != keep.ID {
				seenLink[l] = true
				out.Links = append(out.Links, l)
			}
		}
		if b := strings.TrimSpace(o.Body); b != "" && !seenBody[b] {
			seenBody[b] = true
			bodies = append(bodies, b)
		}
		om, ok := o.Meta.(*model.BookmarkMeta)
		if !ok || om == nil {
			continue
		}
		if readRank[om.ReadStatus] > readRank[m.ReadStatus] {
			m.ReadStatus = om.ReadStatus
		}
		if m.Category == "" {
			m.Category = om.Category
		}
		if m.AddedVia == "" {
			m.AddedVia = om.AddedVia
		}
	}
	var parts []string
	for _, b := range bodies {
		if b != "" {
			parts = append(parts, b)
		}
	}
	out.Body = strings.Join(parts, MergeSeparator)
	out.Tags = model.NormalizeTags(out.Tags)
	if out.Tags == nil {
		out.Tags = []string{}
	}
	if out.Links == nil {
		out.Links = []model.Ref{}
	}
	out.Meta = &m
	return &out
}
