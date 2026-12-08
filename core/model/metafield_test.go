package model

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestMetaFieldNames(t *testing.T) {
	want := map[ItemType][]string{
		TypeMemo:    {"due"},
		TypeNote:    {"source", "category"},
		TypeIdea:    {"status", "promoted_to"},
		TypeProject: {"status", "start", "due", "area", "task_list"},
		TypeArticle: {"url", "author", "site", "published", "read_status", "rating"},
	}
	for typ, names := range want {
		if got := MetaFieldNames(typ); !reflect.DeepEqual(got, names) {
			t.Errorf("%s: %v, want %v", typ, got, names)
		}
	}
}

func TestMetaFieldSet(t *testing.T) {
	m := &ArticleMeta{}
	cases := []struct {
		field, in string
		want      any
		ok        bool
	}{
		{"rating", "4", 4, true},
		{"rating", "", nil, true},
		{"rating", "x", nil, false},
		{"published", "2026-01-02", "2026-01-02", true},
		{"author", "Ann", "Ann", true},
		{"author", "", nil, true},
	}
	for _, c := range cases {
		f, ok := MetaFieldByName(m, c.field)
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
	f, _ := MetaFieldByName(m, "rating")
	for _, v := range []any{json.Number("3"), int64(2), 5.0, "1"} {
		if err := f.SetValue(v); err != nil {
			t.Errorf("SetValue(%#v): %v", v, err)
		}
	}
	if err := f.SetValue(true); err == nil {
		t.Error("SetValue(true) on an int field: no error")
	}
	if _, ok := MetaFieldByName(m, "status"); ok {
		t.Error("article has no status field")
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
