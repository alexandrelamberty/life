package model

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestMetaFieldNames(t *testing.T) {
	want := map[ItemType][]string{
		TypeMemo:     {"due"},
		TypeNote:     {"source", "category"},
		TypeIdea:     {"status", "promoted_to"},
		TypeProject:  {"status", "start", "due", "area", "category", "sources", "websites"},
		TypeArticle:  {"status", "published", "summary", "cover", "url", "author", "category"},
		TypeBookmark: {"url", "site", "category", "read_status", "added_via"},
	}
	for typ, names := range want {
		if got := MetaFieldNames(typ); !reflect.DeepEqual(got, names) {
			t.Errorf("%s: %v, want %v", typ, got, names)
		}
	}
}

func TestMetaFieldSet(t *testing.T) {
	cases := []struct {
		m         Meta
		field, in string
		want      any
		ok        bool
	}{
		{&FeedMeta{}, "refresh", "60", 60, true},
		{&FeedMeta{}, "refresh", "", nil, true},
		{&FeedMeta{}, "refresh", "x", nil, false},
		{&ArticleMeta{}, "published", "2026-01-02", "2026-01-02", true},
		{&ArticleMeta{}, "author", "Ann", "Ann", true},
		{&ArticleMeta{}, "author", "", nil, true},
		// The website fields are reached through the embedded WebFields.
		{&ArticleMeta{}, "status", "published", "published", true},
		{&ArticleMeta{}, "summary", "Short", "Short", true},
	}
	for _, c := range cases {
		f, ok := MetaFieldByName(c.m, c.field)
		if !ok {
			t.Fatalf("no field %s", c.field)
		}
		err := f.Set(c.in)
		if (err == nil) != c.ok {
			t.Errorf("Set(%s, %q) err = %v", c.field, c.in, err)
			continue
		}
		if c.ok && !reflect.DeepEqual(f.Value(), c.want) {
			t.Errorf("Set(%s, %q): value %v, want %v", c.field, c.in, f.Value(), c.want)
		}
	}
	a := &ArticleMeta{}
	f, _ := MetaFieldByName(a, "status")
	if err := f.Set("published"); err != nil || a.Status != WebPublished {
		t.Errorf("status writes through: %v, %q", err, a.Status)
	}
	f, _ = MetaFieldByName(&FeedMeta{}, "refresh")
	for _, v := range []any{json.Number("3"), int64(2), 5.0, "1"} {
		if err := f.SetValue(v); err != nil {
			t.Errorf("SetValue(%#v): %v", v, err)
		}
	}
	if err := f.SetValue(true); err == nil {
		t.Error("SetValue(true) on an int field: no error")
	}
	for _, k := range []string{"read_status", "rating", "site"} {
		if _, ok := MetaFieldByName(a, k); ok {
			t.Errorf("article has no %s field", k)
		}
	}
}

func TestDisplayTitle(t *testing.T) {
	cases := []struct{ title, body, want string }{
		{"Title", "body", "Title"},
		{"", "\n\n## Buy milk\nand eggs", "Buy milk"},
		{"  ", "", ""},
		{"", string(make([]rune, 0)) + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa…"},
	}
	for _, c := range cases {
		it := Item{Title: c.title, Body: c.body}
		if got := it.DisplayTitle(); got != c.want {
			t.Errorf("DisplayTitle(%q, %q) = %q, want %q", c.title, c.body, got, c.want)
		}
	}
}

func TestItemJSONKeepsNumbers(t *testing.T) {
	var it Item
	src := `{"id":"01JD8K2Q7XG4M9T3V5W8Y0ZB1C","type":"note","meta":{},"extra":{"big":12345678901234567890,"f":3.0}}`
	if err := json.Unmarshal([]byte(src), &it); err != nil {
		t.Fatal(err)
	}
	if it.Extra["big"] != json.Number("12345678901234567890") || it.Extra["f"] != json.Number("3.0") {
		t.Errorf("extra = %#v", it.Extra)
	}
}

func TestCategory(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Linux", "Linux"},
		{"  Software   Engineering/ Tools ", "Software Engineering / Tools"},
		{"a//b/", "a / b"},
		{" / ", ""},
		{"", ""},
	} {
		if got := NormalizeCategory(c.in); got != c.want {
			t.Errorf("NormalizeCategory(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, c := range []struct {
		in string
		ok bool
	}{
		{"", true}, {"Linux", true}, {"A / B", true}, {"A/B", false}, {"a\tb", false}, {"a\x01", false},
		{strings.Repeat("x", MaxCategory+1), false},
	} {
		if err := ValidateCategory(c.in); (err == nil) != c.ok {
			t.Errorf("ValidateCategory(%q) = %v", c.in, err)
		}
	}
	m := &NoteMeta{}
	f, _ := MetaFieldByName(m, "category")
	if f.Set("software engineering/tools"); m.Category != "software engineering / tools" {
		t.Errorf("Set did not normalize: %q", m.Category)
	}
	for _, c := range []struct {
		c, under string
		want     bool
	}{
		{"Software / Tools", "software", true}, {"Software", "Software", true}, {"Softwares", "Software", false},
		{"Software / Tools", "software/tools", true}, {"Linux", "", false},
	} {
		if got := CategoryUnder(c.c, c.under); got != c.want {
			t.Errorf("CategoryUnder(%q, %q) = %v", c.c, c.under, got)
		}
	}
}

func TestRewriteCategory(t *testing.T) {
	for _, c := range []struct {
		c, from, to, want string
		ok                bool
	}{
		{"Home", "home", "House", "House", true},
		{"Home / Garden", "home", "House", "House / Garden", true},
		{"Home / Garden / Tools", "home / garden", "Outside", "Outside / Tools", true},
		{"Home / Garden", "home / garden", "home", "home", true},      // removed: to the parent
		{"Home / Garden / Tools", "home / garden", "", "Tools", true}, // removed: none
		{"Home / Garden", "home / garden", "", "", true},
		{"Homes", "home", "House", "Homes", false},
		{"Work", "home", "House", "Work", false},
		{"Home", "", "House", "Home", false},
		{"a / b", "A", "x / y", "x / y / b", true},
	} {
		got, ok := RewriteCategory(c.c, c.from, c.to)
		if got != c.want || ok != c.ok {
			t.Errorf("RewriteCategory(%q, %q, %q) = %q, %v; want %q, %v", c.c, c.from, c.to, got, ok, c.want, c.ok)
		}
	}
	for c, want := range map[string]string{"": "", "a": "", "a / b": "a", "a / b / c": "a / b"} {
		if got := CategoryParent(c); got != want {
			t.Errorf("CategoryParent(%q) = %q, want %q", c, got, want)
		}
	}
	for _, m := range []Meta{&NoteMeta{}, &ProjectMeta{}, &ArticleMeta{}} {
		if !SetCategory(m, "x") || CategoryOf(m) != "x" {
			t.Errorf("%T: SetCategory/CategoryOf", m)
		}
	}
	if SetCategory(&IdeaMeta{}, "x") || CategoryOf(&IdeaMeta{}) != "" {
		t.Error("an idea has no category")
	}
}

func TestMetaFieldList(t *testing.T) {
	m := &ProjectMeta{Status: ProjectActive}
	f, ok := MetaFieldByName(m, "sources")
	if !ok || f.Kind != FieldList || !f.IsZero() || f.Value() != nil || f.String() != "" {
		t.Fatalf("unset list: %+v %v", f, f.Value())
	}
	cases := []struct {
		name string
		set  func() error
		want []string
	}{
		{"text: spaces, new lines, trailing commas", func() error {
			return f.Set("https://a.org/x, https://b.org\n https://a.org/x  ")
		}, []string{"https://a.org/x", "https://b.org"}},
		{"empty text clears", func() error { return f.Set("") }, nil},
		{"[]string", func() error { return f.SetValue([]string{"https://c.org", " ", "https://c.org"}) }, []string{"https://c.org"}},
		{"[]any from JSON or YAML", func() error { return f.SetValue([]any{"https://d.org", "https://e.org"}) }, []string{"https://d.org", "https://e.org"}},
		{"one string", func() error { return f.SetValue("https://f.org") }, []string{"https://f.org"}},
		{"nil clears", func() error { return f.SetValue(nil) }, nil},
	}
	for _, c := range cases {
		if err := c.set(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := f.List(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if err := f.SetValue([]any{"https://a.org", 3}); err == nil {
		t.Error("a number in a list accepted")
	}
	f.SetList([]string{"https://a.org", "https://b.org"})
	if v, ok := f.Value().([]any); !ok || len(v) != 2 || v[1] != "https://b.org" || f.String() != "https://a.org https://b.org" {
		t.Errorf("value %v, string %q", f.Value(), f.String())
	}
	area, _ := MetaFieldByName(m, "area")
	if err := area.SetValue([]any{"x"}); err == nil {
		t.Error("a list set on a text field")
	}
}

func TestProjectURLs(t *testing.T) {
	cases := []struct {
		name     string
		m        ProjectMeta
		badField string
	}{
		{"none", ProjectMeta{Status: ProjectActive}, ""},
		{"good", ProjectMeta{Status: ProjectActive, Sources: []string{"https://git.example.org/me/life", "http://lan.box:3000/r"},
			Websites: []string{"https://life.example.org"}}, ""},
		{"no scheme", ProjectMeta{Status: ProjectActive, Sources: []string{"git.example.org/me/life"}}, "sources"},
		{"ssh is not a web URL", ProjectMeta{Status: ProjectActive, Sources: []string{"ssh://git@example.org/r"}}, "sources"},
		{"website", ProjectMeta{Status: ProjectActive, Websites: []string{"mailto:me@example.org"}}, "websites"},
		{"too many", ProjectMeta{Status: ProjectActive, Websites: slices.Repeat([]string{"https://a.org"}, MaxURLs+1)}, "websites"},
	}
	for _, c := range cases {
		err := c.m.Validate()
		var ve *ValidationError
		if c.badField == "" && err != nil || c.badField != "" && (!errors.As(err, &ve) || ve.Field != c.badField) {
			t.Errorf("%s: %v, want error on %q", c.name, err, c.badField)
		}
	}
	// Meta JSON: omitted when empty, so older readers see nothing new.
	b, _ := json.Marshal(&ProjectMeta{Status: ProjectActive})
	if strings.Contains(string(b), "sources") {
		t.Errorf("empty lists written: %s", b)
	}
	m, err := DecodeMeta(TypeProject, []byte(`{"status":"active","sources":["https://a.org"],"websites":["https://b.org"]}`))
	if err != nil || len(m.(*ProjectMeta).Sources) != 1 || m.(*ProjectMeta).Websites[0] != "https://b.org" {
		t.Errorf("decode: %+v %v", m, err)
	}
}

// TestTaskListHidden: meta written before decision 0077 still decodes with
// its task_list, which is no frontmatter field any more.
func TestTaskListHidden(t *testing.T) {
	m, err := DecodeMeta(TypeProject, []byte(`{"status":"active","task_list":"work"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.(*ProjectMeta).TaskList; got != "work" {
		t.Errorf("TaskList = %q", got)
	}
	if _, ok := MetaFieldByName(m, "task_list"); ok {
		t.Error("task_list is a meta field")
	}
}
