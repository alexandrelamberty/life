package davdoc

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestContactLabelsRead(t *testing.T) {
	apple, davx5 := read(t, "apple.vcf"), read(t, "davx5.vcf")
	tests := []struct {
		name           string
		raw            string
		emails, phones map[string]Label
	}{
		{"apple 3.0: type=pref, an X-ABLabel, minor types skipped", apple,
			map[string]Label{"jane@example.org": {Type: "other", Pref: true}, "jane.home@example.org": {Type: "home"}},
			map[string]Label{"+32 470 12 34 56": {Type: "cell", Pref: true}}},
		{"davx5 4.0: TYPE, a tel: URI", davx5,
			map[string]Label{"bob@work.example": {Type: "work"}},
			map[string]Label{"+32-470-000000": {Type: "cell"}}},
		{"PREF=1 and a quoted list", card("4.0", `TEL;TYPE="voice,home";PREF=1:1234567`, "EMAIL:a@b.c"),
			map[string]Label{"a@b.c": {}},
			map[string]Label{"1234567": {Type: "home", Pref: true}}},
		{"Apple mobile label", card("3.0", "item3.TEL:7654321", "item3.X-ABLabel:_$!<Mobile>!$_"),
			nil, map[string]Label{"7654321": {Type: "cell"}}},
		{"custom Apple label kept as written", card("3.0", "item3.TEL:7654321", "item3.X-ABLabel:Boat"),
			nil, map[string]Label{"7654321": {Type: "boat"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, f, _, err := Extract(tt.raw)
			if err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(f.EmailLabels, tt.emails) {
				t.Errorf("EmailLabels = %v, want %v", f.EmailLabels, tt.emails)
			}
			if !maps.Equal(f.PhoneLabels, tt.phones) {
				t.Errorf("PhoneLabels = %v, want %v", f.PhoneLabels, tt.phones)
			}
		})
	}
}

// card is a small vCard of the given version with extra lines.
func card(version string, lines ...string) string {
	all := append([]string{"BEGIN:VCARD", "VERSION:" + version, "UID:x", "FN:Ann Lee"}, lines...)
	return strings.Join(append(all, "END:VCARD"), "\r\n") + "\r\n"
}

func TestContactLabelsWrite(t *testing.T) {
	apple, davx5 := read(t, "apple.vcf"), read(t, "davx5.vcf")
	tests := []struct {
		name        string
		raw         string
		set         func(f *Fields)
		added, gone []string
	}{
		{"nil labels keep every line", apple, func(f *Fields) { f.EmailLabels, f.PhoneLabels = nil, nil }, nil, nil},
		{"the same labels change nothing", davx5, func(f *Fields) {}, nil, nil},
		{"3.0: a new type, other params and minor types kept", apple,
			func(f *Fields) { f.PhoneLabels = map[string]Label{"+32 470 12 34 56": {Type: "work"}} },
			[]string{"TEL;TYPE=WORK,VOICE:+32 470 12 34 56", "REV:2026-12-06T15:00:00Z"},
			[]string{"TEL;type=CELL;type=VOICE;type=pref:+32 470 12 34 56", "REV:2024-11-20T09:15:00Z"}},
		{"3.0: a grouped line loses its Apple label", apple,
			func(f *Fields) { f.EmailLabels = map[string]Label{"jane@example.org": {Type: "work", Pref: true}} },
			[]string{"item1.EMAIL;TYPE=WORK,INTERNET,PREF:jane@example.org", "REV:2026-12-06T15:00:00Z"},
			[]string{"item1.EMAIL;type=INTERNET;type=pref:jane@example.org", "item1.X-ABLabel:_$!<Other>!$_", "REV:2024-11-20T09:15:00Z"}},
		{"4.0: PREF=1, VALUE kept", davx5,
			func(f *Fields) { f.PhoneLabels = map[string]Label{"+32-470-000000": {Type: "cell", Pref: true}} },
			[]string{"TEL;VALUE=uri;TYPE=cell;PREF=1:tel:+32-470-000000", "REV:20261206T150000Z"},
			[]string{"TEL;TYPE=cell;VALUE=uri:tel:+32-470-000000", "REV:20241120T091500Z"}},
		{"4.0: a label removed", davx5,
			func(f *Fields) { f.EmailLabels = map[string]Label{"bob@work.example": {}} },
			[]string{"EMAIL:bob@work.example", "REV:20261206T150000Z"},
			[]string{"EMAIL;TYPE=work:bob@work.example", "REV:20241120T091500Z"}},
		{"a new value with its label", davx5,
			func(f *Fields) {
				f.Emails = append(slices.Clone(f.Emails), "bob@home.example")
				f.EmailLabels = map[string]Label{"bob@home.example": {Type: "home"}}
			},
			[]string{"EMAIL;TYPE=home:bob@home.example", "REV:20261206T150000Z"}, []string{"REV:20241120T091500Z"}},
		{"a stale label of a removed value is ignored", davx5,
			func(f *Fields) {
				f.Emails = []string{"bob@new.example"}
				f.EmailLabels = map[string]Label{"bob@work.example": {Type: "home"}}
			},
			[]string{"EMAIL:bob@new.example", "REV:20261206T150000Z"},
			[]string{"EMAIL;TYPE=work:bob@work.example", "REV:20241120T091500Z"}},
		{"URLs added", davx5, func(f *Fields) { f.URLs = []string{"https://bob.example"} },
			[]string{"URL:https://bob.example", "REV:20261206T150000Z"}, []string{"REV:20241120T091500Z"}},
		{"starred is a category", davx5, func(f *Fields) { f.Categories = SetStarred(f.Categories, true) },
			[]string{"CATEGORIES:friends,cycling,starred", "REV:20261206T150000Z"},
			[]string{"CATEGORIES:friends,cycling", "REV:20241120T091500Z"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, old, _, err := Extract(tt.raw)
			if err != nil {
				t.Fatal(err)
			}
			f := old
			tt.set(&f)
			out, err := Apply(tt.raw, Contact, old, f, opt)
			if err != nil {
				t.Fatal(err)
			}
			added, gone := diffLines(tt.raw, out)
			slices.Sort(added)
			slices.Sort(gone)
			want := slices.Sorted(slices.Values(tt.added))
			wantGone := slices.Sorted(slices.Values(tt.gone))
			if !slices.Equal(added, want) || !slices.Equal(gone, wantGone) {
				t.Errorf("added %q\nwant  %q\ngone  %q\nwant  %q", added, want, gone, wantGone)
			}
			if _, back, _, err := Extract(out); err != nil {
				t.Fatal(err)
			} else if f.EmailLabels != nil && tt.name != "a stale label of a removed value is ignored" {
				for v, l := range f.EmailLabels {
					if got := back.EmailLabels[v]; got != l {
						t.Errorf("read back %s: %v, want %v", v, got, l)
					}
				}
			}
		})
	}
}

func TestContactURLsRead(t *testing.T) {
	_, f, _, err := Extract(card("4.0", "URL:https://a.example", `URL;TYPE=work:https://b.example/x\,y`))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://a.example", "https://b.example/x,y"}; !slices.Equal(f.URLs, want) {
		t.Errorf("URLs = %q, want %q", f.URLs, want)
	}
}

func TestStarred(t *testing.T) {
	tests := []struct {
		in   []string
		on   bool
		want []string
	}{
		{nil, true, []string{"starred"}},
		{[]string{"friends"}, true, []string{"friends", "starred"}},
		{[]string{"Starred", "friends"}, true, []string{"friends", "starred"}},
		{[]string{"friends", "STARRED"}, false, []string{"friends"}},
		{[]string{"starred"}, false, nil},
	}
	for _, tt := range tests {
		in := slices.Clone(tt.in)
		got := SetStarred(tt.in, tt.on)
		if !slices.Equal(got, tt.want) {
			t.Errorf("SetStarred(%q, %v) = %q, want %q", tt.in, tt.on, got, tt.want)
		}
		if !slices.Equal(tt.in, in) {
			t.Errorf("SetStarred changed its input: %q", tt.in)
		}
		if IsStarred(got) != tt.on {
			t.Errorf("IsStarred(%q) = %v", got, !tt.on)
		}
	}
}

func TestPhoneAndNameKeys(t *testing.T) {
	for in, want := range map[string]string{
		"+32 470 12 34 56": "70123456", "0032 470/12.34.56": "70123456", "0470 12 34 56": "70123456",
		"12345": "", "081 22 33 44": "81223344", "+32 81 22 33 44": "81223344", "123 456": "123456",
	} {
		if got := PhoneKey(in); got != want {
			t.Errorf("PhoneKey(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"Raphaël Dubois": "dubois raphael", "DUBOIS, Raphael": "dubois raphael", "Cher": "", "  Élodie   Ng ": "elodie ng",
	} {
		if got := NameKey(in); got != want {
			t.Errorf("NameKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDuplicates(t *testing.T) {
	tests := []struct {
		name  string
		cards []Card
		want  []Duplicate
	}{
		{"none", []Card{{ID: "a", Name: "Ann Lee"}, {ID: "b", Name: "Bob Lee"}}, []Duplicate{}},
		{"same phone, written differently", []Card{
			{ID: "b", Name: "Raphaël Dubois", Phones: []string{"+32 470 12 34 56"}},
			{ID: "a", Name: "R. D.", Phones: []string{"0470 12 34 56"}},
		}, []Duplicate{{A: "a", B: "b", Reason: SamePhone}}},
		{"phone wins over e-mail and name", []Card{
			{ID: "a", Name: "Ann Lee", Emails: []string{"ann@x.org"}, Phones: []string{"0470123456"}},
			{ID: "b", Name: "Lee Ann", Emails: []string{"ANN@x.org "}, Phones: []string{"+32470123456"}},
		}, []Duplicate{{A: "a", B: "b", Reason: SamePhone}}},
		{"same e-mail, any case", []Card{
			{ID: "a", Name: "Ann", Emails: []string{"Ann@X.org"}},
			{ID: "b", Name: "Annie", Emails: []string{"ann@x.org"}},
		}, []Duplicate{{A: "a", B: "b", Reason: SameEmail}}},
		{"same name, accents and order ignored", []Card{
			{ID: "a", Name: "Raphaël Dubois"}, {ID: "b", Name: "Dubois Raphael"}, {ID: "c", Name: "Raphaël"},
		}, []Duplicate{{A: "a", B: "b", Reason: SameName}}},
		{"one-word names and short numbers do not match", []Card{
			{ID: "a", Name: "Mum", Phones: []string{"112"}}, {ID: "b", Name: "Mum", Phones: []string{"112"}},
		}, []Duplicate{}},
		{"three of a kind give three pairs", []Card{
			{ID: "c", Emails: []string{"x@y.z"}}, {ID: "a", Emails: []string{"x@y.z"}}, {ID: "b", Emails: []string{"x@y.z"}},
		}, []Duplicate{{"a", "b", SameEmail}, {"a", "c", SameEmail}, {"b", "c", SameEmail}}},
		{"a value twice on one card is not a duplicate", []Card{
			{ID: "a", Phones: []string{"0470123456", "+32 470 12 34 56"}},
		}, []Duplicate{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Duplicates(tt.cards); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Duplicates = %v, want %v", got, tt.want)
			}
		})
	}
}
