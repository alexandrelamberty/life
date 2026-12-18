package bookmarks

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Family is how a browser keeps its bookmarks.
type Family string

const (
	FamilyFirefox  Family = "firefox"  // places.sqlite
	FamilyChromium Family = "chromium" // a Bookmarks JSON file
)

// Browser is a browser Life can read (decision 0113).
type Browser struct {
	ID     string `json:"id"`   // firefox, chrome, chromium, brave, edge, vivaldi
	Name   string `json:"name"` // Firefox, Google Chrome…
	Family Family `json:"family"`
}

// Browsers are the browsers Life knows, in the order they are listed.
var Browsers = []Browser{
	{"firefox", "Firefox", FamilyFirefox},
	{"chrome", "Google Chrome", FamilyChromium},
	{"chromium", "Chromium", FamilyChromium},
	{"brave", "Brave", FamilyChromium},
	{"edge", "Microsoft Edge", FamilyChromium},
	{"vivaldi", "Vivaldi", FamilyChromium},
}

// BrowserByID returns the browser called id.
func BrowserByID(id string) (Browser, bool) {
	for _, b := range Browsers {
		if b.ID == id {
			return b, true
		}
	}
	return Browser{}, false
}

// Profile is one browser profile that has bookmarks.
type Profile struct {
	Browser Browser `json:"browser"`
	Name    string  `json:"name"`    // as the browser shows it: default-release, Person 1…
	Dir     string  `json:"dir"`     // the profile folder
	File    string  `json:"file"`    // places.sqlite or Bookmarks
	Default bool    `json:"default"` // the profile the browser starts with
	Install string  `json:"install"` // where it was found: system, flatpak, snap
}

// Env is where a user's browsers keep their profiles: the home folder and,
// on Windows, %APPDATA% and %LOCALAPPDATA%. OS is runtime.GOOS.
type Env struct {
	OS           string
	Home         string
	AppData      string
	LocalAppData string
	ConfigHome   string // $XDG_CONFIG_HOME; empty = ~/.config
}

// root is a folder a browser keeps its profiles in, and how it was installed.
type root struct {
	dir, install string
}

// roots lists the folders browser id may use on env's system (decision
// 0113): Linux packages (under $XDG_CONFIG_HOME, as the browsers read it),
// Flatpak and Snap, and Windows. macOS has no app,
// so none: a file can still be imported by its path.
func roots(env Env, id string) []root {
	h := func(p ...string) string { return filepath.Join(append([]string{env.Home}, p...)...) }
	cfg := func(p ...string) string { // $XDG_CONFIG_HOME, as the browsers read it
		base := env.ConfigHome
		if base == "" {
			base = filepath.Join(env.Home, ".config")
		}
		return filepath.Join(append([]string{base}, p...)...)
	}
	switch env.OS {
	case "linux", "freebsd", "openbsd", "netbsd":
		switch id {
		case "firefox":
			return []root{
				{h(".mozilla", "firefox"), "system"},
				{cfg("mozilla", "firefox"), "system"},
				{h(".var", "app", "org.mozilla.firefox", ".mozilla", "firefox"), "flatpak"},
				{h(".var", "app", "org.mozilla.firefox", "config", "mozilla", "firefox"), "flatpak"},
				{h("snap", "firefox", "common", ".mozilla", "firefox"), "snap"},
			}
		case "chrome":
			return []root{{cfg("google-chrome"), "system"},
				{h(".var", "app", "com.google.Chrome", "config", "google-chrome"), "flatpak"}}
		case "chromium":
			return []root{{cfg("chromium"), "system"},
				{h(".var", "app", "org.chromium.Chromium", "config", "chromium"), "flatpak"},
				{h("snap", "chromium", "common", "chromium"), "snap"}}
		case "brave":
			return []root{{cfg("BraveSoftware", "Brave-Browser"), "system"},
				{h(".var", "app", "com.brave.Browser", "config", "BraveSoftware", "Brave-Browser"), "flatpak"},
				{h("snap", "brave", "current", ".config", "BraveSoftware", "Brave-Browser"), "snap"}}
		case "edge":
			return []root{{cfg("microsoft-edge"), "system"},
				{h(".var", "app", "com.microsoft.Edge", "config", "microsoft-edge"), "flatpak"}}
		case "vivaldi":
			return []root{{cfg("vivaldi"), "system"},
				{h(".var", "app", "com.vivaldi.Vivaldi", "config", "vivaldi"), "flatpak"}}
		}
	case "windows":
		l := func(p ...string) string { return filepath.Join(append([]string{env.LocalAppData}, p...)...) }
		switch id {
		case "firefox":
			return []root{{filepath.Join(env.AppData, "Mozilla", "Firefox"), "system"}}
		case "chrome":
			return []root{{l("Google", "Chrome", "User Data"), "system"}}
		case "chromium":
			return []root{{l("Chromium", "User Data"), "system"}}
		case "brave":
			return []root{{l("BraveSoftware", "Brave-Browser", "User Data"), "system"}}
		case "edge":
			return []root{{l("Microsoft", "Edge", "User Data"), "system"}}
		case "vivaldi":
			return []root{{l("Vivaldi", "User Data"), "system"}}
		}
	}
	return nil
}

// Profiles lists the profiles with bookmarks of every browser found, in the
// order of Browsers, the default profile of each first.
func Profiles(env Env) []Profile {
	var out []Profile
	for _, b := range Browsers {
		out = append(out, BrowserProfiles(env, b)...)
	}
	return out
}

// BrowserProfiles lists b's profiles that have a bookmarks file.
func BrowserProfiles(env Env, b Browser) []Profile {
	var out []Profile
	seen := map[string]bool{}
	for _, r := range roots(env, b.ID) {
		var ps []Profile
		if b.Family == FamilyFirefox {
			ps = firefoxProfiles(r.dir)
		} else {
			ps = chromiumProfiles(r.dir)
		}
		for _, p := range ps {
			real, err := filepath.EvalSymlinks(p.File)
			if err != nil || seen[real] {
				continue
			}
			seen[real] = true
			p.Browser, p.Install = b, r.install
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Default && !out[j].Default })
	if len(out) > 0 && !out[0].Default {
		out[0].Default = true // one profile is used when none is named
	}
	for i := 1; i < len(out); i++ {
		out[i].Default = false
	}
	return out
}

// firefoxProfiles reads profiles.ini: [ProfileN] sections give a name and a
// path (relative to the folder unless IsRelative=0); an [Install…] section's
// Default is the profile that install starts with, else Default=1.
func firefoxProfiles(dir string) []Profile {
	f, err := os.Open(filepath.Join(dir, "profiles.ini"))
	if err != nil {
		return nil
	}
	defer f.Close()
	type sec struct {
		name string
		kv   map[string]string
	}
	var secs []*sec
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		switch {
		case l == "" || strings.HasPrefix(l, ";") || strings.HasPrefix(l, "#"):
		case strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]"):
			secs = append(secs, &sec{name: l[1 : len(l)-1], kv: map[string]string{}})
		case len(secs) > 0:
			if k, v, ok := strings.Cut(l, "="); ok {
				secs[len(secs)-1].kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}
	installDefault := ""
	for _, s := range secs {
		if strings.HasPrefix(s.name, "Install") && s.kv["Default"] != "" && installDefault == "" {
			installDefault = s.kv["Default"]
		}
	}
	var out []Profile
	for _, s := range secs {
		if !strings.HasPrefix(s.name, "Profile") || s.kv["Path"] == "" {
			continue
		}
		path := filepath.FromSlash(s.kv["Path"])
		if s.kv["IsRelative"] != "0" {
			path = filepath.Join(dir, path)
		}
		file := filepath.Join(path, "places.sqlite")
		if _, err := os.Stat(file); err != nil {
			continue
		}
		def := s.kv["Default"] == "1"
		if installDefault != "" {
			def = s.kv["Path"] == installDefault
		}
		name := s.kv["Name"]
		if name == "" {
			name = filepath.Base(path)
		}
		out = append(out, Profile{Name: name, Dir: path, File: file, Default: def})
	}
	return out
}

// chromiumProfiles lists the profile folders (Default, Profile 1…) under a
// Chromium user data folder that have a Bookmarks file, named as "Local
// State" names them; its last_used profile is the default.
func chromiumProfiles(dir string) []Profile {
	var state struct {
		Profile struct {
			InfoCache map[string]struct {
				Name string `json:"name"`
			} `json:"info_cache"`
			LastUsed string `json:"last_used"`
		} `json:"profile"`
	}
	if b, err := os.ReadFile(filepath.Join(dir, "Local State")); err == nil {
		_ = json.Unmarshal(b, &state) // an unreadable state only loses the names
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	last := state.Profile.LastUsed
	if last == "" {
		last = "Default"
	}
	var out []Profile
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		file := filepath.Join(dir, e.Name(), "Bookmarks")
		if _, err := os.Stat(file); err != nil {
			continue
		}
		name := state.Profile.InfoCache[e.Name()].Name
		if name == "" {
			name = e.Name()
		}
		out = append(out, Profile{Name: name, Dir: filepath.Join(dir, e.Name()), File: file, Default: e.Name() == last})
	}
	return out
}

// SystemEnv is this user's Env.
func SystemEnv() Env {
	home, _ := os.UserHomeDir()
	return Env{OS: runtime.GOOS, Home: home, AppData: os.Getenv("APPDATA"), LocalAppData: os.Getenv("LOCALAPPDATA"),
		ConfigHome: os.Getenv("XDG_CONFIG_HOME")}
}
