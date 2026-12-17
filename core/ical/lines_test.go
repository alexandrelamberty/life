package ical

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinesRoundTripIsByteIdentical(t *testing.T) {
	tests := map[string]string{
		"crlf":           string(cal(vevent("DTSTART:20240101T100000Z", "SUMMARY:a")...)),
		"lf":             "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\nUID:a\nEND:VEVENT\nEND:VCALENDAR\n",
		"no final eol":   "BEGIN:VCARD\r\nVERSION:4.0\r\nFN:x\r\nEND:VCARD",
		"folded":         "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:abc\r\n def\r\nDESCRIPTION:long\r\n\tline\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n",
		"bom and blanks": "\ufeff\r\nBEGIN:VCARD\r\nFN:x\r\n\r\nEND:VCARD\r\n\r\n",
		"quoted colon":   "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nATTENDEE;CN=\"Doe: J;r\":mailto:j@x\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n",
		"vcard groups":   "BEGIN:VCARD\r\nitem1.EMAIL;type=INTERNET:a@b\r\nitem1.X-ABLabel:work\r\nEND:VCARD\r\n",
		"lower case":     "begin:vcard\r\nfn:x\r\nend:vcard\r\n",
	}
	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			d, err := ParseLines(raw)
			if err != nil {
				t.Fatal(err)
			}
			if got := d.String(); got != raw {
				t.Fatalf("round trip changed the bytes:\n got %q\nwant %q", got, raw)
			}
		})
	}
}

// Every object of the Radicale fixture survives a round trip unchanged.
func TestLinesRoundTripFixture(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "radicale", "collection-root", "me")
	n := 0
	filepath.WalkDir(root, func(p string, de os.DirEntry, err error) error {
		if err == nil && de.IsDir() && strings.HasPrefix(de.Name(), ".Radicale") {
			return filepath.SkipDir
		}
		if err != nil || de.IsDir() || !(strings.HasSuffix(p, ".ics") || strings.HasSuffix(p, ".vcf")) {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		d, err := ParseLines(string(b))
		if err != nil {
			t.Errorf("%s: %v", p, err)
			return nil
		}
		if d.String() != string(b) {
			t.Errorf("%s: round trip changed the bytes", p)
		}
		n++
		return nil
	})
	if n == 0 {
		t.Fatal("no fixture objects found")
	}
}

func TestLinesErrors(t *testing.T) {
	for name, raw := range map[string]string{
		"empty":          "",
		"no value":       "BEGIN:VCARD\r\nFN\r\nEND:VCARD\r\n",
		"unterminated":   "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\n",
		"mismatched END": "BEGIN:VCALENDAR\r\nEND:VEVENT\r\n",
		"after END":      "BEGIN:VCARD\r\nEND:VCARD\r\nFN:x\r\n",
		"prop outside":   "FN:x\r\nBEGIN:VCARD\r\nEND:VCARD\r\n",
	} {
		if _, err := ParseLines(raw); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestSetPropsKeepsOtherLines(t *testing.T) {
	raw := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:a\r\nSUMMARY:old\r\nX-ODD;P=\"1\":  keep  me\r\n" +
		"BEGIN:VALARM\r\nACTION:DISPLAY\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	tests := []struct {
		name string
		edit func(ev *Node)
		want string
	}{
		{"replace in place", func(ev *Node) { ev.Set("SUMMARY", "", "new") },
			strings.Replace(raw, "SUMMARY:old", "SUMMARY:new", 1)},
		{"same value keeps bytes", func(ev *Node) { ev.Set("SUMMARY", "", "old") }, raw},
		{"remove", func(ev *Node) { ev.Remove("SUMMARY") }, strings.Replace(raw, "SUMMARY:old\r\n", "", 1)},
		{"add before subcomponents", func(ev *Node) { ev.Set("LOCATION", "", "here") },
			strings.Replace(raw, "BEGIN:VALARM", "LOCATION:here\r\nBEGIN:VALARM", 1)},
		{"several lines", func(ev *Node) {
			ev.SetProps("CATEGORIES", []Line{NewLine("CATEGORIES", "", "a"), NewLine("CATEGORIES", "", "b")})
		}, strings.Replace(raw, "BEGIN:VALARM", "CATEGORIES:a\r\nCATEGORIES:b\r\nBEGIN:VALARM", 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := ParseLines(raw)
			if err != nil {
				t.Fatal(err)
			}
			tt.edit(d.Root.Children("VEVENT")[0])
			if got := d.String(); got != tt.want {
				t.Fatalf("got\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestNewLinesUseTheObjectsLineEnding(t *testing.T) {
	d, err := ParseLines("BEGIN:VCARD\nFN:x\nEND:VCARD\n")
	if err != nil {
		t.Fatal(err)
	}
	d.Root.Set("NOTE", "", "n")
	if got, want := d.String(), "BEGIN:VCARD\nFN:x\nNOTE:n\nEND:VCARD\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFolding(t *testing.T) {
	long := strings.Repeat("é", 60) // 120 octets
	l := NewLine("SUMMARY", "", long)
	enc := l.encode("\r\n")
	for _, phys := range strings.Split(strings.TrimSuffix(enc, "\r\n"), "\r\n") {
		if len(phys) > 75 {
			t.Errorf("line of %d octets: %q", len(phys), phys)
		}
		if !strings.HasPrefix(phys, " ") && !strings.HasPrefix(phys, "SUMMARY:") {
			t.Errorf("continuation without a space: %q", phys)
		}
	}
	if got := unfold(enc); got != "SUMMARY:"+long {
		t.Fatalf("unfold(encode) = %q", got)
	}
}

func TestParam(t *testing.T) {
	l := NewLine("DTSTART", `;VALUE=DATE-TIME;TZID="Europe/Brussels";X=a,b`, "20240101T100000")
	if v, ok := l.Param("tzid"); !ok || v != "Europe/Brussels" {
		t.Errorf("TZID = %q %v", v, ok)
	}
	if v, _ := l.Param("X"); v != "a" {
		t.Errorf("X = %q, want the first value", v)
	}
	if _, ok := l.Param("MISSING"); ok {
		t.Error("MISSING found")
	}
}

func TestParamValues(t *testing.T) {
	tests := []struct {
		params string
		want   string
		rest   string // WithoutParams("TYPE", "PREF")
	}{
		{";TYPE=home;TYPE=pref", "home pref", ""},
		{`;TYPE="cell,voice";PREF=1`, "cell voice", ""},
		{";VALUE=TEXT;type=CELL,VOICE", "CELL VOICE", ";VALUE=TEXT"},
		{";VALUE=uri", "", ";VALUE=uri"},
		{"", "", ""},
	}
	for _, tt := range tests {
		l := NewLine("TEL", tt.params, "1")
		if got := strings.Join(l.ParamValues("type"), " "); got != tt.want {
			t.Errorf("%q: ParamValues = %q, want %q", tt.params, got, tt.want)
		}
		if got := l.WithoutParams("TYPE", "PREF"); got != tt.rest {
			t.Errorf("%q: WithoutParams = %q, want %q", tt.params, got, tt.rest)
		}
	}
}

func TestEscapeText(t *testing.T) {
	in := "a, b; c\\d\nline"
	if got := EscapeText(in); got != `a\, b\; c\\d\nline` {
		t.Fatalf("EscapeText = %q", got)
	}
	if got := unescape(EscapeText(in)); got != in {
		t.Fatalf("unescape(EscapeText) = %q", got)
	}
	if got := SplitList(EscapeList([]string{"a,b", "c"})); len(got) != 2 || got[0] != "a,b" {
		t.Fatalf("SplitList(EscapeList) = %q", got)
	}
}

// FuzzLines: a parsed document writes back its exact bytes, and edits keep
// it parseable.
func FuzzLines(f *testing.F) {
	f.Add(string(cal(vevent("DTSTART:20240101T100000Z")...)))
	f.Add("BEGIN:VCARD\nitem1.EMAIL:a\n x\nEND:VCARD")
	f.Fuzz(func(t *testing.T, raw string) {
		if len(raw) > 64<<10 {
			return
		}
		d, err := ParseLines(raw)
		if err != nil {
			return
		}
		if d.String() != raw {
			t.Fatalf("round trip changed %q into %q", raw, d.String())
		}
		d.Root.Set("X-FUZZ", "", EscapeText(raw[:min(len(raw), 200)]))
		if _, err := ParseLines(d.String()); err != nil {
			t.Fatalf("edited document no longer parses: %v", err)
		}
	})
}
