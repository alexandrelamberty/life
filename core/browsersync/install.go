package browsersync

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"life/core/bookmarks"
)

// The extension's IDs: Firefox's from its manifest
// (browser_specific_settings.gecko.id), the Chromium family's from the
// public key in its manifest, so an unpacked copy has it too.
const (
	FirefoxID  = "bookmarks@lifesuite.org"
	ChromiumID = "goegjadgikeonmogaffgdklceihanopj"
)

// IsHostCall reports whether args (without the program's name) are a
// browser starting the native messaging host: Chromium passes the
// extension's origin, Firefox the manifest's path and the extension's ID.
func IsHostCall(args []string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, "chrome-extension://") || a == FirefoxID {
			return true
		}
	}
	return false
}

// HostPlace is where one browser looks for the host's manifest: a file,
// and on Windows a registry key naming it.
type HostPlace struct {
	Browser  string `json:"browser"` // firefox, chrome…
	Name     string `json:"name"`
	Manifest string `json:"manifest"`
	Key      string `json:"key,omitempty"` // under HKEY_CURRENT_USER
	marker   string // a file the browser writes: there when it is installed
}

// HostPlaces lists where each browser looks for the host's manifest on
// env's system (Linux and Windows; packaged installs, not Flatpak or Snap,
// whose sandbox does not run programs outside it).
func HostPlaces(env bookmarks.Env) []HostPlace {
	file := HostName + ".json"
	switch env.OS {
	case "windows":
		dir := filepath.Join(env.LocalAppData, "life", "browser")
		ff := filepath.Join(dir, HostName+".firefox.json")
		cr := filepath.Join(dir, HostName+".chromium.json")
		place := func(id, name, manifest, vendor string, marker ...string) HostPlace {
			return HostPlace{Browser: id, Name: name, Manifest: manifest, Key: `Software\` + vendor + `\NativeMessagingHosts\` + HostName,
				marker: filepath.Join(marker...)}
		}
		lad := env.LocalAppData
		return []HostPlace{
			place("firefox", "Firefox", ff, `Mozilla`, env.AppData, "Mozilla", "Firefox", "profiles.ini"),
			place("chrome", "Google Chrome", cr, `Google\Chrome`, lad, "Google", "Chrome", "User Data", "Local State"),
			place("chromium", "Chromium", cr, `Chromium`, lad, "Chromium", "User Data", "Local State"),
			place("brave", "Brave", cr, `BraveSoftware\Brave-Browser`, lad, "BraveSoftware", "Brave-Browser", "User Data", "Local State"),
			place("edge", "Microsoft Edge", cr, `Microsoft\Edge`, lad, "Microsoft", "Edge", "User Data", "Local State"),
			place("vivaldi", "Vivaldi", cr, `Vivaldi`, lad, "Vivaldi", "User Data", "Local State"),
		}
	case "darwin":
		return nil
	}
	cfg := env.ConfigHome
	if cfg == "" {
		cfg = filepath.Join(env.Home, ".config")
	}
	cr := func(id, name string, dir ...string) HostPlace {
		d := filepath.Join(append([]string{cfg}, dir...)...)
		return HostPlace{Browser: id, Name: name, Manifest: filepath.Join(d, "NativeMessagingHosts", file), marker: filepath.Join(d, "Local State")}
	}
	mozilla := filepath.Join(env.Home, ".mozilla")
	return []HostPlace{
		{Browser: "firefox", Name: "Firefox", Manifest: filepath.Join(mozilla, "native-messaging-hosts", file),
			marker: filepath.Join(mozilla, "firefox", "profiles.ini")},
		cr("chrome", "Google Chrome", "google-chrome"),
		cr("chromium", "Chromium", "chromium"),
		cr("brave", "Brave", "BraveSoftware", "Brave-Browser"),
		cr("edge", "Microsoft Edge", "microsoft-edge"),
		cr("vivaldi", "Vivaldi", "vivaldi"),
	}
}

// hostManifest is the manifest a browser reads to start the host.
type hostManifest struct {
	Name              string   `json:"name"`
	Description       string   `json:"description"`
	Path              string   `json:"path"`
	Type              string   `json:"type"`
	AllowedExtensions []string `json:"allowed_extensions,omitempty"` // Firefox
	AllowedOrigins    []string `json:"allowed_origins,omitempty"`    // the Chromium family
}

func manifestFor(browser, exe string) hostManifest {
	m := hostManifest{Name: HostName, Description: "Life Suite: bookmark sync", Path: exe, Type: "stdio"}
	if browser == "firefox" {
		m.AllowedExtensions = []string{FirefoxID}
	} else {
		m.AllowedOrigins = []string{"chrome-extension://" + ChromiumID + "/"}
	}
	return m
}

// HostState is a browser and whether the host is registered with it.
type HostState struct {
	HostPlace
	Present   bool   `json:"present"`   // the browser is installed
	Installed bool   `json:"installed"` // a manifest names a program
	Program   string `json:"program"`   // the program it names
}

// HostStates lists the browsers and whether each has the host.
func HostStates(env bookmarks.Env) []HostState {
	var out []HostState
	for _, p := range HostPlaces(env) {
		st := HostState{HostPlace: p, Present: isFile(p.marker)}
		if b, err := os.ReadFile(p.Manifest); err == nil {
			var m hostManifest
			if json.Unmarshal(b, &m) == nil && m.Path != "" && registered(p) {
				st.Installed, st.Program = true, m.Path
			}
		}
		out = append(out, st)
	}
	return out
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// Install registers exe as the host with the browsers named (every
// browser present when none is), and lists those it registered with.
func Install(env bookmarks.Env, exe string, browsers []string) ([]HostState, error) {
	if !filepath.IsAbs(exe) {
		return nil, fmt.Errorf("browsersync: the program's path %q is not absolute", exe)
	}
	places, err := choose(env, browsers)
	if err != nil {
		return nil, err
	}
	var done []HostState
	for _, p := range places {
		b, _ := json.MarshalIndent(manifestFor(p.Browser, exe), "", "  ")
		if err := os.MkdirAll(filepath.Dir(p.Manifest), 0o755); err != nil {
			return done, err
		}
		if err := os.WriteFile(p.Manifest, append(b, '\n'), 0o644); err != nil {
			return done, err
		}
		if err := register(p); err != nil {
			return done, err
		}
		done = append(done, HostState{HostPlace: p, Present: isFile(p.marker), Installed: true, Program: exe})
	}
	return done, nil
}

// Uninstall removes the host's registration from the browsers named
// (every one when none is).
func Uninstall(env bookmarks.Env, browsers []string) error {
	places := HostPlaces(env)
	if len(browsers) > 0 {
		var err error
		if places, err = pick(places, browsers); err != nil {
			return err
		}
	}
	shared := map[string]bool{} // a Windows manifest serves several browsers
	if len(browsers) > 0 {
		for _, p := range HostPlaces(env) {
			if !contains(browsers, p.Browser) {
				shared[p.Manifest] = true
			}
		}
	}
	var errs []error
	for _, p := range places {
		if !shared[p.Manifest] {
			if err := os.Remove(p.Manifest); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
			}
		}
		if err := unregister(p); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// choose is the places of the browsers named, or of those present.
func choose(env bookmarks.Env, browsers []string) ([]HostPlace, error) {
	places := HostPlaces(env)
	if len(places) == 0 {
		return nil, fmt.Errorf("browsersync: browser sync works on Linux and Windows")
	}
	if len(browsers) > 0 {
		return pick(places, browsers)
	}
	var out []HostPlace
	for _, p := range places {
		if isFile(p.marker) {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("browsersync: no browser found; name one")
	}
	return out, nil
}

func pick(places []HostPlace, browsers []string) ([]HostPlace, error) {
	var out []HostPlace
	for _, b := range browsers {
		found := false
		for _, p := range places {
			if p.Browser == b {
				out, found = append(out, p), true
			}
		}
		if !found {
			return nil, fmt.Errorf("browsersync: unknown browser %q (firefox, chrome, chromium, brave, edge, vivaldi)", b)
		}
	}
	return out, nil
}
