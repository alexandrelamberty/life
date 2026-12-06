package merge

import (
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// vcal builds a calendar object from component bodies (CRLF line ends).
func vcal(parts ...string) string {
	lines := []string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//test//EN"}
	for _, p := range parts {
		lines = append(lines, strings.Split(p, "\n")...)
	}
	lines = append(lines, "END:VCALENDAR", "")
	return strings.Join(lines, "\r\n")
}

func vev(props ...string) string {
	return strings.Join(append(append([]string{"BEGIN:VEVENT", "UID:e1"}, props...), "END:VEVENT"), "\n")
}

func vcf(props ...string) string {
	return strings.Join(append(append([]string{"BEGIN:VCARD", "VERSION:4.0", "UID:c1"}, props...), "END:VCARD", ""), "\r\n")
}

// One case per rule of the section 9 table for DAV objects.
func TestDavMerge(t *testing.T) {
	baseEv := vcal(vev("DTSTAMP:20240101T000000Z", "SEQUENCE:1", "DTSTART:20240105T100000Z", "SUMMARY:Dentist",
		"LOCATION:Town", "CATEGORIES:a", "ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:x@y", "BEGIN:VALARM", "ACTION:DISPLAY",
		"TRIGGER:-PT15M", "END:VALARM"))
	ev := func(edit func(s string) string) string { return edit(baseEv) }
	repl := func(old, new string) func(string) string {
		return func(s string) string { return strings.Replace(s, old, new, 1) }
	}
	cases := []struct {
		name                string
		base, local, remote string
		want                string // "" = only check wantHas/wantNot
		wantHas, wantNot    []string
		conflicts           []string
	}{
		{name: "identical sides", base: baseEv, local: baseEv, remote: baseEv, want: baseEv},
		{name: "only local changed", base: baseEv,
			local: ev(repl("SUMMARY:Dentist", "SUMMARY:Doctor")), remote: baseEv,
			want: ev(repl("SUMMARY:Dentist", "SUMMARY:Doctor"))},
		{name: "only remote changed", base: baseEv,
			local: baseEv, remote: ev(repl("LOCATION:Town", "LOCATION:City")),
			want: ev(repl("LOCATION:Town", "LOCATION:City"))},
		{name: "different properties on each side", base: baseEv,
			local:  ev(repl("SUMMARY:Dentist", "SUMMARY:Doctor")),
			remote: ev(repl("LOCATION:Town", "LOCATION:City")),
			want: ev(func(s string) string {
				return repl("LOCATION:Town", "LOCATION:City")(repl("SUMMARY:Dentist", "SUMMARY:Doctor")(s))
			})},
		{name: "same property both sides: remote wins", base: baseEv,
			local:     ev(repl("SUMMARY:Dentist", "SUMMARY:Local")),
			remote:    ev(repl("SUMMARY:Dentist", "SUMMARY:Remote")),
			want:      ev(repl("SUMMARY:Dentist", "SUMMARY:Remote")),
			conflicts: []string{"VEVENT SUMMARY"}},
		{name: "same property, same new value", base: baseEv,
			local:  ev(repl("SUMMARY:Dentist", "SUMMARY:Same")),
			remote: ev(repl("SUMMARY:Dentist", "SUMMARY:Same")),
			want:   ev(repl("SUMMARY:Dentist", "SUMMARY:Same"))},
		{name: "property added locally", base: baseEv,
			local: ev(repl("LOCATION:Town", "LOCATION:Town\r\nDESCRIPTION:bring card")), remote: ev(repl("SUMMARY:Dentist", "SUMMARY:R")),
			wantHas: []string{"DESCRIPTION:bring card", "SUMMARY:R"}},
		{name: "property removed locally, changed remotely: remote wins", base: baseEv,
			local: ev(repl("LOCATION:Town\r\n", "")), remote: ev(repl("LOCATION:Town", "LOCATION:City")),
			wantHas: []string{"LOCATION:City"}, conflicts: []string{"VEVENT LOCATION"}},
		{name: "metadata never conflicts, sequence takes the larger", base: baseEv,
			local: ev(func(s string) string {
				return repl("SEQUENCE:1", "SEQUENCE:3")(repl("DTSTAMP:20240101T000000Z", "DTSTAMP:20240102T000000Z")(s))
			}),
			remote: ev(func(s string) string {
				return repl("SEQUENCE:1", "SEQUENCE:2")(repl("DTSTAMP:20240101T000000Z", "DTSTAMP:20240103T000000Z")(s))
			}),
			wantHas: []string{"SEQUENCE:3", "DTSTAMP:20240103T000000Z"}},
		{name: "categories as a set", base: baseEv,
			local:   ev(repl("CATEGORIES:a", "CATEGORIES:a\r\nCATEGORIES:l")),
			remote:  ev(repl("CATEGORIES:a", "CATEGORIES:r")),
			wantHas: []string{"CATEGORIES:r", "CATEGORIES:l"}, wantNot: []string{"CATEGORIES:a\r"}},
		{name: "attendee status changed on one side, attendee added on the other", base: baseEv,
			local:   ev(repl("PARTSTAT=NEEDS-ACTION", "PARTSTAT=ACCEPTED")),
			remote:  ev(repl("ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:x@y", "ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:x@y\r\nATTENDEE:mailto:z@y")),
			wantHas: []string{"ATTENDEE;PARTSTAT=ACCEPTED:mailto:x@y", "ATTENDEE:mailto:z@y"}, wantNot: []string{"NEEDS-ACTION"}},
		{name: "attendee status changed differently on both sides", base: baseEv,
			local:   ev(repl("PARTSTAT=NEEDS-ACTION", "PARTSTAT=ACCEPTED")),
			remote:  ev(repl("PARTSTAT=NEEDS-ACTION", "PARTSTAT=DECLINED")),
			wantHas: []string{"PARTSTAT=DECLINED"}, wantNot: []string{"ACCEPTED"}, conflicts: []string{"VEVENT ATTENDEE"}},
		{name: "override added locally, master changed remotely", base: baseEv,
			local:   baseEv + "", // replaced below
			remote:  ev(repl("SUMMARY:Dentist", "SUMMARY:R")),
			wantHas: []string{"SUMMARY:R", "RECURRENCE-ID:20240112T100000Z", "SUMMARY:moved"}},
		{name: "alarm removed locally", base: baseEv,
			local:   ev(repl("BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT15M\r\nEND:VALARM\r\n", "")),
			remote:  ev(repl("SUMMARY:Dentist", "SUMMARY:R")),
			wantHas: []string{"SUMMARY:R"}, wantNot: []string{"VALARM"}},
		{name: "alarm changed locally and remotely: both kept (matched by content)", base: baseEv,
			local:   ev(repl("TRIGGER:-PT15M", "TRIGGER:-PT30M")),
			remote:  ev(repl("TRIGGER:-PT15M", "TRIGGER:-PT5M")),
			wantHas: []string{"TRIGGER:-PT30M", "TRIGGER:-PT5M"}},
		{name: "no base: differing property is a conflict, remote wins",
			local: ev(repl("SUMMARY:Dentist", "SUMMARY:L")), remote: ev(repl("SUMMARY:Dentist", "SUMMARY:R")),
			wantHas: []string{"SUMMARY:R"}, conflicts: []string{"VEVENT SUMMARY"}},
		{name: "no base: a line on one side only is kept",
			local: ev(repl("CATEGORIES:a", "CATEGORIES:a\r\nCATEGORIES:l")), remote: baseEv,
			wantHas: []string{"CATEGORIES:l"}},
		{name: "unparseable local: remote wins whole", base: baseEv,
			local: "garbage", remote: ev(repl("SUMMARY:Dentist", "SUMMARY:R")),
			want: ev(repl("SUMMARY:Dentist", "SUMMARY:R")), conflicts: []string{"object"}},
		{name: "local changes the UID: remote wins whole", base: baseEv,
			local: ev(repl("UID:e1", "UID:other")), remote: ev(repl("SUMMARY:Dentist", "SUMMARY:R")),
			want: ev(repl("SUMMARY:Dentist", "SUMMARY:R")), conflicts: []string{"object"}},

		// Contacts.
		{name: "vcard emails and phones as sets",
			base:    vcf("FN:Ann", "EMAIL:a@x", "TEL:1"),
			local:   vcf("FN:Ann", "EMAIL:a@x", "EMAIL:b@x", "TEL:1"),
			remote:  vcf("FN:Ann", "EMAIL:a@x", "TEL:2"),
			wantHas: []string{"EMAIL:a@x", "EMAIL:b@x", "TEL:2"}, wantNot: []string{"TEL:1"}},
		{name: "vcard name on both sides",
			base: vcf("FN:Ann"), local: vcf("FN:Anne"), remote: vcf("FN:Annie"),
			want: vcf("FN:Annie"), conflicts: []string{"VCARD FN"}},
		{name: "vcard groups stay with their lines",
			base:    vcf("FN:Ann"),
			local:   vcf("FN:Ann", "item1.EMAIL:w@x", "item1.X-ABLabel:work"),
			remote:  vcf("FN:Ann", "NOTE:n"),
			wantHas: []string{"item1.EMAIL:w@x", "item1.X-ABLabel:work", "NOTE:n"}},
	}
	// The override case needs a local version with a second component.
	for i := range cases {
		if strings.HasPrefix(cases[i].name, "override added") {
			cases[i].local = strings.Replace(baseEv, "END:VCALENDAR", strings.ReplaceAll(
				vev("RECURRENCE-ID:20240112T100000Z", "DTSTART:20240112T150000Z", "SUMMARY:moved"), "\n", "\r\n")+"\r\nEND:VCALENDAR", 1)
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := Dav(tc.base, tc.local, tc.remote)
			if tc.want != "" && res.Raw != tc.want {
				t.Errorf("raw:\n%s\nwant:\n%s", res.Raw, tc.want)
			}
			for _, s := range tc.wantHas {
				if !strings.Contains(res.Raw, s) {
					t.Errorf("result lacks %q:\n%s", s, res.Raw)
				}
			}
			for _, s := range tc.wantNot {
				if strings.Contains(res.Raw, s) {
					t.Errorf("result has %q:\n%s", s, res.Raw)
				}
			}
			if !slices.Equal(res.Conflicts, tc.conflicts) {
				t.Errorf("conflicts %q, want %q", res.Conflicts, tc.conflicts)
			}
			// Deterministic.
			if again := Dav(tc.base, tc.local, tc.remote); again.Raw != res.Raw {
				t.Error("second run gave another result")
			}
		})
	}
}

// Untouched remote lines keep their bytes, folds included.
func TestDavMergeKeepsRemoteBytes(t *testing.T) {
	fold := "DESCRIPTION:a long description that a client folded at an odd place, wit\r\n h a continuation"
	base := vcal(vev("SUMMARY:a", "X-CLIENT;X-A=1:keep"))
	remote := strings.Replace(base, "SUMMARY:a", "SUMMARY:a\r\n"+fold, 1)
	local := strings.Replace(base, "SUMMARY:a", "SUMMARY:b", 1)
	res := Dav(base, local, remote)
	want := strings.Replace(remote, "SUMMARY:a", "SUMMARY:b", 1)
	if res.Raw != want {
		t.Fatalf("got\n%q\nwant\n%q", res.Raw, want)
	}
}

// Invariants on random edits: the result is deterministic, a side's
// change survives when the other side left that property alone, and
// changes on one side only are taken whole.
func TestDavMergeProperties(t *testing.T) {
	props := []string{"SUMMARY", "LOCATION", "DESCRIPTION", "STATUS"}
	rapid.Check(t, func(t *rapid.T) {
		gen := func(label string) map[string]string {
			m := map[string]string{}
			for _, p := range props {
				if v := rapid.SampledFrom([]string{"", "a", "b", "c"}).Draw(t, label+p); v != "" {
					m[p] = v
				}
			}
			return m
		}
		build := func(m map[string]string) string {
			var ps []string
			for _, p := range props {
				if v, ok := m[p]; ok {
					ps = append(ps, p+":"+v)
				}
			}
			return vcal(vev(ps...))
		}
		bm, lm, rm := gen("b"), gen("l"), gen("r")
		base, local, remote := build(bm), build(lm), build(rm)
		res := Dav(base, local, remote)
		if again := Dav(base, local, remote); again.Raw != res.Raw {
			t.Fatal("not deterministic")
		}
		for _, p := range props {
			var want string
			switch {
			case lm[p] == rm[p]:
				want = rm[p]
			case bm[p] == rm[p]:
				want = lm[p]
			case bm[p] == lm[p]:
				want = rm[p]
			default:
				want = rm[p]
				if !slices.Contains(res.Conflicts, "VEVENT "+p) {
					t.Fatalf("%s changed on both sides without a conflict", p)
				}
			}
			has := strings.Contains(res.Raw, "\r\n"+p+":")
			if (want != "") != has || (want != "" && !strings.Contains(res.Raw, "\r\n"+p+":"+want+"\r\n")) {
				t.Fatalf("%s: want %q in\n%s", p, want, res.Raw)
			}
		}
	})
}

// FuzzDav: merging never panics and always returns a parseable object when
// remote is one.
func FuzzDav(f *testing.F) {
	f.Add(vcal(vev("SUMMARY:a")), vcal(vev("SUMMARY:b")), vcal(vev("SUMMARY:c")))
	f.Add(vcf("FN:a"), vcf("FN:a", "EMAIL:x"), vcf("FN:b"))
	f.Fuzz(func(t *testing.T, base, local, remote string) {
		if len(base)+len(local)+len(remote) > 64<<10 {
			return
		}
		res := Dav(base, local, remote)
		if !validLike(res.Raw, remote) {
			t.Fatalf("result is not valid like remote:\n%q", res.Raw)
		}
	})
}
