// Package browsersync syncs bookmark items with a browser's bookmarks
// through the Life extension and its native messaging host (decision 0115).
// Merge is the pure three-way merge; Session speaks the extension's
// protocol and writes what Merge decides; Install registers the host with
// the browsers.
package browsersync

import (
	"sort"
	"strings"

	"life/core/bookmarks"
	"life/core/items"
	"life/core/model"
)

// The root folders, by the keys the extension uses.
const (
	RootToolbar = "toolbar"
	RootMenu    = "menu"
	RootOther   = "other"
	RootMobile  = "mobile"
)

var rootNames = map[string]string{
	RootToolbar: bookmarks.RootToolbar, RootMenu: bookmarks.RootMenu,
	RootOther: bookmarks.RootOther, RootMobile: bookmarks.RootMobile,
}

// Node is a browser bookmark: its ID in the browser and its folder path,
// the root's key first ([toolbar Dev Go]).
type Node struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	URL   string   `json:"url"`
	Path  []string `json:"path"`
}

// Life is a bookmark item as the merge sees it.
type Life struct {
	ID       string
	Title    string
	URL      string
	Category string
	Archived bool
}

// Pair is a node and an item paired, with the values each side had when
// they last agreed: the base of the merge.
type Pair struct {
	Node, Item              string
	LTitle, LURL, LCategory string
	BTitle, BURL, BCategory string
}

// CategoryOf is the category of a browser folder path: the root's name and
// the folders, as an import makes it ("Toolbar / Dev").
func CategoryOf(path []string) string {
	if len(path) == 0 {
		return ""
	}
	levels := append([]string{rootNames[path[0]]}, path[1:]...)
	if levels[0] == "" {
		levels[0] = path[0]
	}
	return bookmarks.Category(levels)
}

// PathOf is where a category goes in a browser with these roots: under the
// root it starts with ("Toolbar / Dev" → [toolbar Dev]); a category that
// starts with no root, or with one the browser lacks (Chromium has no
// menu), goes under Other with all its levels; no category is Other itself.
func PathOf(category string, roots []string) []string {
	has := map[string]bool{}
	for _, r := range roots {
		has[r] = true
	}
	other := RootOther
	if !has[other] && len(roots) > 0 {
		other = roots[0]
	}
	var levels []string
	if category != "" {
		levels = strings.Split(category, " / ")
	}
	if len(levels) > 0 {
		for key, name := range rootNames {
			if strings.EqualFold(levels[0], name) && has[key] {
				return append([]string{key}, levels[1:]...)
			}
		}
	}
	return append([]string{other}, levels...)
}

func samePath(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// LifeOpKind is what a merge does to a bookmark item.
type LifeOpKind string

const (
	LifeUpdate    LifeOpKind = "update"    // set title, url, category
	LifeArchive   LifeOpKind = "archive"   // removed in the browser
	LifeUnarchive LifeOpKind = "unarchive" // changed or added again in the browser
	LifeCreate    LifeOpKind = "create"    // new in the browser
)

// LifeOp changes a bookmark item; Title, URL and Category are the values it
// ends with. Pair is the pair to write once it is done (Item filled in by
// the writer for a create); nil when the pair is dropped.
type LifeOp struct {
	Kind     LifeOpKind
	Item     string
	Title    string
	URL      string
	Category string
	Pair     *Pair
}

// BrowserOpKind is what a merge asks the extension to do.
type BrowserOpKind string

const (
	BrowserCreate BrowserOpKind = "create"
	BrowserUpdate BrowserOpKind = "update" // title, url, folder
	BrowserRemove BrowserOpKind = "remove"
)

// BrowserOp is a change for the extension. The pair is written when the
// extension reports it done, with the values the browser ended with; LTitle,
// LURL and LCategory are the item's then.
type BrowserOp struct {
	Kind                    BrowserOpKind `json:"do"`
	Node                    string        `json:"id,omitempty"`
	Title                   string        `json:"title,omitempty"`
	URL                     string        `json:"url,omitempty"`
	Path                    []string      `json:"path,omitempty"`
	Item                    string        `json:"-"`
	LTitle, LURL, LCategory string        `json:"-"`
}

// Plan is what a merge decides: changes on each side, the pairs to write
// now (no browser change is waiting for them) and the nodes whose pairs go.
type Plan struct {
	Life    []LifeOp
	Browser []BrowserOp
	Pairs   []Pair   // written now
	Drop    []string // nodes whose pair is forgotten now
	Skipped int      // browser bookmarks left alone: a URL saved already, or not a bookmark of its own
}

// Removals counts what the plan removes: browser bookmarks and archived
// items. Session holds a sync back when there are too many.
func (p *Plan) Removals() int {
	n := 0
	for _, op := range p.Browser {
		if op.Kind == BrowserRemove {
			n++
		}
	}
	for _, op := range p.Life {
		if op.Kind == LifeArchive {
			n++
		}
	}
	return n
}

// Merge is the three-way merge of a browser's bookmarks with the bookmark
// items (decision 0115). It is pure and deterministic.
//
//   - A pair's fields merge one by one against its base: a side that
//     changed a field gives its value; when both changed it, Life wins.
//   - A bookmark gone on one side is removed on the other (archived in
//     Life) unless the other side changed it since: then it comes back.
//   - A browser bookmark not paired yet pairs with the item that has its
//     URL (items.URLKey), Life's values winning (an item without a category
//     takes the browser's folder); an archived item comes
//     back with the browser's; a URL another bookmark has is left alone;
//     else it becomes a new item.
//   - An item not paired yet becomes a new browser bookmark.
func Merge(life []Life, nodes []Node, pairs []Pair, roots []string) *Plan {
	p := &Plan{}
	lifeByID := map[string]Life{}
	for _, l := range life {
		lifeByID[l.ID] = l
	}
	nodeByID := map[string]Node{}
	for _, n := range nodes {
		nodeByID[n.ID] = n
	}
	paired := map[string]bool{} // items paired after the merge
	pairedNode := map[string]bool{}

	pairs = append([]Pair(nil), pairs...)
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].Node < pairs[j].Node })
	for _, b := range pairs {
		pairedNode[b.Node] = true
		n, inBrowser := nodeByID[b.Node]
		l, inLife := lifeByID[b.Item]
		live := inLife && !l.Archived
		bCat := ""
		if inBrowser {
			bCat = CategoryOf(n.Path)
		}
		switch {
		case !inBrowser && !live:
			p.Drop = append(p.Drop, b.Node)
		case !inBrowser:
			p.Drop = append(p.Drop, b.Node)
			if l.Title == b.LTitle && l.URL == b.LURL && l.Category == b.LCategory {
				p.Life = append(p.Life, LifeOp{Kind: LifeArchive, Item: l.ID, Title: l.Title, URL: l.URL, Category: l.Category})
				paired[l.ID] = true // archived: not created again
			}
			// else changed in Life since: left unpaired, so created again below
		case !live:
			if n.Title == b.BTitle && n.URL == b.BURL && bCat == b.BCategory {
				p.Browser = append(p.Browser, BrowserOp{Kind: BrowserRemove, Node: n.ID, Item: b.Item})
				if inLife {
					paired[l.ID] = true
				}
				continue
			}
			// changed in the browser since: it comes back
			kind, id := LifeCreate, ""
			if inLife {
				kind, id = LifeUnarchive, l.ID
				paired[l.ID] = true
			}
			p.Life = append(p.Life, fromNode(kind, id, n))
		default:
			paired[l.ID] = true
			merged := l
			if n.Title != b.BTitle && l.Title == b.LTitle {
				merged.Title = n.Title
				if merged.Title == "" {
					merged.Title = n.URL
				}
			}
			if n.URL != b.BURL && l.URL == b.LURL {
				merged.URL = n.URL
			}
			if bCat != b.BCategory && l.Category == b.LCategory {
				merged.Category = bCat
			}
			if merged != l {
				p.Life = append(p.Life, LifeOp{Kind: LifeUpdate, Item: l.ID, Title: merged.Title, URL: merged.URL, Category: merged.Category})
			}
			op := BrowserOp{Kind: BrowserUpdate, Node: n.ID, Item: l.ID, LTitle: merged.Title, LURL: merged.URL, LCategory: merged.Category}
			push := false
			if l.Title != b.LTitle && n.Title != l.Title {
				op.Title, push = l.Title, true
			}
			if l.URL != b.LURL && n.URL != l.URL {
				op.URL, push = l.URL, true
			}
			if l.Category != b.LCategory {
				if path := PathOf(l.Category, roots); !samePath(path, n.Path) {
					op.Path, push = path, true
				}
			}
			if push {
				p.Browser = append(p.Browser, op)
			} else {
				p.Pairs = append(p.Pairs, Pair{Node: n.ID, Item: l.ID, LTitle: merged.Title, LURL: merged.URL, LCategory: merged.Category,
					BTitle: n.Title, BURL: n.URL, BCategory: bCat})
			}
		}
	}

	// Items by URL key, for the browser's unpaired bookmarks.
	ids := make([]string, 0, len(life))
	for _, l := range life {
		ids = append(ids, l.ID)
	}
	sort.Strings(ids)
	byKey := map[string][]Life{}
	for _, id := range ids {
		l := lifeByID[id]
		if l.URL != "" {
			k := items.URLKey(l.URL)
			byKey[k] = append(byKey[k], l)
		}
	}
	taken := map[string]bool{} // URL keys a new item got in this merge
	for _, n := range nodes {
		if pairedNode[n.ID] {
			continue
		}
		if n.URL == "" || len(n.URL) > model.MaxURLLength || strings.HasPrefix(n.URL, "place:") {
			p.Skipped++
			continue
		}
		k := items.URLKey(n.URL)
		var match *Life
		for _, l := range byKey[k] {
			if !paired[l.ID] {
				l := l
				match = &l
				break
			}
		}
		switch {
		case match != nil && !match.Archived:
			paired[match.ID] = true
			l := *match
			if l.Category == "" { // no category in Life: the browser's folder gives it one
				l.Category = CategoryOf(n.Path)
				p.Life = append(p.Life, LifeOp{Kind: LifeUpdate, Item: l.ID, Title: l.Title, URL: l.URL, Category: l.Category})
			}
			op := BrowserOp{Kind: BrowserUpdate, Node: n.ID, Item: l.ID, LTitle: l.Title, LURL: l.URL, LCategory: l.Category}
			push := false
			if n.Title != l.Title {
				op.Title, push = l.Title, true
			}
			if path := PathOf(l.Category, roots); !samePath(path, n.Path) {
				op.Path, push = path, true
			}
			if push {
				p.Browser = append(p.Browser, op)
			} else {
				p.Pairs = append(p.Pairs, Pair{Node: n.ID, Item: l.ID, LTitle: l.Title, LURL: l.URL, LCategory: l.Category,
					BTitle: n.Title, BURL: n.URL, BCategory: CategoryOf(n.Path)})
			}
		case match != nil:
			paired[match.ID] = true
			p.Life = append(p.Life, fromNode(LifeUnarchive, match.ID, n))
		case len(byKey[k]) > 0 || taken[k]:
			p.Skipped++ // a URL another bookmark has: the browser's second copy
		default:
			taken[k] = true
			p.Life = append(p.Life, fromNode(LifeCreate, "", n))
		}
	}

	for _, id := range ids {
		l := lifeByID[id]
		if paired[l.ID] || l.Archived || l.URL == "" {
			continue
		}
		p.Browser = append(p.Browser, BrowserOp{Kind: BrowserCreate, Item: l.ID, Title: l.Title, URL: l.URL,
			Path: PathOf(l.Category, roots), LTitle: l.Title, LURL: l.URL, LCategory: l.Category})
	}
	return p
}

// fromNode is the item change that takes a browser bookmark as it is.
func fromNode(kind LifeOpKind, item string, n Node) LifeOp {
	title := strings.Join(strings.Fields(n.Title), " ")
	if title == "" {
		title = n.URL
	}
	cat := CategoryOf(n.Path)
	return LifeOp{Kind: kind, Item: item, Title: title, URL: n.URL, Category: cat,
		Pair: &Pair{Node: n.ID, Item: item, LTitle: title, LURL: n.URL, LCategory: cat, BTitle: n.Title, BURL: n.URL, BCategory: cat}}
}
