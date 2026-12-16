package xdgapps

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// Icons finds application icons in icon themes (Icon Theme Specification):
// the user's theme, the themes it inherits, hicolor, then pixmaps. It
// remembers what it found.
type Icons struct {
	Bases []string // the folders that hold themes: ~/.icons, <data dir>/icons
	Theme string   // the user's theme; "" = hicolor only
	// Pixmaps are the folders searched last (/usr/share/pixmaps).
	Pixmaps []string
	// Size is the size wanted, in pixels; 0 = 48.
	Size int

	mu     sync.Mutex
	themes map[string]*theme
	found  map[string]string
}

type themeDir struct {
	path      string
	size      int
	min, max  int
	scalable  bool
	threshold int
}

type theme struct {
	inherits []string
	dirs     []themeDir
}

// IconsFor makes Icons from the environment: data directories and the
// theme the desktop settings name (GTK's settings.ini, KDE's kdeglobals).
func IconsFor(getenv func(string) string) *Icons {
	home := getenv("HOME")
	var bases []string
	if home != "" {
		bases = append(bases, filepath.Join(home, ".icons"))
	}
	var pix []string
	for _, d := range DataDirs(getenv) {
		bases = append(bases, filepath.Join(d, "icons"))
		pix = append(pix, filepath.Join(d, "pixmaps"))
	}
	return &Icons{Bases: bases, Theme: themeName(getenv), Pixmaps: pix}
}

// themeName reads the icon theme of GTK (gtk-4.0 or gtk-3.0 settings.ini)
// or KDE (kdeglobals [Icons] Theme); "" when none says.
func themeName(getenv func(string) string) string {
	cfg := getenv("XDG_CONFIG_HOME")
	if cfg == "" && getenv("HOME") != "" {
		cfg = filepath.Join(getenv("HOME"), ".config")
	}
	if cfg == "" {
		return ""
	}
	for _, f := range []struct{ file, group, key string }{
		{filepath.Join(cfg, "gtk-4.0", "settings.ini"), "Settings", "gtk-icon-theme-name"},
		{filepath.Join(cfg, "gtk-3.0", "settings.ini"), "Settings", "gtk-icon-theme-name"},
		{filepath.Join(cfg, "kdeglobals"), "Icons", "Theme"},
	} {
		if v := iniValue(f.file, f.group, f.key); v != "" {
			return strings.Trim(v, `"'`)
		}
	}
	return ""
}

// iniValue reads key in [group] of an ini file; "" when missing.
func iniValue(file, group, key string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	in := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			in = line == "["+group+"]"
			continue
		}
		if k, v, ok := strings.Cut(line, "="); in && ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Find returns the file of icon name (a theme name, or the path of an SVG
// or PNG file); "" when there is none.
func (ic *Icons) Find(name string) string {
	if name == "" {
		return ""
	}
	if filepath.IsAbs(name) {
		if ext := strings.ToLower(filepath.Ext(name)); ext != ".svg" && ext != ".png" {
			return ""
		}
		if st, err := os.Stat(name); err == nil && st.Mode().IsRegular() {
			return name
		}
		return ""
	}
	if strings.ContainsAny(name, `/\`) {
		return ""
	}
	ic.mu.Lock()
	defer ic.mu.Unlock()
	if ic.found == nil {
		ic.found = map[string]string{}
		ic.themes = map[string]*theme{}
	}
	if f, ok := ic.found[name]; ok {
		return f
	}
	f := ic.find(name)
	ic.found[name] = f
	return f
}

func (ic *Icons) find(name string) string {
	seen := map[string]bool{}
	var order []string
	var add func(t string)
	add = func(t string) {
		if t == "" || seen[t] || len(order) > 16 {
			return
		}
		seen[t] = true
		order = append(order, t)
		for _, p := range ic.theme(t).inherits {
			add(p)
		}
	}
	add(ic.Theme)
	add("hicolor")
	for _, t := range order {
		if f := ic.inTheme(t, name); f != "" {
			return f
		}
	}
	for _, d := range ic.Pixmaps {
		for _, ext := range []string{".svg", ".png"} {
			p := filepath.Join(d, name+ext)
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
				return p
			}
		}
	}
	return ""
}

// theme reads a theme's index.theme, from the first base that has it.
func (ic *Icons) theme(name string) *theme {
	if t, ok := ic.themes[name]; ok {
		return t
	}
	t := &theme{}
	ic.themes[name] = t
	for _, b := range ic.Bases {
		if parseIndex(filepath.Join(b, name, "index.theme"), t) {
			break
		}
	}
	return t
}

// parseIndex reads index.theme into t; false when it cannot be read.
func parseIndex(file string, t *theme) bool {
	b, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	groups := map[string]map[string]string{}
	var cur map[string]string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			cur = map[string]string{}
			groups[line[1:len(line)-1]] = cur
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && cur != nil {
			cur[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	head := groups["Icon Theme"]
	if head == nil {
		return false
	}
	t.inherits = list(strings.ReplaceAll(head["Inherits"], ",", ";"))
	for _, d := range list(strings.ReplaceAll(head["Directories"], ",", ";")) {
		g := groups[d]
		if g == nil {
			continue
		}
		size, _ := strconv.Atoi(g["Size"])
		if size <= 0 {
			continue
		}
		scale, _ := strconv.Atoi(g["Scale"])
		if scale > 1 {
			continue // the 2x folders: the 1x ones are enough here
		}
		td := themeDir{path: d, size: size, min: size, max: size, threshold: 2}
		if v, err := strconv.Atoi(g["MinSize"]); err == nil {
			td.min = v
		}
		if v, err := strconv.Atoi(g["MaxSize"]); err == nil {
			td.max = v
		}
		if v, err := strconv.Atoi(g["Threshold"]); err == nil {
			td.threshold = v
		}
		td.scalable = g["Type"] == "Scalable"
		t.dirs = append(t.dirs, td)
	}
	return true
}

// distance is how far a folder's icons are from size (0 = they fit).
func (d themeDir) distance(size int) int {
	switch {
	case d.scalable:
		if size < d.min {
			return d.min - size
		}
		if size > d.max {
			return size - d.max
		}
		return 0
	case d.size < size:
		return size - d.size
	default:
		return d.size - size
	}
}

// inTheme looks for name in one theme: the folder closest to the size
// wanted, in any base that has the theme.
func (ic *Icons) inTheme(themeName, name string) string {
	size := ic.Size
	if size == 0 {
		size = 48
	}
	best, bestD := "", int(^uint(0)>>1)
	for _, d := range ic.theme(themeName).dirs {
		dist := d.distance(size)
		if dist >= bestD {
			continue
		}
		for _, b := range ic.Bases {
			for _, ext := range []string{".svg", ".png"} {
				p := filepath.Join(b, themeName, d.path, name+ext)
				if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
					best, bestD = p, dist
					break
				}
			}
			if best != "" && bestD == dist {
				break
			}
		}
	}
	return best
}
