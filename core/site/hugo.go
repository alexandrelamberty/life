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
	// Title, Description (the slogan) and License go into the Hugo config
	// as title, params.description and params.license. The title of a new
	// Hugo config defaults to "My site"; an existing one gets only what is
	// given, where it does not set it yet.
	Title       string
	Description string
	License     string
	BaseURL     string    // default http://localhost:1313/
	Sections    []Section // may be empty: add them to site.toml later
	Layout      string    // LayoutSingle ("") or LayoutDomains
}

// ErrNotEmpty means Init was given a folder that holds something else.
var ErrNotEmpty = errors.New("folder is not empty and is not a Hugo site")

// Init creates a site in dir: site.toml, and hugo.toml with the folders
// Hugo expects unless dir already is a Hugo site (then hugo.toml is kept).
// With layout domains: the shared config.yaml, themes/, and a folder with
// its own config.yaml per section.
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
	id := Identity{strings.TrimSpace(o.Title), strings.TrimSpace(o.Description), strings.TrimSpace(o.License)}
	if err := (&Config{Title: id.Title, Description: id.Description, License: id.License}).Validate(); err != nil {
		return err
	}
	if id.Title == "" && !hugoSite {
		id.Title = "My site"
	}
	c := &Config{Layout: o.Layout, Sections: o.Sections}
	c.ensureHome()
	if err := c.Validate(); err != nil {
		return err
	}
	if c.Domains() {
		if hugoSite {
			return fmt.Errorf("%s: %w", dir, ErrNotEmpty)
		}
		return initDomains(dir, c, id)
	}
	if !hugoSite {
		if o.BaseURL == "" {
			o.BaseURL = "http://localhost:1313/"
		}
		cfg := fmt.Sprintf("baseURL = %s\nlanguageCode = \"en\"\n\n[taxonomies]\ntag = \"tags\"\ncategory = \"categories\"\n",
			strconv.Quote(o.BaseURL))
		if err := os.WriteFile(filepath.Join(dir, HugoConfigName), []byte(cfg), 0o644); err != nil {
			return err
		}
		for _, d := range []string{"content", "layouts", "static", "themes"} {
			if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
				return err
			}
		}
		if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(gitignore), 0o644); err != nil {
			return err
		}
	}
	if _, _, err := AddIdentity(HugoConfigPath(dir, c), id); err != nil {
		return err
	}
	return SaveConfig(dir, c)
}

const gitignore = "/public/\n/resources/\n.hugo_build.lock\n/sections/*/resources/\n/sections/*/.hugo_build.lock\n"

func initDomains(dir string, c *Config, id Identity) error {
	cfg := sharedHead + `languageCode: en
taxonomies:
  tag: tags
  category: categories
`
	if err := os.WriteFile(filepath.Join(dir, SharedConfigName), []byte(cfg), 0o644); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "themes"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(gitignore), 0o644); err != nil {
		return err
	}
	if _, _, err := AddIdentity(filepath.Join(dir, SharedConfigName), id); err != nil {
		return err
	}
	if err := EnsureSectionSites(dir, c); err != nil {
		return err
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

var (
	themeLine     = regexp.MustCompile(`(?m)^theme\s*=.*$`)
	themeLineYAML = regexp.MustCompile(`(?m)^theme\s*:.*$`)
)

// siteHugoConfig is the Hugo config file the theme line goes in: the
// shared config.yaml of a domains site, else hugo.toml.
func siteHugoConfig(dir string) string {
	if c, err := LoadConfig(dir); err == nil && c.Domains() {
		return filepath.Join(dir, SharedConfigName)
	}
	return filepath.Join(dir, HugoConfigName)
}

// SetTheme makes the site's Hugo config use the theme. In hugo.toml it
// replaces a top-level `theme = …` line, or adds one before the first
// table; in a domains site's config.yaml it replaces or adds `theme: …`.
func SetTheme(dir, name string) error {
	p := siteHugoConfig(dir)
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: no %s; set the theme to %q in your Hugo config yourself", dir, filepath.Base(p), name)
	}
	if err != nil {
		return err
	}
	s := string(b)
	if filepath.Ext(p) == ".yaml" {
		line := "theme: " + strconv.Quote(name)
		if loc := themeLineYAML.FindStringIndex(s); loc != nil {
			s = s[:loc[0]] + line + s[loc[1]:]
		} else {
			if s != "" && !strings.HasSuffix(s, "\n") {
				s += "\n"
			}
			s += line + "\n"
		}
		return os.WriteFile(p, []byte(s), 0o644)
	}
	line := "theme = " + strconv.Quote(name)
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
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	return runHugo(ctx, c, w, append(args, "--source", abs)...)
}

// hugoEnv is this process's environment with hugo's own folder first on
// PATH: the programs hugo runs, such as Dart Sass (sass), are usually
// installed next to it (~/.local/bin), which an app started from the
// desktop menu may not have on its PATH.
func hugoEnv(bin string) []string {
	dir := filepath.Dir(bin)
	if !filepath.IsAbs(dir) {
		return os.Environ() // found on PATH already
	}
	path := dir
	if old := os.Getenv("PATH"); old != "" {
		path += string(os.PathListSeparator) + old
	}
	return append(os.Environ(), "PATH="+path) // the last PATH wins
}

// runHugo runs hugo with args, its output to w.
func runHugo(ctx context.Context, c *Config, w io.Writer, args ...string) error {
	bin, err := HugoBinary(c)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = hugoEnv(bin)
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
