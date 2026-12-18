package bookmarks

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"life/core/model"
)

func TestUnsorted(t *testing.T) {
	cases := []struct {
		category string
		want     bool
	}{
		{"", true},
		{"  ", true},
		{"Other", true},
		{"other", true},
		{"Mobile", true},
		{"Other / Reading", false},
		{"Mobile / News", false},
		{"Toolbar", false},
		{"Toolbar / AI", false},
		{"Menu", false},
		{"Otherwise", false},
	}
	for _, c := range cases {
		if got := Unsorted(c.category); got != c.want {
			t.Errorf("Unsorted(%q) = %v, want %v", c.category, got, c.want)
		}
	}
}

func TestHost(t *testing.T) {
	cases := map[string]string{
		"https://www.Example.org/a":   "example.org",
		"http://example.org:8080/":    "example.org",
		"https://docs.example.org":    "docs.example.org",
		" https://example.org ":       "example.org",
		"javascript:alert(1)":         "",
		"file:///home/me/x.html":      "",
		"example.org":                 "",
		"https://":                    "",
		"https://wwwexample.org/path": "wwwexample.org",
	}
	for in, want := range cases {
		if got := Host(in); got != want {
			t.Errorf("Host(%q) = %q, want %q", in, got, want)
		}
	}
}

func day(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }

func TestDuplicates(t *testing.T) {
	cases := []struct {
		name string
		in   []Saved
		want [][]string
	}{
		{"none", []Saved{{ID: "A", URL: "https://a.org/"}, {ID: "B", URL: "https://b.org/"}}, nil},
		{"same key, oldest first", []Saved{
			{ID: "C", URL: "https://www.a.org/x/", Created: day(3)},
			{ID: "A", URL: "http://a.org/x?utm_source=feed", Created: day(1)},
			{ID: "B", URL: "https://a.org/y", Created: day(2)},
		}, [][]string{{"A", "C"}}},
		{"same time: by ID", []Saved{
			{ID: "Z", URL: "https://a.org/", Created: day(1)},
			{ID: "Y", URL: "https://a.org", Created: day(1)},
		}, [][]string{{"Y", "Z"}}},
		{"groups by first ID; three in one", []Saved{
			{ID: "M", URL: "https://m.org/", Created: day(1)},
			{ID: "D", URL: "https://d.org/", Created: day(1)},
			{ID: "N", URL: "https://m.org", Created: day(2)},
			{ID: "E", URL: "https://d.org", Created: day(2)},
			{ID: "F", URL: "https://www.d.org/", Created: day(3)},
		}, [][]string{{"D", "E", "F"}, {"M", "N"}}},
		{"no URL is never a duplicate", []Saved{{ID: "A"}, {ID: "B"}}, nil},
		{"other schemes compared as written", []Saved{
			{ID: "A", URL: "javascript:void(0)"}, {ID: "B", URL: "javascript:void(0)"}, {ID: "C", URL: "javascript:void(1)"},
		}, [][]string{{"A", "B"}}},
	}
	for _, c := range cases {
		if got := Duplicates(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestTitleWords(t *testing.T) {
	cases := map[string][]string{
		"Hugging Face – The AI community building the future": {"hugging", "face", "community", "building", "future"},
		"Go, go, GO! The Go Blog":                             {"blog"},
		"Welcome to your official home page":                  nil,
		"Ollama 3.1 release notes":                            {"ollama", "release", "notes"},
		"Écrire des tests en Go":                              {"écrire", "tests"},
	}
	for in, want := range cases {
		if got := titleWords(in); !reflect.DeepEqual(got, want) {
			t.Errorf("titleWords(%q) = %q, want %q", in, got, want)
		}
	}
}

var corpus = []Saved{
	{ID: "1", Title: "Hugging Face Hub docs", URL: "https://huggingface.co/docs", Category: "Toolbar / AI / Research", Tags: []string{"ai", "models"}},
	{ID: "2", Title: "Models", URL: "https://huggingface.co/models", Category: "Toolbar / AI / Research", Tags: []string{"ai"}},
	{ID: "3", Title: "Spaces", URL: "https://huggingface.co/spaces", Category: "Toolbar / AI / Code", Tags: []string{"ai", "datasets"}},
	{ID: "4", Title: "Ollama models library", URL: "https://ollama.com/library", Category: "Toolbar / AI / Code"},
	{ID: "5", Title: "Llama models compared", URL: "https://blog.example.org/llama", Category: "Toolbar / Dev / Tools"},
	{ID: "6", Title: "Unsorted thing about models", URL: "https://huggingface.co/x", Category: "Other", Tags: []string{"selfhost"}},
	{ID: "7", Title: "Dev tools", URL: "https://tools.dev/", Category: "toolbar / dev / tools"},
}

func TestIndexFolders(t *testing.T) {
	x := NewIndex(corpus)
	cases := []struct {
		name string
		b    Saved
		n    int
		want []string
	}{
		{"same site first, then words", Saved{ID: "q", Title: "Hugging Face – The AI community", URL: "https://huggingface.co/"}, 3,
			[]string{"Toolbar / AI / Research", "Toolbar / AI / Code"}},
		{"words only", Saved{ID: "q", Title: "Best open models", URL: "https://new.example/"}, 3,
			// "models" is in titles 2 (Research), 4 (Code), 5 (Tools); ties by path, lower case.
			[]string{"Toolbar / AI / Code", "Toolbar / AI / Research", "Toolbar / Dev / Tools"}},
		{"n caps", Saved{ID: "q", Title: "Best open models", URL: "https://new.example/"}, 1, []string{"Toolbar / AI / Code"}},
		{"own folder left out", Saved{ID: "q", Title: "x", URL: "https://huggingface.co/", Category: "Toolbar / AI / Research"}, 3,
			[]string{"Toolbar / AI / Code"}},
		{"nothing known", Saved{ID: "q", Title: "zzz", URL: "https://nowhere.example/"}, 3, []string{}},
		{"case-insensitive folders merge; first spelling kept", Saved{ID: "q", Title: "x", URL: "https://tools.dev/a"}, 3,
			[]string{"Toolbar / Dev / Tools"}},
	}
	for _, c := range cases {
		if got := x.Folders(c.b, c.n); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestIndexTags(t *testing.T) {
	x := NewIndex(corpus)
	cases := []struct {
		name string
		b    Saved
		want []string
	}{
		{"most used first, then by name; unsorted ones count", Saved{URL: "https://huggingface.co/new"}, []string{"ai", "datasets", "models"}},
		{"has already", Saved{URL: "https://huggingface.co/new", Tags: []string{"ai"}}, []string{"datasets", "models", "selfhost"}},
		{"unknown site", Saved{URL: "https://nowhere.example/"}, nil},
	}
	for _, c := range cases {
		if got := x.Tags(c.b, 3); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestIndexSimilar(t *testing.T) {
	x := NewIndex(corpus)
	queue := []Saved{
		{ID: "a", Title: "Hugging Face", URL: "https://huggingface.co/"},
		{ID: "b", Title: "Datasets", URL: "https://huggingface.co/datasets"},
		{ID: "c", Title: "Hub docs mirror", URL: "https://mirror.example/hub"}, // words "docs" -> Research
		{ID: "d", Title: "Cooking", URL: "https://food.example/"},
		{ID: "e", Title: "Ollama", URL: "https://ollama.com/"}, // best: Code
	}
	if got, want := x.Similar(queue[0], queue), []string{"b", "c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("similar to a: %q, want %q", got, want)
	}
	if got := x.Similar(queue[3], queue); got != nil {
		t.Errorf("similar to d: %q, want none", got)
	}
	// A long queue: at most SimilarMax, the same site before the same folder.
	long := []Saved{queue[0], queue[2]}
	for i := range SimilarMax + 3 {
		long = append(long, Saved{ID: fmt.Sprintf("s%d", i), Title: "Page", URL: fmt.Sprintf("https://huggingface.co/p%d", i)})
	}
	got := x.Similar(long[0], long)
	if len(got) != SimilarMax || got[0] != "s0" || got[SimilarMax-1] != fmt.Sprintf("s%d", SimilarMax-1) {
		t.Errorf("similar in a long queue: %q", got)
	}
}

func bm(id string, created int, body, status, category string, tags ...string) *model.Item {
	return &model.Item{
		ID: id, Type: model.TypeBookmark, Title: id, Body: body, Tags: tags, Links: []model.Ref{},
		Created: model.Timestamp{Time: day(created)},
		Meta:    &model.BookmarkMeta{URL: "https://a.org/", ReadStatus: model.ReadStatus(status), Category: category},
	}
}

func TestMerge(t *testing.T) {
	keep := bm("K", 5, "keep notes", "", "", "b")
	keep.Links = []model.Ref{{ItemID: "L1"}}
	o1 := bm("O1", 2, "other notes", "unread", "Toolbar / AI", "a", "b")
	o1.Links = []model.Ref{{ItemID: "L1"}, {ItemID: "L2"}, {ItemID: "K"}}
	o1.Meta.(*model.BookmarkMeta).AddedVia = "import:firefox"
	o2 := bm("O2", 3, " keep notes ", "read", "Toolbar / Dev")
	got := Merge(keep, []*model.Item{o1, o2})

	m := got.Meta.(*model.BookmarkMeta)
	if got.ID != "K" || got.Title != "K" {
		t.Errorf("identity: %s %q", got.ID, got.Title)
	}
	if want := "keep notes" + MergeSeparator + "other notes"; got.Body != want {
		t.Errorf("body %q, want %q", got.Body, want)
	}
	if !reflect.DeepEqual(got.Tags, []string{"b", "a"}) { // keep's first
		t.Errorf("tags %q", got.Tags)
	}
	if !reflect.DeepEqual(got.Links, []model.Ref{{ItemID: "L1"}, {ItemID: "L2"}}) {
		t.Errorf("links %v", got.Links)
	}
	if !got.Created.Equal(day(5)) { // read-only: keep's
		t.Errorf("created %v", got.Created)
	}
	if m.ReadStatus != model.ReadRead || m.Category != "Toolbar / AI" || m.AddedVia != "import:firefox" {
		t.Errorf("meta %+v", m)
	}
	// keep itself is untouched.
	if keep.Body != "keep notes" || keep.Meta.(*model.BookmarkMeta).Category != "" || len(keep.Links) != 1 {
		t.Errorf("keep changed: %+v", keep)
	}

	// keep's own category and read state win when they are set or further along.
	keep2 := bm("K", 1, "", "reading", "Toolbar", "")
	got = Merge(keep2, []*model.Item{bm("O", 2, "", "unread", "Other")})
	if m := got.Meta.(*model.BookmarkMeta); m.Category != "Toolbar" || m.ReadStatus != model.ReadReading || got.Body != "" {
		t.Errorf("keep wins: %+v %q", m, got.Body)
	}
	if strings.Contains(got.Body, MergeSeparator) {
		t.Errorf("empty bodies joined: %q", got.Body)
	}
}
