//go:build !windows

package bookmarks

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// DefaultBrowser returns the ID of the system's default browser, if Life
// knows it: what `xdg-settings` says, else the http handler of the user's
// mimeapps.list. "" when neither names a known browser (and on macOS).
func DefaultBrowser(ctx context.Context, env Env) string {
	if env.OS == "darwin" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "xdg-settings", "get", "default-web-browser").Output(); err == nil {
		if id := BrowserFromDesktopID(string(out)); id != "" {
			return id
		}
	}
	cfg := env.ConfigHome
	if cfg == "" {
		cfg = filepath.Join(env.Home, ".config")
	}
	for _, p := range []string{filepath.Join(cfg, "mimeapps.list"), filepath.Join(env.Home, ".local", "share", "applications", "mimeapps.list")} {
		if b, err := os.ReadFile(p); err == nil {
			if id := browserFromMimeapps(strings.ReplaceAll(string(b), "\r", "")); id != "" {
				return id
			}
		}
	}
	return ""
}
