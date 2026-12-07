// Package config resolves the client's file locations and loads
// config.toml (section 11). Secrets never live here: device tokens go to the
// OS keyring.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Paths are the client's directories. Each already ends in the app folder
// ("life"), so callers only join file names.
type Paths struct {
	ConfigDir string // config.toml, templates/
	DataDir   string // life.db, blobs/
	StateDir  string // edits/
}

func (p Paths) ConfigFile() string { return filepath.Join(p.ConfigDir, "config.toml") }
func (p Paths) Templates() string  { return filepath.Join(p.ConfigDir, "templates") }
func (p Paths) DB() string         { return filepath.Join(p.DataDir, "life.db") }
func (p Paths) Blobs() string      { return filepath.Join(p.DataDir, "blobs") }
func (p Paths) Edits() string      { return filepath.Join(p.StateDir, "edits") }

const appDir = "life"

// DefaultPaths returns the paths for the current platform and environment.
func DefaultPaths() (Paths, error) { return resolvePaths(runtime.GOOS, "", os.Getenv) }

// resolvePaths follows XDG on Linux and other Unix systems, and the platform
// conventions on macOS and Windows. XDG_*_HOME variables, when set to an
// absolute path, win on every platform (handy for tests and dotfile users).
// A root (the Android app's private storage, which has no HOME) wins over
// both: config, data and state are folders in it.
func resolvePaths(goos, root string, getenv func(string) string) (Paths, error) {
	if root != "" {
		if !isAbs(goos, root) {
			return Paths{}, fmt.Errorf("config: root %q is not an absolute path", root)
		}
		return Paths{
			ConfigDir: join(goos, root, "config"),
			DataDir:   join(goos, root, "data"),
			StateDir:  join(goos, root, "state"),
		}, nil
	}
	xdg := func(name string) string {
		if v := getenv(name); v != "" && isAbs(goos, v) {
			return v
		}
		return ""
	}
	var base Paths
	switch goos {
	case "windows":
		roaming, local := getenv("APPDATA"), getenv("LOCALAPPDATA")
		if roaming == "" || local == "" {
			return Paths{}, errors.New("config: APPDATA and LOCALAPPDATA must be set")
		}
		base = Paths{
			ConfigDir: join(goos, roaming, appDir),
			DataDir:   join(goos, local, appDir),
			StateDir:  join(goos, local, appDir, "state"),
		}
	case "darwin":
		home := getenv("HOME")
		if home == "" {
			return Paths{}, errors.New("config: HOME is not set")
		}
		support := join(goos, home, "Library", "Application Support", appDir)
		base = Paths{ConfigDir: support, DataDir: support, StateDir: join(goos, support, "state")}
	default:
		home := getenv("HOME")
		if home == "" {
			return Paths{}, errors.New("config: HOME is not set")
		}
		base = Paths{
			ConfigDir: join(goos, home, ".config", appDir),
			DataDir:   join(goos, home, ".local", "share", appDir),
			StateDir:  join(goos, home, ".local", "state", appDir),
		}
	}
	if v := xdg("XDG_CONFIG_HOME"); v != "" {
		base.ConfigDir = join(goos, v, appDir)
	}
	if v := xdg("XDG_DATA_HOME"); v != "" {
		base.DataDir = join(goos, v, appDir)
	}
	if v := xdg("XDG_STATE_HOME"); v != "" {
		base.StateDir = join(goos, v, appDir)
	}
	return base, nil
}

// join and isAbs use the target platform's rules, so every platform can be
// tested on any host.
func join(goos string, elem ...string) string {
	if goos != "windows" {
		return filepath.ToSlash(filepath.Join(elem...))
	}
	out := ""
	for i, e := range elem {
		if i > 0 && len(out) > 0 && out[len(out)-1] != '\\' {
			out += `\`
		}
		out += e
	}
	return out
}

func isAbs(goos, p string) bool {
	if goos == "windows" {
		return len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/')
	}
	return len(p) > 0 && p[0] == '/'
}
