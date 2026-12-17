package davdoc

import (
	"reflect"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// Random fields survive New → Extract, and Render → Parse → Apply of the
// result changes nothing: escaping of , ; \ and newlines round-trips.
func TestFieldsRoundTrip(t *testing.T) {
	text := rapid.StringOfN(rapid.SampledFrom([]rune("ab ,;\\:\"'é#-\n")), 1, 20, -1)
	rapid.Check(t, func(t *rapid.T) {
		str := func(label string) *string {
			if !rapid.Bool().Draw(t, label+"?") {
				return nil
			}
			s := text.Draw(t, label)
			if s == "" || s != trim(s) {
				return nil
			}
			return &s
		}
		kind := rapid.SampledFrom([]Kind{Event, Task, Journal, Contact}).Draw(t, "kind")
		day := rapid.IntRange(1, 28).Draw(t, "day")
		hour := rapid.IntRange(0, 22).Draw(t, "hour")
		zone := rapid.SampledFrom([]string{"UTC", "Europe/Brussels", "America/New_York"}).Draw(t, "zone")
		start := When{Year: 2026, Month: 3, Day: day, Hour: hour, Minute: 30, HasTime: true, Zone: zone}
		end := start
		end.Hour++
		var f Fields
		f.Summary = str("summary")
		f.Body = deref(str("body"))
		var cats []string
		for i := range rapid.IntRange(0, 3).Draw(t, "ncat") {
			if c := str("cat" + string(rune('0'+i))); c != nil && !contains(cats, *c) {
				cats = append(cats, *c)
			}
		}
		f.Categories = cats
		switch kind {
		case Event:
			f.Start, f.End, f.Location = &start, &end, str("location")
		case Task:
			f.Due = &start
		case Journal:
			d := When{Year: 2026, Month: 3, Day: day}
			f.Date = &d
		case Contact:
			name := "Name " + deref(str("name"))
			f.Summary, f.Given, f.Org = &name, str("given"), str("org")
			f.Emails = []string{"a@example.org"}
			f.EmailLabels = map[string]Label{"a@example.org": {}}
		}
		raw, _, err := New(kind, f, Options{Now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Zone: "UTC"})
		if err != nil {
			t.Fatalf("new: %v", err)
		}
		k2, got, _, err := Extract(raw)
		if err != nil || k2 != kind {
			t.Fatalf("extract: %v\n%s", err, raw)
		}
		if !reflect.DeepEqual(got, f) {
			t.Fatalf("fields changed:\n got  %+v\n want %+v\n%s", got, f, raw)
		}
		doc, err := Render(Meta{Kind: kind}, got, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		_, parsed, err := Parse(doc, "")
		if err != nil {
			t.Fatalf("parse: %v\n%s", err, doc)
		}
		again, err := Apply(raw, kind, got, parsed, Options{})
		if err != nil || again != raw {
			t.Fatalf("unchanged save changed the object (%v):\n%s\n%s", err, doc, again)
		}
	})
}

func trim(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\n') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\n') {
		s = s[:len(s)-1]
	}
	return s
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}
