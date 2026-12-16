package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func spellApp(t *testing.T, config string) (*App, string) {
	t.Helper()
	e := newEnv(t)
	if config != "" {
		e.writeConfig(t, config)
	}
	sys := filepath.Join(e.dir, "system")
	a, _ := newApp(t, e, func(o *Options) { o.SpellDirs = []string{sys} })
	return a, sys
}

func writeDict(t *testing.T, dir, lang string, aff, dic []byte) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, lang+".aff"), aff, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, lang+".dic"), dic, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSpellDictionaries(t *testing.T) {
	a, sys := spellApp(t, "")
	s := a.Spell

	// Only the bundled English at first.
	ds := must[[]Dictionary](t)(s.Dictionaries())
	if len(ds) != 1 || ds[0].Lang != "en_US" || ds[0].Source != DictBundled {
		t.Fatalf("bundled: %+v", ds)
	}
	f := must[*DictionaryFiles](t)(s.Load(""))
	if f.Lang != "en_US" || !strings.HasPrefix(f.Aff, "SET UTF-8") || !strings.Contains(f.Dic, "\ndocumentation") {
		t.Fatalf("bundled files: %s %.40q %d", f.Lang, f.Aff, len(f.Dic))
	}

	if l := s.License(); !strings.Contains(l, "SCOWL") {
		t.Errorf("licence: %.60q", l)
	}

	// The system's: French in ISO 8859-1, British English; not a stray file.
	writeDict(t, sys, "fr_FR", []byte("SET ISO8859-1\nTRY esa\n"), []byte("2\n\xe9t\xe9\nmaison/S\n"))
	writeDict(t, sys, "en_GB", []byte("SET UTF-8\n"), []byte("1\ncolour\n"))
	os.WriteFile(filepath.Join(sys, "README.aff"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(sys, "de_DE.aff"), []byte("SET UTF-8\n"), 0o644) // no .dic
	// Yours wins over the system's of the same name.
	if _, err := s.AddDictionary("en_GB", []byte("SET UTF-8\n"), []byte("1\ncolour\n")); err != nil {
		t.Fatal(err)
	}
	ds = must[[]Dictionary](t)(s.Dictionaries())
	var got []string
	for _, d := range ds {
		got = append(got, d.Lang+":"+d.Source)
	}
	if strings.Join(got, " ") != "en_GB:yours fr_FR:system en_US:bundled" {
		t.Fatalf("dictionaries: %v", got)
	}

	f = must[*DictionaryFiles](t)(s.Load("fr"))
	if f.Lang != "fr_FR" || f.Aff != "SET UTF-8\nTRY esa\n" || f.Dic != "2\nété\nmaison/S\n" {
		t.Fatalf("fr: %+v", f)
	}
	for lang, want := range map[string]string{"": "en_US", "en": "en_US", "en_GB": "en_GB", "en-gb": "en_GB", "fr": "fr_FR", "de": ""} {
		if got := must[string](t)(s.Resolve(lang)); got != want {
			t.Errorf("Resolve(%q) = %q, want %q", lang, got, want)
		}
	}
	if _, err := s.Load("de"); err == nil {
		t.Error("Load(de) without a German dictionary")
	}

	// Remove yours only.
	if err := s.RemoveDictionary("fr_FR"); err == nil {
		t.Error("removed the system's")
	}
	if err := s.RemoveDictionary("en_GB"); err != nil {
		t.Fatal(err)
	}
	if d := must[[]Dictionary](t)(s.Dictionaries()); d[0].Lang != "en_GB" || d[0].Source != DictSystem {
		t.Errorf("after removing yours: %+v", d)
	}
}

func TestSpellDefaultLanguage(t *testing.T) {
	a, sys := spellApp(t, "[app.spell]\nlanguage = \"fr\"\n")
	writeDict(t, sys, "fr_CA", []byte("SET UTF-8\n"), []byte("1\nchum\n"))
	writeDict(t, sys, "fr_FR", []byte("SET UTF-8\n"), []byte("1\nmaison\n"))
	if got := must[string](t)(a.Spell.Resolve("")); got != "fr_FR" {
		t.Errorf("default fr: %q", got)
	}
	st := must[*SpellSettings](t)(a.Spell.Settings())
	if !st.Enabled || st.Language != "fr" {
		t.Errorf("settings %+v", st)
	}
}

func TestSpellAddDictionaryRefused(t *testing.T) {
	a, _ := spellApp(t, "")
	for name, c := range map[string]struct {
		lang     string
		aff, dic string
	}{
		"bad name":     {"../fr", "SET UTF-8\n", "1\nx\n"},
		"empty name":   {"", "SET UTF-8\n", "1\nx\n"},
		"not a dic":    {"fr", "SET UTF-8\n", "hello\nx\n"},
		"bad utf-8":    {"fr", "SET UTF-8\n", "1\n\xe9t\xe9\n"},
		"bad encoding": {"fr", "SET KLINGON\n", "1\nx\n"},
	} {
		if _, err := a.Spell.AddDictionary(c.lang, []byte(c.aff), []byte(c.dic)); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
	if _, err := os.Stat(a.Spell.Folder()); err == nil {
		if ents, _ := os.ReadDir(a.Spell.Folder()); len(ents) != 0 {
			t.Errorf("files left: %v", ents)
		}
	}
}

func TestToUTF8(t *testing.T) {
	for name, c := range map[string]struct {
		aff, dic       string
		wantAff, wantD string
	}{
		"utf-8 with BOM": {"\xef\xbb\xbfSET UTF-8\nTRY a\n", "1\nété\n", "SET UTF-8\nTRY a\n", "1\nété\n"},
		"no SET":         {"TRY a\n", "1\n\xe9t\xe9\n", "SET UTF-8\nTRY a\n", "1\nété\n"},
		"ISO8859-15":     {"SET ISO8859-15\n", "1\n\xa4uro\n", "SET UTF-8\n", "1\n€uro\n"},
		"cp1251":         {"SET microsoft-cp1251\n", "1\n\xe4\xe0\n", "SET UTF-8\n", "1\nда\n"},
		"KOI8-R":         {"SET KOI8-R\n", "1\n\xc4\xc1\n", "SET UTF-8\n", "1\nда\n"},
	} {
		a, d, err := toUTF8([]byte(c.aff), []byte(c.dic))
		if err != nil || a != c.wantAff || d != c.wantD {
			t.Errorf("%s: %q %q %v", name, a, d, err)
		}
	}
}

func TestSpellWords(t *testing.T) {
	a, _ := spellApp(t, "")
	s := a.Spell
	for _, w := range []string{"Wails", "lifed", "Wails", " CalDAV "} {
		if err := s.AddWord(w); err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range []string{"", "two words", "#tag", strings.Repeat("x", MaxWord+1), "a\tb"} {
		if err := s.AddWord(w); err == nil {
			t.Errorf("took %q", w)
		}
	}
	if ws := must[[]string](t)(s.Words()); strings.Join(ws, ",") != "CalDAV,Wails,lifed" {
		t.Fatalf("words %v", ws)
	}
	if err := s.RemoveWord("Wails"); err != nil {
		t.Fatal(err)
	}
	// Edited by hand: comments and blank lines are skipped.
	b, _ := os.ReadFile(s.wordsFile())
	os.WriteFile(s.wordsFile(), append(b, []byte("\n# mine\nkubectl\n\n")...), 0o644)
	if ws := must[[]string](t)(s.Words()); strings.Join(ws, ",") != "CalDAV,kubectl,lifed" {
		t.Fatalf("words after edit %v", ws)
	}
	if st := must[*SpellSettings](t)(s.Settings()); st.Language != "en" || len(st.Words) != 3 {
		t.Errorf("settings %+v", st)
	}
}
