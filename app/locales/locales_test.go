package locales

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"life/core/model"
)

func TestT(t *testing.T) {
	catalogs = map[string]Catalog{
		"en": {"hi": {Text: "Hello {name}"}, "tasks": {Forms: map[string]string{"one": "{n} task", "other": "{n} tasks"}},
			"only.en": {Text: "English"}},
		"fr": {"hi": {Text: "Bonjour {name}"}, "tasks": {Forms: map[string]string{"one": "{n} tâche", "many": "{n} de tâches", "other": "{n} tâches"}}},
	}
	loadOnce.Do(func() {})
	t.Cleanup(func() { loadOnce = sync.Once{}; catalogs = nil })
	for _, c := range []struct {
		lang, key string
		args      []any
		want      string
	}{
		{"fr", "hi", []any{"name", "Ana"}, "Bonjour Ana"},
		{"en", "hi", nil, "Hello {name}"},
		{"fr", "tasks", []any{"n", 0}, "0 tâche"}, // French: 0 is one
		{"fr", "tasks", []any{"n", 1}, "1 tâche"},
		{"fr", "tasks", []any{"n", 2}, "2 tâches"},
		{"en", "tasks", []any{"n", 0}, "0 tasks"},
		{"en", "tasks", []any{"n", 1}, "1 task"},
		{"en", "tasks", []any{"n", int64(21)}, "21 tasks"},
		{"en", "tasks", []any{"n", "x"}, "x tasks"},
		{"fr", "only.en", nil, "English"},
		{"de", "hi", []any{"name", "Bo"}, "Hello Bo"},
		{"fr", "missing.key", nil, "missing.key"},
	} {
		if got := T(c.lang, c.key, c.args...); got != c.want {
			t.Errorf("T(%s, %s, %v) = %q, want %q", c.lang, c.key, c.args, got, c.want)
		}
	}
}

func TestMatchAndBase(t *testing.T) {
	for in, want := range map[string]string{"fr_BE.UTF-8": "fr", "fr-CA": "fr", "pt-BR": "pt", "C": "", "POSIX": "", "": "", "en_US.UTF-8@euro": "en"} {
		if got := Base(in); got != want {
			t.Errorf("Base(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Match("de-DE", "fr-BE", "en"); got != "fr" {
		t.Errorf("Match = %q", got)
	}
	if got := Match("de", "C"); got != "en" {
		t.Errorf("Match none = %q", got)
	}
	if langs := Languages(); len(langs) < 2 || langs[0] != (Language{"en", "English"}) {
		t.Errorf("Languages = %v", langs)
	}
}

func TestFill(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"{a} and {b}", "1 and {b}"}, {"no braces", "no braces"}, {"open { only", "open { only"}, {"{a}{a}", "11"},
	} {
		if got := Fill(c.in, map[string]string{"a": "1"}); got != c.want {
			t.Errorf("Fill(%q) = %q", c.in, got)
		}
	}
}

// TestCatalogs checks every language against English: the same keys,
// plural forms where English has them, the same placeholders.
func TestCatalogs(t *testing.T) {
	cs, err := Catalogs()
	if err != nil {
		t.Fatal(err)
	}
	en := cs[Source]
	if en == nil || en["language.name"].Text == "" {
		t.Fatal("en.json without language.name")
	}
	for code, c := range cs {
		if c["language.name"].Text == "" {
			t.Errorf("%s.json: no language.name", code)
		}
		for key, m := range en {
			tm, ok := c[key]
			if !ok {
				t.Errorf("%s.json: %s missing", code, key)
				continue
			}
			if (m.Forms == nil) != (tm.Forms == nil) {
				t.Errorf("%s.json: %s: plural forms in one language only", code, key)
			}
			if !slices.Equal(Placeholders(m), Placeholders(tm)) && key != "language.name" {
				t.Errorf("%s.json: %s: placeholders %v, English has %v", code, key, Placeholders(tm), Placeholders(m))
			}
		}
		for key := range c {
			if _, ok := en[key]; !ok {
				t.Errorf("%s.json: %s is not in en.json", code, key)
			}
		}
	}
}

// TestTypeNames: every item type has a name and a plural for lists.
func TestTypeNames(t *testing.T) {
	cs, _ := Catalogs()
	for _, typ := range model.ItemTypes {
		for _, k := range []string{"type." + string(typ), "types." + string(typ)} {
			if cs[Source][k].Text == "" {
				t.Errorf("en.json: no %s", k)
			}
		}
	}
}

// The code that uses the catalogs: the Go services and the frontend.
var codeDirs = []string{"../services", "../wails", "../wails/frontend/src"}

// dynamicRe finds "i18n: prefix.*" comments: keys the code builds.
var dynamicRe = regexp.MustCompile(`i18n: ([a-z0-9_.]+)\.\*`)

// usedRe finds keys passed to the translators: T(lang, "key"), T("key")
// and t("key") in Go, t('key') in TypeScript and Svelte.
var usedRe = regexp.MustCompile(`(?:\b(?:[Tt]|fail)\((?:[^,()"']+, )?["'])([a-z0-9_]+(?:\.[a-z0-9_]+)+)["']`)

// TestKeysUsed checks that every key of en.json appears in the code, and
// that every key the code translates is in en.json.
func TestKeysUsed(t *testing.T) {
	cs, err := Catalogs()
	if err != nil {
		t.Fatal(err)
	}
	var code strings.Builder
	for _, dir := range codeDirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				switch d.Name() {
				case "node_modules", "bindings", "build", "bin", "dist", "frontend":
					if path != dir {
						return filepath.SkipDir
					}
				}
				return nil
			}
			ext := filepath.Ext(path)
			if (ext != ".go" && ext != ".ts" && ext != ".svelte") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			code.Write(b)
			code.WriteByte('\n')
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	src := code.String()
	var dynamic []string
	for _, m := range dynamicRe.FindAllStringSubmatch(src, -1) {
		dynamic = append(dynamic, m[1]+".")
	}
	for key := range cs[Source] {
		if key == "language.name" || strings.Contains(src, `'`+key+`'`) || strings.Contains(src, `"`+key+`"`) {
			continue
		}
		if slices.ContainsFunc(dynamic, func(p string) bool { return strings.HasPrefix(key, p) }) {
			continue
		}
		t.Errorf("en.json: %s is not used", key)
	}
	for _, m := range usedRe.FindAllStringSubmatch(src, -1) {
		if _, ok := cs[Source][m[1]]; !ok {
			t.Errorf("%s is used but not in en.json", m[1])
		}
	}
}

// TestCanonical keeps the files sorted by key with two-space indents, so
// a language's file and English line up and diffs stay small.
func TestCanonical(t *testing.T) {
	names, _ := fs.Glob(files, "*.json")
	for _, name := range names {
		b, _ := files.ReadFile(name)
		var v map[string]any
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(name, err)
		}
		var out bytes.Buffer
		enc := json.NewEncoder(&out)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(v); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out.Bytes(), b) {
			t.Errorf("%s is not sorted with two-space indents: run task i18n:fmt", name)
		}
	}
}
