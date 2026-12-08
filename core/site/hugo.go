package site

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// HugoConfigName is Hugo's settings file, written once by Init and yours
// afterwards (Life changes only its theme line).
const HugoConfigName = "hugo.toml"

// InitOptions are the starting values of a new site.
type InitOptions struct {
	Title    string
	BaseURL  string    // default http://localhost:1313/
	Sections []Section // may be empty: add them to site.toml later
}

// ErrNotEmpty means Init was given a folder that holds something else.
var ErrNotEmpty = errors.New("folder is not empty and is not a Hugo site")

// Init creates a site in dir: site.toml, and hugo.toml with the folders
// Hugo expects unless dir already is a Hugo site (then hugo.toml is kept).
func Init(dir string, o InitOptions) error {
	if _, err := os.Stat(filepath.Join(dir, ConfigName)); err == nil {
		return fmt.Errorf("%s: already a site (%s exists)", dir, ConfigName)
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	hugoSite := hasHugoConfig(dir)
	if len(entries) > 0 && !hugoSite {
		return fmt.Errorf("%s: %w", dir, ErrNotEmpty)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	c := &Config{Sections: o.Sections}
	if err := c.Validate(); err != nil {
		return err
	}
	if !hugoSite {
		if o.BaseURL == "" {
			o.BaseURL = "http://localhost:1313/"
		}
		if o.Title == "" {
			o.Title = "My site"
		}
		cfg := fmt.Sprintf("baseURL = %s\nlanguageCode = \"en\"\ntitle = %s\n\n[taxonomies]\ntag = \"tags\"\ncategory = \"categories\"\n",
			strconv.Quote(o.BaseURL), strconv.Quote(o.Title))
		if err := os.WriteFile(filepath.Join(dir, HugoConfigName), []byte(cfg), 0o644); err != nil {
			return err
		}
		for _, d := range []string{"content", "layouts", "static", "themes"} {
			if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
				return err
			}
		}
		if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("/public/\n/resources/\n.hugo_build.lock\n"), 0o644); err != nil {
			return err
		}
	}
	return SaveConfig(dir, c)
}

func hasHugoConfig(dir string) bool {
	for _, n := range []string{"hugo.toml", "hugo.yaml", "hugo.json", "config.toml", "config.yaml", "config.json"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
			return true
		}
	}
	return false
}

var themeLine = regexp.MustCompile(`(?m)^theme\s*=.*$`)

// SetTheme makes hugo.toml use the theme: it replaces a top-level
// `theme = …` line, or adds one before the first table.
func SetTheme(dir, name string) error {
	p := filepath.Join(dir, HugoConfigName)
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: no %s; set theme = %q in your Hugo config yourself", dir, HugoConfigName, name)
	}
	if err != nil {
		return err
	}
	line := "theme = " + strconv.Quote(name)
	s := string(b)
	if loc := themeLine.FindStringIndex(s); loc != nil && !strings.Contains(s[:loc[0]], "\n[") && !strings.HasPrefix(s, "[") {
		s = s[:loc[0]] + line + s[loc[1]:]
	} else if i := strings.Index(s, "\n["); i >= 0 {
		s = s[:i+1] + line + "\n" + s[i+1:]
	} else {
		if s != "" && !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		s += line + "\n"
	}
	return os.WriteFile(p, []byte(s), 0o644)
}

// ErrNoHugo means no hugo binary was found.
var ErrNoHugo = errors.New("hugo not found: install Hugo (extended edition for most themes) or set hugo = \"/path/to/hugo\" in " + ConfigName)

// HugoBinary is the hugo to run: site.toml's hugo, else hugo on PATH.
func HugoBinary(c *Config) (string, error) {
	if c.Hugo != "" {
		return c.Hugo, nil
	}
	p, err := exec.LookPath("hugo")
	if err != nil {
		return "", ErrNoHugo
	}
	return p, nil
}

// Hugo runs hugo with args on the site in dir, its output to w.
func Hugo(ctx context.Context, c *Config, dir string, w io.Writer, args ...string) error {
	bin, err := HugoBinary(c)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, bin, append(args, "--source", abs)...)
	cmd.Stdout, cmd.Stderr = w, w
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil // stopped (hugo server and Ctrl-C)
		}
		return fmt.Errorf("%s: %w", filepath.Base(bin), err)
	}
	return nil
}
