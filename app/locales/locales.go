// Package locales holds the apps' translations (decision 0097): one JSON
// file per language, en.json the source, shared by the Go services and the
// frontend. A key names a text ("settings.appearance.title"); its value is
// the text, or for a count an object of plural forms ({"one": "{n} task",
// "other": "{n} tasks"}, the forms of CLDR: zero, one, two, few, many,
// other). {name} in a text is a placeholder.
//
// The life CLI and lifed are not translated: scripts read their output.
package locales

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
)

//go:embed *.json
var files embed.FS

// Source is the language every other one is translated from.
const Source = "en"

// Message is a text, or the plural forms of one.
type Message struct {
	Text  string
	Forms map[string]string // CLDR form → text; nil for a plain text
}

// UnmarshalJSON takes a string or an object of plural forms.
func (m *Message) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '{' {
		m.Text = ""
		if err := json.Unmarshal(b, &m.Forms); err != nil {
			return err
		}
		if _, ok := m.Forms["other"]; !ok {
			return fmt.Errorf("plural forms without \"other\"")
		}
		return nil
	}
	m.Forms = nil
	return json.Unmarshal(b, &m.Text)
}

// Catalog is one language's messages.
type Catalog map[string]Message

// Language is a language the apps speak.
type Language struct {
	Code string `json:"code"` // en, fr
	Name string `json:"name"` // in that language: English, Français
}

var (
	loadOnce sync.Once
	catalogs map[string]Catalog
	loadErr  error
)

func load() {
	catalogs = map[string]Catalog{}
	names, _ := fs.Glob(files, "*.json")
	for _, name := range names {
		b, err := files.ReadFile(name)
		if err != nil {
			loadErr = err
			return
		}
		var c Catalog
		if err := json.Unmarshal(b, &c); err != nil {
			loadErr = fmt.Errorf("%s: %w", name, err)
			return
		}
		catalogs[strings.TrimSuffix(name, ".json")] = c
	}
}

// Catalogs returns every language's catalog, by code.
func Catalogs() (map[string]Catalog, error) {
	loadOnce.Do(load)
	return catalogs, loadErr
}

// Languages lists the languages, English first, then by code.
func Languages() []Language {
	cs, _ := Catalogs()
	var out []Language
	for code, c := range cs {
		out = append(out, Language{Code: code, Name: c["language.name"].Text})
	}
	slices.SortFunc(out, func(a, b Language) int {
		if (a.Code == Source) != (b.Code == Source) {
			if a.Code == Source {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Code, b.Code)
	})
	return out
}

// Match picks the language for the preferred ones, in order ("fr-BE",
// "fr_BE.UTF-8", "de"): the first whose language the apps speak; English
// when none.
func Match(preferred ...string) string {
	cs, _ := Catalogs()
	for _, p := range preferred {
		base := Base(p)
		if _, ok := cs[base]; ok && base != "" {
			return base
		}
	}
	return Source
}

// Base is the language of a tag or POSIX locale: "fr_BE.UTF-8" → "fr",
// "pt-BR" → "pt"; "" for C, POSIX or nothing.
func Base(tag string) string {
	if i := strings.IndexAny(tag, ".@"); i >= 0 {
		tag = tag[:i]
	}
	if i := strings.IndexAny(tag, "_-"); i >= 0 {
		tag = tag[:i]
	}
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "c" || tag == "posix" {
		return ""
	}
	return tag
}

// T translates key into lang, with args as name, value pairs: T("fr",
// "notify.conflicts", "n", 3). A message with plural forms takes its form
// from the argument n. A key missing in lang comes in English; a key
// missing in English is returned as it is.
func T(lang, key string, args ...any) string {
	cs, _ := Catalogs()
	m, ok := cs[lang][key]
	if !ok {
		lang = Source
		if m, ok = cs[Source][key]; !ok {
			return key
		}
	}
	vars := map[string]string{}
	var n any
	for i := 0; i+1 < len(args); i += 2 {
		name, _ := args[i].(string)
		vars[name] = fmt.Sprint(args[i+1])
		if name == "n" {
			n = args[i+1]
		}
	}
	text := m.Text
	if m.Forms != nil {
		text = m.Forms[PluralForm(lang, n)]
		if text == "" {
			text = m.Forms["other"]
		}
	}
	return Fill(text, vars)
}

// PluralForm is the CLDR plural form of the count n in lang: one, other…
// A count that is not an integer is "other".
func PluralForm(lang string, n any) string {
	var i int
	switch v := n.(type) {
	case int:
		i = v
	case int64:
		i = int(v)
	case uint:
		i = int(v)
	default:
		return "other"
	}
	if i < 0 {
		i = -i
	}
	switch plural.Cardinal.MatchPlural(language.Make(lang), i, 0, 0, 0, 0) {
	case plural.Zero:
		return "zero"
	case plural.One:
		return "one"
	case plural.Two:
		return "two"
	case plural.Few:
		return "few"
	case plural.Many:
		return "many"
	}
	return "other"
}

// Fill puts vars in text's {name} placeholders; an unknown one stays.
func Fill(text string, vars map[string]string) string {
	if !strings.Contains(text, "{") {
		return text
	}
	var b strings.Builder
	for {
		i := strings.IndexByte(text, '{')
		if i < 0 {
			break
		}
		j := strings.IndexByte(text[i:], '}')
		if j < 0 {
			break
		}
		name := text[i+1 : i+j]
		b.WriteString(text[:i])
		if v, ok := vars[name]; ok {
			b.WriteString(v)
		} else {
			b.WriteString(text[i : i+j+1])
		}
		text = text[i+j+1:]
	}
	b.WriteString(text)
	return b.String()
}

// Placeholders lists the names of a message's {placeholders}, sorted,
// from all its forms.
func Placeholders(m Message) []string {
	texts := []string{m.Text}
	for _, t := range m.Forms {
		texts = append(texts, t)
	}
	var out []string
	for _, t := range texts {
		for {
			i := strings.IndexByte(t, '{')
			if i < 0 {
				break
			}
			j := strings.IndexByte(t[i:], '}')
			if j < 0 {
				break
			}
			out = append(out, t[i+1:i+j])
			t = t[i+j+1:]
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
