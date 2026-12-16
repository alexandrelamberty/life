package services

import (
	"bytes"
	"compress/gzip"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"

	"life/core/config"
	"life/core/model"
)

// Spell checking (decision 0094): the desktop app's editor checks words
// with Hunspell, in WebAssembly in the frontend. This service finds the
// dictionaries (yours, the system's, the bundled English one), hands them
// over in UTF-8, and keeps your own words.

//go:embed dictionaries/en_US.aff dictionaries/en_US.dic.gz dictionaries/en_US.license
var bundledDicts embed.FS

// Where a dictionary comes from, in the order they win.
const (
	DictYours   = "yours"   // the dictionaries folder of the config directory
	DictSystem  = "system"  // /usr/share/hunspell and the like (Linux)
	DictBundled = "bundled" // English (SCOWL, en_US), in the app
)

// bundledLang is the bundled dictionary's language.
const bundledLang = "en_US"

// MaxDictionary is the largest .aff or .dic file taken (Hungarian, the
// largest LibreOffice dictionary, is about 9 MB).
const MaxDictionary = 32 << 20

// MaxWord is the longest word of your list, in bytes.
const MaxWord = 100

// SystemDictionaryDirs are where Linux distributions put Hunspell
// dictionaries.
var SystemDictionaryDirs = []string{"/usr/share/hunspell", "/usr/share/myspell", "/usr/share/myspell/dicts"}

// SpellService serves dictionaries and your words to the editor.
type SpellService struct{ a *App }

// Dictionary is a dictionary the editor can use.
type Dictionary struct {
	Lang   string `json:"lang"`   // the file's name: en_US, fr, de_CH_frami
	Source string `json:"source"` // yours, system, bundled
	Path   string `json:"path,omitempty"`
}

// DictionaryFiles are a dictionary's two files, in UTF-8 (SET UTF-8).
type DictionaryFiles struct {
	Lang string `json:"lang"`
	Aff  string `json:"aff"`
	Dic  string `json:"dic"`
}

// SpellSettings are what the editor needs to check spelling.
type SpellSettings struct {
	Enabled  bool     `json:"enabled"`  // app.spell.enabled
	Language string   `json:"language"` // app.spell.language, or "en"
	Words    []string `json:"words"`    // yours
}

// License is the bundled English dictionary's licence text (SCOWL), for
// About.
func (s *SpellService) License() string {
	b, _ := bundledDicts.ReadFile("dictionaries/en_US.license")
	return string(b)
}

// Folder is where your dictionaries go: <config dir>/dictionaries.
func (s *SpellService) Folder() string {
	return filepath.Join(s.a.c.Cfg.Paths.ConfigDir, "dictionaries")
}

func (s *SpellService) wordsFile() string {
	return filepath.Join(s.a.c.Cfg.Paths.ConfigDir, "words.txt")
}

func (s *SpellService) systemDirs() []string {
	if s.a.opts.SpellDirs != nil {
		return s.a.opts.SpellDirs
	}
	if runtime.GOOS == "linux" && !s.a.opts.Platform.Mobile {
		return SystemDictionaryDirs
	}
	return nil
}

// Settings returns whether spell checking is on, the default language and
// your words.
func (s *SpellService) Settings() (*SpellSettings, error) {
	sp := s.a.c.Config().Config.App.Spell
	words, err := s.Words()
	if err != nil {
		return nil, err
	}
	lang := sp.Language
	if lang == "" {
		lang = config.DefaultSpellLanguage
	}
	return &SpellSettings{Enabled: sp.Enabled, Language: lang, Words: words}, nil
}

// Dictionaries lists the dictionaries there are, one per language: yours
// before the system's before the bundled one, then by language.
func (s *SpellService) Dictionaries() ([]Dictionary, error) {
	seen := map[string]bool{}
	var out []Dictionary
	add := func(dir, source string) {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range ents {
			lang, ok := strings.CutSuffix(e.Name(), ".aff")
			if !ok || !config.ValidSpellLanguage(lang) || seen[strings.ToLower(lang)] {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, lang+".dic")); err != nil {
				continue
			}
			seen[strings.ToLower(lang)] = true
			out = append(out, Dictionary{Lang: lang, Source: source, Path: filepath.Join(dir, lang+".aff")})
		}
	}
	add(s.Folder(), DictYours)
	for _, d := range s.systemDirs() {
		add(d, DictSystem)
	}
	if !seen[strings.ToLower(bundledLang)] {
		out = append(out, Dictionary{Lang: bundledLang, Source: DictBundled})
	}
	rank := map[string]int{DictYours: 0, DictSystem: 1, DictBundled: 2}
	slices.SortStableFunc(out, func(a, b Dictionary) int {
		if r := rank[a.Source] - rank[b.Source]; r != 0 {
			return r
		}
		return strings.Compare(a.Lang, b.Lang)
	})
	return out, nil
}

// pickDictionary chooses the dictionary of lang among ds (in the order of
// Dictionaries): the same name, else the first whose name starts with
// lang and _; for a language alone, its main country first (fr_FR, de_DE)
// and American English for en. ok is false when none fits.
func pickDictionary(ds []Dictionary, lang string) (Dictionary, bool) {
	norm := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, "-", "_")) }
	l := norm(lang)
	for _, d := range ds {
		if norm(d.Lang) == l {
			return d, true
		}
	}
	main := l + "_" + l
	if l == "en" {
		main = "en_us"
	}
	var first *Dictionary
	for i, d := range ds {
		n := norm(d.Lang)
		if n == main || strings.HasPrefix(n, main+"_") {
			return d, true
		}
		if first == nil && strings.HasPrefix(n, l+"_") {
			first = &ds[i]
		}
	}
	if first != nil {
		return *first, true
	}
	return Dictionary{}, false
}

// Resolve names the dictionary that checks lang ("" = the default
// language); "" when there is none.
func (s *SpellService) Resolve(lang string) (string, error) {
	d, ok, err := s.resolve(lang)
	if err != nil || !ok {
		return "", err
	}
	return d.Lang, nil
}

func (s *SpellService) resolve(lang string) (Dictionary, bool, error) {
	if lang == "" {
		lang = s.a.c.Config().Config.App.Spell.Language
	}
	if lang == "" {
		lang = config.DefaultSpellLanguage
	}
	ds, err := s.Dictionaries()
	if err != nil {
		return Dictionary{}, false, err
	}
	d, ok := pickDictionary(ds, lang)
	return d, ok, nil
}

// Load returns the files of the dictionary that checks lang ("" = the
// default language), in UTF-8. Not found when no dictionary fits.
func (s *SpellService) Load(lang string) (*DictionaryFiles, error) {
	d, ok, err := s.resolve(lang)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, s.a.fail(nil, "spell.err.no_dict", "lang", lang)
	}
	var aff, dic []byte
	if d.Source == DictBundled {
		aff, _ = bundledDicts.ReadFile("dictionaries/en_US.aff")
		gz, _ := bundledDicts.ReadFile("dictionaries/en_US.dic.gz")
		r, err := gzip.NewReader(bytes.NewReader(gz))
		if err != nil {
			return nil, err
		}
		if dic, err = io.ReadAll(r); err != nil {
			return nil, err
		}
	} else {
		if aff, err = readLimited(d.Path); err != nil {
			return nil, err
		}
		if dic, err = readLimited(strings.TrimSuffix(d.Path, ".aff") + ".dic"); err != nil {
			return nil, err
		}
	}
	a, c, err := toUTF8(aff, dic)
	if err != nil {
		return nil, fmt.Errorf("dictionary %s: %w", d.Lang, err)
	}
	return &DictionaryFiles{Lang: d.Lang, Aff: a, Dic: c}, nil
}

func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxDictionary+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxDictionary {
		return nil, fmt.Errorf("%s: larger than %d MB", filepath.Base(path), MaxDictionary>>20)
	}
	return b, nil
}

// affEncoding reads the SET line of an .aff file; "" when there is none
// (Hunspell then reads ISO 8859-1).
func affEncoding(aff []byte) string {
	for line := range strings.SplitSeq(string(aff), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && f[0] == "SET" {
			return f[1]
		}
	}
	return ""
}

// encodingAliases are Hunspell's names that the WHATWG index (htmlindex)
// does not know.
var encodingAliases = map[string]string{
	"microsoft-cp1251": "windows-1251",
	"tis620-2533":      "tis-620",
	"iscii-devanagari": "",
}

// toUTF8 decodes an .aff and its .dic from the .aff's SET encoding and
// sets SET UTF-8: the frontend's Hunspell gets them as JavaScript strings.
func toUTF8(aff, dic []byte) (string, string, error) {
	aff = bytes.TrimPrefix(aff, []byte("\xef\xbb\xbf"))
	dic = bytes.TrimPrefix(dic, []byte("\xef\xbb\xbf"))
	enc := affEncoding(aff)
	name := strings.ToLower(enc)
	if name == "" {
		name = "iso-8859-1"
	}
	if a, ok := encodingAliases[name]; ok {
		name = a
	} else if rest, ok := strings.CutPrefix(name, "iso8859-"); ok {
		name = "iso-8859-" + rest
	}
	var a, d string
	switch {
	case name == "utf-8":
		if !utf8.Valid(dic) {
			return "", "", errNotUTF8
		}
		a, d = string(aff), string(dic)
	case name == "":
		return "", "", encodingError(enc)
	default:
		e, err := htmlindex.Get(name)
		if err != nil {
			return "", "", encodingError(enc)
		}
		ab, err := e.NewDecoder().Bytes(aff)
		if err != nil {
			return "", "", err
		}
		db, err := e.NewDecoder().Bytes(dic)
		if err != nil {
			return "", "", err
		}
		a, d = string(ab), string(db)
	}
	if enc == "" {
		return "SET UTF-8\n" + a, d, nil
	}
	lines := strings.Split(a, "\n")
	for i, l := range lines {
		if f := strings.Fields(l); len(f) >= 2 && f[0] == "SET" {
			lines[i] = "SET UTF-8"
			break
		}
	}
	return strings.Join(lines, "\n"), d, nil
}

// AddDictionary keeps a Hunspell dictionary in your folder, as lang.aff
// and lang.dic; it replaces one of that name. lang is the files' name
// (fr_FR, de_CH).
func (s *SpellService) AddDictionary(lang string, aff, dic []byte) (*Dictionary, error) {
	lang = strings.TrimSpace(lang)
	if lang == "" || !config.ValidSpellLanguage(lang) {
		return nil, &model.ValidationError{Field: "lang", Msg: s.a.t("spell.err.bad_name", "lang", lang)}
	}
	if len(aff) > MaxDictionary || len(dic) > MaxDictionary {
		return nil, &model.ValidationError{Field: "dic", Msg: s.a.t("spell.err.too_large", "mb", MaxDictionary>>20)}
	}
	if err := checkDic(dic); err != nil {
		return nil, &model.ValidationError{Field: "dic", Msg: s.a.t("spell.err.not_dic")}
	}
	if _, _, err := toUTF8(aff, dic); err != nil {
		msg := err.Error()
		var enc encodingError
		switch {
		case errors.Is(err, errNotUTF8):
			msg = s.a.t("spell.err.not_utf8")
		case errors.As(err, &enc):
			msg = s.a.t("spell.err.encoding", "encoding", string(enc))
		}
		return nil, &model.ValidationError{Field: "aff", Msg: msg}
	}
	dir := s.Folder()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	base := filepath.Join(dir, lang)
	if err := writeAtomic(base+".dic", dic); err != nil {
		return nil, err
	}
	if err := writeAtomic(base+".aff", aff); err != nil {
		return nil, err
	}
	s.a.log.Info("dictionary added", "lang", lang, "bytes", len(dic))
	return &Dictionary{Lang: lang, Source: DictYours, Path: base + ".aff"}, nil
}

// errNotUTF8: the .aff says UTF-8 and the .dic is not.
var errNotUTF8 = errors.New("the .dic file is not UTF-8, as the .aff says")

// encodingError: the .aff names an encoding Go cannot read.
type encodingError string

func (e encodingError) Error() string { return fmt.Sprintf("encoding %s is not supported", string(e)) }

// checkDic checks that dic looks like a Hunspell .dic: its first line is
// the number of words.
func checkDic(dic []byte) error {
	dic = bytes.TrimPrefix(dic, []byte("\xef\xbb\xbf"))
	first, _, _ := bytes.Cut(dic, []byte("\n"))
	first = bytes.TrimSpace(first)
	if len(first) == 0 {
		return errors.New("not a Hunspell .dic file: it must start with the number of words")
	}
	for _, c := range first {
		if c < '0' || c > '9' {
			return errors.New("not a Hunspell .dic file: it must start with the number of words")
		}
	}
	return nil
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// RemoveDictionary deletes one of your dictionaries.
func (s *SpellService) RemoveDictionary(lang string) error {
	if !config.ValidSpellLanguage(lang) || lang == "" {
		return s.a.fail(nil, "spell.err.not_yours", "lang", lang)
	}
	base := filepath.Join(s.Folder(), lang)
	if _, err := os.Stat(base + ".aff"); err != nil {
		return s.a.fail(nil, "spell.err.not_yours", "lang", lang)
	}
	if err := os.Remove(base + ".aff"); err != nil {
		return err
	}
	_ = os.Remove(base + ".dic")
	return nil
}

// Words returns your words (words.txt in the config directory), sorted.
// Lines starting with # are comments.
func (s *SpellService) Words() ([]string, error) {
	b, err := os.ReadFile(s.wordsFile())
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []string{}
	for line := range strings.SplitSeq(string(b), "\n") {
		w := strings.TrimSpace(line)
		if w == "" || strings.HasPrefix(w, "#") || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	slices.Sort(out)
	return out, nil
}

// validWord: one word, no spaces, at most MaxWord bytes.
func validWord(w string) error {
	if w == "" || len(w) > MaxWord || !utf8.ValidString(w) || strings.HasPrefix(w, "#") ||
		strings.IndexFunc(w, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return &model.ValidationError{Field: "word", Msg: fmt.Sprintf("%q is not a word", w)}
	}
	return nil
}

// AddWord adds a word to your list.
func (s *SpellService) AddWord(word string) error {
	word = strings.TrimSpace(word)
	if err := validWord(word); err != nil {
		return err
	}
	ws, err := s.Words()
	if err != nil {
		return err
	}
	if slices.Contains(ws, word) {
		return nil
	}
	return s.saveWords(append(ws, word))
}

// RemoveWord takes a word off your list.
func (s *SpellService) RemoveWord(word string) error {
	ws, err := s.Words()
	if err != nil {
		return err
	}
	i := slices.Index(ws, word)
	if i < 0 {
		return nil
	}
	return s.saveWords(slices.Delete(ws, i, i+1))
}

func (s *SpellService) saveWords(ws []string) error {
	slices.Sort(ws)
	if err := os.MkdirAll(filepath.Dir(s.wordsFile()), 0o755); err != nil {
		return err
	}
	text := "# Your words: the spell checker takes them as right (Life, decision 0094). One per line.\n" +
		strings.Join(ws, "\n") + "\n"
	return writeAtomic(s.wordsFile(), []byte(text))
}
