package browsersync

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

var ffRoots = []string{RootToolbar, RootMenu, RootOther, RootMobile}
var crRoots = []string{RootToolbar, RootOther, RootMobile}

func TestCategoryOfAndPathOf(t *testing.T) {
	for _, c := range []struct {
		path []string
		cat  string
	}{
		{[]string{"toolbar"}, "Toolbar"},
		{[]string{"toolbar", "Dev", "Go"}, "Toolbar / Dev / Go"},
		{[]string{"other", "A/B"}, "Other / A-B"},
		{[]string{"menu"}, "Menu"},
		{nil, ""},
	} {
		if got := CategoryOf(c.path); got != c.cat {
			t.Errorf("CategoryOf(%v) = %q, want %q", c.path, got, c.cat)
		}
	}
	for _, c := range []struct {
		cat   string
		roots []string
		path  []string
	}{
		{"Toolbar / Dev", ffRoots, []string{"toolbar", "Dev"}},
		{"toolbar / dev", ffRoots, []string{"toolbar", "dev"}},
		{"Dev / Go", ffRoots, []string{"other", "Dev", "Go"}},
		{"", ffRoots, []string{"other"}},
		{"Menu / News", ffRoots, []string{"menu", "News"}},
		{"Menu / News", crRoots, []string{"other", "Menu", "News"}}, // Chromium has no menu
		{"Mobile", crRoots, []string{"mobile"}},
		{"Dev", []string{RootToolbar}, []string{"toolbar", "Dev"}}, // no Other: the first root
	} {
		if got := PathOf(c.cat, c.roots); !reflect.DeepEqual(got, c.path) {
			t.Errorf("PathOf(%q, %v) = %v, want %v", c.cat, c.roots, got, c.path)
		}
	}
}

// render writes a plan as lines a test can compare.
func render(p *Plan) []string {
	var out []string
	for _, op := range p.Life {
		s := fmt.Sprintf("life %s %s %q %s %q", op.Kind, op.Item, op.Title, op.URL, op.Category)
		if op.Pair != nil {
			s += " +pair " + op.Pair.Node
		}
		out = append(out, s)
	}
	for _, op := range p.Browser {
		s := fmt.Sprintf("browser %s", op.Kind)
		if op.Node != "" {
			s += " " + op.Node
		}
		if op.Item != "" {
			s += " (" + op.Item + ")"
		}
		if op.Title != "" {
			s += fmt.Sprintf(" title=%q", op.Title)
		}
		if op.URL != "" {
			s += " url=" + op.URL
		}
		if op.Path != nil {
			s += " path=" + strings.Join(op.Path, "/")
		}
		out = append(out, s)
	}
	for _, pr := range p.Pairs {
		out = append(out, fmt.Sprintf("pair %s %s %q %q", pr.Node, pr.Item, pr.LCategory, pr.BCategory))
	}
	for _, n := range p.Drop {
		out = append(out, "drop "+n)
	}
	if p.Skipped > 0 {
		out = append(out, fmt.Sprintf("skipped %d", p.Skipped))
	}
	return out
}

// base pairs node n with item i at the values both have in the test's
// usual starting point: title Go, url https://go.dev/, Toolbar / Dev.
func base(n, i string) Pair {
	return Pair{Node: n, Item: i, LTitle: "Go", LURL: "https://go.dev/", LCategory: "Toolbar / Dev",
		BTitle: "Go", BURL: "https://go.dev/", BCategory: "Toolbar / Dev"}
}

func goItem(id string) Life {
	return Life{ID: id, Title: "Go", URL: "https://go.dev/", Category: "Toolbar / Dev"}
}

func goNode(id string) Node {
	return Node{ID: id, Title: "Go", URL: "https://go.dev/", Path: []string{"toolbar", "Dev"}}
}

func TestMerge(t *testing.T) {
	type tc struct {
		name  string
		life  []Life
		nodes []Node
		pairs []Pair
		roots []string
		want  []string
	}
	with := func(l Life, f func(*Life)) Life { f(&l); return l }
	node := func(n Node, f func(*Node)) Node { f(&n); return n }
	cases := []tc{
		{name: "nothing on either side"},
		{
			name:  "unchanged pair is written again",
			life:  []Life{goItem("i1")},
			nodes: []Node{goNode("n1")},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{`pair n1 i1 "Toolbar / Dev" "Toolbar / Dev"`},
		},
		{
			name:  "title changed in the browser",
			life:  []Life{goItem("i1")},
			nodes: []Node{node(goNode("n1"), func(n *Node) { n.Title = "The Go language" })},
			pairs: []Pair{base("n1", "i1")},
			want: []string{`life update i1 "The Go language" https://go.dev/ "Toolbar / Dev"`,
				`pair n1 i1 "Toolbar / Dev" "Toolbar / Dev"`},
		},
		{
			name:  "title emptied in the browser: the URL",
			life:  []Life{goItem("i1")},
			nodes: []Node{node(goNode("n1"), func(n *Node) { n.Title = "" })},
			pairs: []Pair{base("n1", "i1")},
			want: []string{`life update i1 "https://go.dev/" https://go.dev/ "Toolbar / Dev"`,
				`pair n1 i1 "Toolbar / Dev" "Toolbar / Dev"`},
		},
		{
			name:  "moved in the browser",
			life:  []Life{goItem("i1")},
			nodes: []Node{node(goNode("n1"), func(n *Node) { n.Path = []string{"other", "Lang"} })},
			pairs: []Pair{base("n1", "i1")},
			want: []string{`life update i1 "Go" https://go.dev/ "Other / Lang"`,
				`pair n1 i1 "Other / Lang" "Other / Lang"`},
		},
		{
			name:  "url changed in the browser",
			life:  []Life{goItem("i1")},
			nodes: []Node{node(goNode("n1"), func(n *Node) { n.URL = "https://go.dev/doc/" })},
			pairs: []Pair{base("n1", "i1")},
			want: []string{`life update i1 "Go" https://go.dev/doc/ "Toolbar / Dev"`,
				`pair n1 i1 "Toolbar / Dev" "Toolbar / Dev"`},
		},
		{
			name:  "title changed in Life",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Title = "Go home" })},
			nodes: []Node{goNode("n1")},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{`browser update n1 (i1) title="Go home"`},
		},
		{
			name:  "category changed in Life",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Category = "Toolbar / Lang / Go" })},
			nodes: []Node{goNode("n1")},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{`browser update n1 (i1) path=toolbar/Lang/Go`},
		},
		{
			name:  "category changed in Life to where the bookmark is: no move",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Category = "toolbar / Dev" })},
			nodes: []Node{goNode("n1")},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{`pair n1 i1 "toolbar / Dev" "Toolbar / Dev"`},
		},
		{
			name:  "both changed the title: Life wins",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Title = "Life's" })},
			nodes: []Node{node(goNode("n1"), func(n *Node) { n.Title = "Browser's" })},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{`browser update n1 (i1) title="Life's"`},
		},
		{
			name:  "both changed the title alike",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Title = "Same" })},
			nodes: []Node{node(goNode("n1"), func(n *Node) { n.Title = "Same" })},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{`pair n1 i1 "Toolbar / Dev" "Toolbar / Dev"`},
		},
		{
			name:  "different fields on each side",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Category = "Toolbar / Lang" })},
			nodes: []Node{node(goNode("n1"), func(n *Node) { n.Title = "Go!" })},
			pairs: []Pair{base("n1", "i1")},
			want: []string{`life update i1 "Go!" https://go.dev/ "Toolbar / Lang"`,
				`browser update n1 (i1) path=toolbar/Lang`},
		},
		{
			name:  "removed in the browser: archived",
			life:  []Life{goItem("i1")},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{`life archive i1 "Go" https://go.dev/ "Toolbar / Dev"`, "drop n1"},
		},
		{
			name:  "removed in the browser, changed in Life: made again",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Title = "Go docs" })},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{`browser create (i1) title="Go docs" url=https://go.dev/ path=toolbar/Dev`, "drop n1"},
		},
		{
			name:  "archived in Life: removed from the browser",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Archived = true })},
			nodes: []Node{goNode("n1")},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{"browser remove n1 (i1)"},
		},
		{
			name:  "deleted in Life: removed from the browser",
			nodes: []Node{goNode("n1")},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{"browser remove n1 (i1)"},
		},
		{
			name:  "archived in Life, changed in the browser: back",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Archived = true })},
			nodes: []Node{node(goNode("n1"), func(n *Node) { n.Title = "Go again" })},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{`life unarchive i1 "Go again" https://go.dev/ "Toolbar / Dev" +pair n1`},
		},
		{
			name:  "deleted in Life, changed in the browser: a new item",
			nodes: []Node{node(goNode("n1"), func(n *Node) { n.Path = []string{"toolbar"} })},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{`life create  "Go" https://go.dev/ "Toolbar" +pair n1`},
		},
		{
			name:  "gone on both sides",
			pairs: []Pair{base("n1", "i1")},
			want:  []string{"drop n1"},
		},
		{
			name:  "gone in the browser, archived in Life",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Archived = true })},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{"drop n1"},
		},
		{
			name:  "first sync: the same URL pairs (another form of it too)",
			life:  []Life{goItem("i1")},
			nodes: []Node{node(goNode("n1"), func(n *Node) { n.URL = "http://www.go.dev" })},
			want:  []string{`pair n1 i1 "Toolbar / Dev" "Toolbar / Dev"`},
		},
		{
			name:  "first sync: Life's title and folder win",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Title = "Go home"; l.Category = "Dev" })},
			nodes: []Node{goNode("n1")},
			want:  []string{`browser update n1 (i1) title="Go home" path=other/Dev`},
		},
		{
			name:  "first sync: Life's category without a root is where the bookmark is",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Category = "Dev" })},
			nodes: []Node{node(goNode("n1"), func(n *Node) { n.Path = []string{"other", "Dev"} })},
			want:  []string{`pair n1 i1 "Dev" "Other / Dev"`},
		},
		{
			name:  "first sync: an item without a category takes the browser's folder",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Category = "" })},
			nodes: []Node{goNode("n1")},
			want: []string{`life update i1 "Go" https://go.dev/ "Toolbar / Dev"`,
				`pair n1 i1 "Toolbar / Dev" "Toolbar / Dev"`},
		},
		{
			name:  "first sync: new on each side",
			life:  []Life{{ID: "i2", Title: "SQLite", URL: "https://sqlite.org/", Category: ""}},
			nodes: []Node{goNode("n1")},
			roots: crRoots,
			want: []string{`life create  "Go" https://go.dev/ "Toolbar / Dev" +pair n1`,
				`browser create (i2) title="SQLite" url=https://sqlite.org/ path=other`},
		},
		{
			name: "the browser's second copy of a URL is left alone",
			life: []Life{goItem("i1")},
			nodes: []Node{goNode("n1"), node(goNode("n2"), func(n *Node) { n.Path = []string{"other"} }),
				{ID: "n3", Title: "x", URL: "https://x.org/", Path: []string{"other"}},
				{ID: "n4", Title: "x again", URL: "https://x.org", Path: []string{"other"}}},
			pairs: []Pair{base("n1", "i1")},
			want: []string{`life create  "x" https://x.org/ "Other" +pair n3`,
				`pair n1 i1 "Toolbar / Dev" "Toolbar / Dev"`, "skipped 2"},
		},
		{
			name:  "added again in the browser after archiving: back with the browser's values",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Archived = true })},
			nodes: []Node{node(goNode("n9"), func(n *Node) { n.Path = []string{"menu"} })},
			want:  []string{`life unarchive i1 "Go" https://go.dev/ "Menu" +pair n9`},
		},
		{
			name: "not bookmarks of their own",
			nodes: []Node{{ID: "n1", Title: "Recent", URL: "place:sort=8", Path: []string{"menu"}},
				{ID: "n2", Title: "empty", Path: []string{"menu"}}},
			want: []string{"skipped 2"},
		},
		{
			name: "archived items and items without a URL are not sent",
			life: []Life{with(goItem("i1"), func(l *Life) { l.Archived = true }), {ID: "i2", Title: "none"}},
		},
		{
			name:  "removed in the browser, its URL now on another node: that node pairs",
			life:  []Life{with(goItem("i1"), func(l *Life) { l.Title = "Go docs" })},
			nodes: []Node{node(goNode("n2"), func(n *Node) { n.Path = []string{"toolbar"} })},
			pairs: []Pair{base("n1", "i1")},
			want:  []string{`browser update n2 (i1) title="Go docs" path=toolbar/Dev`, "drop n1"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			roots := c.roots
			if roots == nil {
				roots = ffRoots
			}
			got := render(Merge(c.life, c.nodes, c.pairs, roots))
			if !reflect.DeepEqual(got, c.want) && !(len(got) == 0 && len(c.want) == 0) {
				t.Errorf("got\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(c.want, "\n  "))
			}
		})
	}
}

func TestMergeIsDeterministic(t *testing.T) {
	life := []Life{goItem("i3"), {ID: "i1", Title: "a", URL: "https://a.org/"}, {ID: "i2", Title: "b", URL: "https://b.org/"}}
	pairs := []Pair{base("n3", "i3"), base("n1", "x")}
	first := render(Merge(life, nil, pairs, ffRoots))
	for i := 0; i < 20; i++ {
		life[0], life[1], life[2] = life[1], life[2], life[0]
		pairs[0], pairs[1] = pairs[1], pairs[0]
		if got := render(Merge(life, nil, pairs, ffRoots)); !reflect.DeepEqual(got, first) {
			t.Fatalf("run %d: %v, first %v", i, got, first)
		}
	}
}

func TestRemovals(t *testing.T) {
	p := Merge([]Life{goItem("i1")}, []Node{{ID: "n2", Title: "x", URL: "https://x.org/", Path: []string{"other"}}},
		[]Pair{base("n1", "i1"), {Node: "n2", Item: "gone", BTitle: "x", BURL: "https://x.org/", BCategory: "Other"}}, ffRoots)
	if p.Removals() != 2 {
		t.Errorf("removals %d: %v", p.Removals(), render(p))
	}
}
