// Package xdgapps reads the applications of a Linux desktop (decision 0096):
// the .desktop files of the XDG data directories (Desktop Entry
// Specification 1.5), their Exec lines and icons (Icon Theme
// Specification), so the app's palette can start them.
package xdgapps

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// App is an application the palette offers.
type App struct {
	ID          string   `json:"id"` // the desktop file ID: firefox.desktop, org.gnome.Nautilus.desktop
	Name        string   `json:"name"`
	GenericName string   `json:"generic_name,omitempty"`
	Comment     string   `json:"comment,omitempty"`
	Keywords    []string `json:"keywords,omitempty"`
	Icon        string   `json:"-"` // a name of the icon theme, or a path
	Exec        string   `json:"-"`
	Path        string   `json:"-"` // the working directory; "" = home
	Terminal    bool     `json:"terminal,omitempty"`
	File        string   `json:"-"` // the .desktop file
}

// Entry is the [Desktop Entry] group of a .desktop file: its keys, the
// localised ones as key[locale].
type Entry map[string]string

// ParseEntry reads the [Desktop Entry] group of a .desktop file.
func ParseEntry(text string) (Entry, error) {
	e := Entry{}
	in := false
	found := false
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			in = line == "[Desktop Entry]"
			found = found || in
			continue
		}
		if !in {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if _, dup := e[k]; !dup { // the first wins
			e[k] = strings.TrimSpace(v)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New("no [Desktop Entry] group")
	}
	return e, nil
}

// Localized returns key in the best of locales ("fr_BE.UTF-8@euro" tries
// fr_BE@euro, fr_BE, fr@euro, fr), else the plain value.
func (e Entry) Localized(key, locale string) string {
	for _, l := range localeKeys(locale) {
		if v, ok := e[key+"["+l+"]"]; ok && v != "" {
			return unescape(v)
		}
	}
	return unescape(e[key])
}

func localeKeys(locale string) []string {
	if locale == "" || locale == "C" || locale == "POSIX" {
		return nil
	}
	mod := ""
	if i := strings.IndexByte(locale, '@'); i >= 0 {
		locale, mod = locale[:i], locale[i:]
	}
	if i := strings.IndexByte(locale, '.'); i >= 0 {
		locale = locale[:i]
	}
	lang, country, _ := strings.Cut(locale, "_")
	var out []string
	if country != "" {
		if mod != "" {
			out = append(out, lang+"_"+country+mod)
		}
		out = append(out, lang+"_"+country)
	}
	if mod != "" {
		out = append(out, lang+mod)
	}
	return append(out, lang)
}

// unescape reads a string value: \s \n \t \r \\.
func unescape(v string) string {
	if !strings.Contains(v, `\`) {
		return v
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] != '\\' || i+1 == len(v) {
			b.WriteByte(v[i])
			continue
		}
		i++
		switch v[i] {
		case 's':
			b.WriteByte(' ')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		default:
			b.WriteByte(v[i])
		}
	}
	return b.String()
}

// list reads a list value: items separated by ;, \; inside one.
func list(v string) []string {
	var out []string
	var cur strings.Builder
	for i := 0; i < len(v); i++ {
		switch {
		case v[i] == '\\' && i+1 < len(v) && v[i+1] == ';':
			cur.WriteByte(';')
			i++
		case v[i] == ';':
			if s := strings.TrimSpace(cur.String()); s != "" {
				out = append(out, unescape(s))
			}
			cur.Reset()
		default:
			cur.WriteByte(v[i])
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		out = append(out, unescape(s))
	}
	return out
}

// Env is what decides whether an application is shown here.
type Env struct {
	Locale   string   // LC_ALL, LC_MESSAGES or LANG
	Desktops []string // XDG_CURRENT_DESKTOP, split on ":"
	// LookPath finds a program (TryExec); nil = all are found.
	LookPath func(string) (string, error)
}

// FromEntry makes an App of an entry; ok is false when it is not one to
// show: not an application, hidden, NoDisplay, not for this desktop,
// TryExec missing, no Exec.
func FromEntry(id string, e Entry, env Env) (App, bool) {
	if e["Type"] != "Application" || e["Hidden"] == "true" || e["NoDisplay"] == "true" || e["Exec"] == "" {
		return App{}, false
	}
	if only := list(e["OnlyShowIn"]); len(only) > 0 && !overlaps(only, env.Desktops) {
		return App{}, false
	}
	if overlaps(list(e["NotShowIn"]), env.Desktops) {
		return App{}, false
	}
	if t := e["TryExec"]; t != "" && env.LookPath != nil {
		if _, err := env.LookPath(unescape(t)); err != nil {
			return App{}, false
		}
	}
	a := App{
		ID:          id,
		Name:        e.Localized("Name", env.Locale),
		GenericName: e.Localized("GenericName", env.Locale),
		Comment:     e.Localized("Comment", env.Locale),
		Keywords:    list(e.Localized("Keywords", env.Locale)),
		Icon:        unescape(e["Icon"]),
		Exec:        e["Exec"],
		Path:        unescape(e["Path"]),
		Terminal:    e["Terminal"] == "true",
	}
	if a.Name == "" {
		return App{}, false
	}
	return a, true
}

func overlaps(a, b []string) bool {
	for _, x := range a {
		if slices.ContainsFunc(b, func(y string) bool { return strings.EqualFold(x, y) }) {
			return true
		}
	}
	return false
}

// ApplicationDirs are the applications folders of the XDG data
// directories, the most important first: $XDG_DATA_HOME (~/.local/share),
// then $XDG_DATA_DIRS (/usr/local/share:/usr/share).
func ApplicationDirs(getenv func(string) string) []string {
	return dataSubdirs(getenv, "applications")
}

// DataDirs are the XDG data directories, the most important first.
func DataDirs(getenv func(string) string) []string {
	// XDG paths are slash paths; filepath.IsAbs alone refuses them on Windows.
	abs := func(d string) bool { return d != "" && (path.IsAbs(d) || filepath.IsAbs(d)) }
	var out []string
	if home := getenv("XDG_DATA_HOME"); abs(home) {
		out = append(out, home)
	} else if h := getenv("HOME"); home == "" && abs(h) {
		out = append(out, filepath.Join(h, ".local", "share"))
	}
	dirs := getenv("XDG_DATA_DIRS")
	if dirs == "" {
		dirs = "/usr/local/share:/usr/share"
	}
	for _, d := range strings.Split(dirs, ":") {
		if abs(d) && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

func dataSubdirs(getenv func(string) string, sub string) []string {
	var out []string
	for _, d := range DataDirs(getenv) {
		out = append(out, filepath.Join(d, sub))
	}
	return out
}

// langOf turns a POSIX locale (fr_BE.UTF-8@euro) into a language tag (fr-BE).
func langOf(locale string) string {
	if i := strings.IndexAny(locale, ".@"); i >= 0 {
		locale = locale[:i]
	}
	if locale == "C" || locale == "POSIX" {
		return "und"
	}
	return strings.ReplaceAll(locale, "_", "-")
}

// Scan reads the applications of dirs (ApplicationDirs): a desktop file
// ID found in an earlier directory hides the later ones, even when that
// one is hidden (that is how a user hides a system application). Sorted by
// name.
func Scan(dirs []string, env Env) []App {
	seen := map[string]bool{}
	var out []App
	for _, dir := range dirs {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if path == dir {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".desktop") {
				return nil
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return nil
			}
			id := strings.ReplaceAll(filepath.ToSlash(rel), "/", "-")
			if seen[id] {
				return nil
			}
			seen[id] = true
			b, err := os.ReadFile(path)
			if err != nil || len(b) > 1<<20 {
				return nil
			}
			e, err := ParseEntry(string(b))
			if err != nil {
				return nil
			}
			if a, ok := FromEntry(id, e, env); ok {
				a.File = path
				out = append(out, a)
			}
			return nil
		})
	}
	col := collate.New(language.Make(langOf(env.Locale)), collate.IgnoreCase)
	slices.SortStableFunc(out, func(a, b App) int { return col.CompareString(a.Name, b.Name) })
	return out
}

// Command splits an Exec value into the program and its arguments, with
// the field codes expanded for a start without files: %f %F %u %U and the
// deprecated ones are dropped, %i is --icon <Icon>, %c the name, %k the
// desktop file, %% a %.
func Command(a App) ([]string, error) {
	args, err := splitExec(unescape(a.Exec))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, arg := range args {
		switch arg {
		case "%f", "%F", "%u", "%U", "%d", "%D", "%n", "%N", "%v", "%m":
			continue
		case "%i":
			if a.Icon != "" {
				out = append(out, "--icon", a.Icon)
			}
			continue
		}
		var b strings.Builder
		for i := 0; i < len(arg); i++ {
			if arg[i] != '%' || i+1 == len(arg) {
				b.WriteByte(arg[i])
				continue
			}
			i++
			switch arg[i] {
			case '%':
				b.WriteByte('%')
			case 'c':
				b.WriteString(a.Name)
			case 'k':
				b.WriteString(a.File)
			default: // a file code inside an argument, or an unknown one: dropped
			}
		}
		out = append(out, b.String())
	}
	if len(out) == 0 || out[0] == "" {
		return nil, fmt.Errorf("%s: no program in Exec", a.ID)
	}
	return out, nil
}

// splitExec splits an Exec line into arguments: spaces separate them,
// double quotes group, and inside quotes \" \` \$ \\ escape.
func splitExec(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	in, has := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case in && c == '\\' && i+1 < len(s) && strings.IndexByte("\"`$\\", s[i+1]) >= 0:
			cur.WriteByte(s[i+1])
			i++
		case c == '"':
			in, has = !in, true
		case !in && (c == ' ' || c == '\t'):
			if has || cur.Len() > 0 {
				out = append(out, cur.String())
			}
			cur.Reset()
			has = false
		default:
			cur.WriteByte(c)
		}
	}
	if in {
		return nil, errors.New("unclosed quote in Exec")
	}
	if has || cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out, nil
}
