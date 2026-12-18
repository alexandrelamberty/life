// Package extension holds the Life bookmarks browser extension (decision
// 0115) so that `life` can write it out: unpacked for the Chromium family,
// a zip for Firefox. The sources are in src/; each browser has its own
// manifest.
package extension

import (
	"archive/zip"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

//go:embed src manifest.chromium.json manifest.firefox.json
var files embed.FS

// Browsers are the extension's builds.
var Browsers = []string{"chromium", "firefox"}

// each calls fn with every file of the build for browser: the manifest as
// manifest.json, then the sources (tests left out).
func each(browser string, fn func(name string, data []byte) error) error {
	m, err := files.ReadFile("manifest." + browser + ".json")
	if err != nil {
		return fmt.Errorf("extension: no build for %q (chromium, firefox)", browser)
	}
	if err := fn("manifest.json", m); err != nil {
		return err
	}
	return fs.WalkDir(files, "src", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".test.js") {
			return err
		}
		b, err := files.ReadFile(p)
		if err != nil {
			return err
		}
		return fn(strings.TrimPrefix(p, "src/"), b)
	})
}

// Write writes the unpacked extension for browser into dir, replacing the
// files of an older copy there.
func Write(dir, browser string) error {
	return each(browser, func(name string, data []byte) error {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		return os.WriteFile(p, data, 0o644)
	})
}

// Zip writes the extension for browser as a zip: what addons.mozilla.org
// signs, and what Firefox Developer Edition installs unsigned.
func Zip(w io.Writer, browser string) error {
	z := zip.NewWriter(w)
	err := each(browser, func(name string, data []byte) error {
		f, err := z.Create(path.Clean(name))
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	})
	if err != nil {
		return err
	}
	return z.Close()
}

// Version is the extension's version, from its manifest.
func Version() string {
	b, _ := files.ReadFile("manifest.firefox.json")
	_, rest, _ := strings.Cut(string(b), `"version": "`)
	v, _, _ := strings.Cut(rest, `"`)
	return v
}
