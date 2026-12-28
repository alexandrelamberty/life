package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"

	"life/core/model"
)

// Layout domains (decision 0042): every section is a Hugo site of its own
// in sections/<name>/, built into public/<name>/ for a (sub)domain. Its
// config.yaml is merged over the shared config.yaml of the site folder,
// and both over the menu Life generates, so each file overrides the one
// before it:
//
//	.life-site/hugo.yaml         generated: params.navigation, menus.main,
//	                             params.build
//	config.yaml                  yours: theme, title and params of every section
//	sections/<name>/config.yaml  yours: baseURL, title, params of one section
//
// Layout single builds the whole folder as one Hugo site, with the
// generated menu under hugo.toml.

const (
	// SharedConfigName is the shared Hugo config a new domains site gets;
	// an existing one may use any name Hugo reads (HugoConfigPath).
	SharedConfigName = "config.yaml"
	// SectionConfigName is a section's own Hugo config (domains).
	SectionConfigName = "config.yaml"
	sectionsDir       = "sections"
	generatedName     = "hugo.yaml"
	generatedPreview  = "hugo-preview.yaml"
	buildNumberName   = "build-number"
)

// SectionDir is the folder of a section's own Hugo site (domains).
func SectionDir(dir, name string) string { return filepath.Join(dir, sectionsDir, name) }

// contentRoot is the slash path, from the site folder, of the Hugo site
// that holds a section: "" (the folder) or sections/<name>.
func contentRoot(c *Config, section string) string {
	if c.Domains() {
		return path.Join(sectionsDir, section)
	}
	return ""
}

// hugoConfigNames are the config files Hugo reads in a folder, in its order.
var hugoConfigNames = []string{"hugo.toml", "hugo.yaml", "hugo.json", "config.toml", "config.yaml", "config.json"}

// HugoConfigPath is the site's own Hugo config, the one Hugo would read in
// the folder: with layout domains the config every section shares
// (config.yaml when there is none yet), else the site's (hugo.toml when none).
// Both layouts read the same file, so switching layouts keeps it.
func HugoConfigPath(dir string, c *Config) string {
	for _, n := range hugoConfigNames {
		p := filepath.Join(dir, n)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if c.Domains() {
		return filepath.Join(dir, SharedConfigName)
	}
	return filepath.Join(dir, HugoConfigName)
}

// ConfigFilePath is a Hugo config file you edit: the site's ("" section) or
// a section's own (domains only).
func ConfigFilePath(dir string, c *Config, section string) (string, error) {
	if section == "" {
		return HugoConfigPath(dir, c), nil
	}
	if !c.Domains() {
		return "", errors.New("sections have their own config.yaml only with layout = \"domains\"")
	}
	if !slicesContainsSection(c, section) {
		return "", fmt.Errorf("no section %q", section)
	}
	return filepath.Join(SectionDir(dir, section), SectionConfigName), nil
}

// PageFilePath is a page section's own page, its _index.md:
// sections/<name>/content/_index.md (domains) or content/<name>/_index.md.
func PageFilePath(dir string, c *Config, section string) (string, error) {
	for _, s := range c.Sections {
		if s.Name != section {
			continue
		}
		if !s.IsPage() {
			return "", fmt.Errorf("section %q is not a page section: its pages are the items published", section)
		}
		if c.Domains() {
			return filepath.Join(SectionDir(dir, section), "content", "_index.md"), nil
		}
		return filepath.Join(dir, "content", section, "_index.md"), nil
	}
	return "", fmt.Errorf("no section %q", section)
}

// IntroFilePath is an items section's introduction: its section page,
// <root>/content/<name>/_index.md, whose text themes show before the list
// of items (lunar also on the home of the section's own site). The first
// build that has items for the section writes it with the title; from then
// on, or once you write it, it is yours.
func IntroFilePath(dir string, c *Config, section string) (string, error) {
	for _, s := range c.Sections {
		if s.Name != section {
			continue
		}
		if s.IsPage() {
			return "", fmt.Errorf("section %q is a page section: its page is content/_index.md", section)
		}
		return filepath.Join(dir, filepath.FromSlash(contentRoot(c, section)), "content", section, "_index.md"), nil
	}
	return "", fmt.Errorf("no section %q", section)
}

// PageStarter is what a page section's _index.md holds before you write it,
// as the first build writes it.
func PageStarter(s Section) string {
	fm, _ := json.Marshal(s.DisplayTitle()) // a JSON string is a valid YAML scalar
	page := "---\ntitle: " + string(fm) + "\n---\n"
	if s.pictures() {
		page += "\n{{< life-thumbs >}}\n" // its pages as thumbnails (decision 0132)
	}
	return page
}

// pictures reports whether an items section takes only galleries and
// whiteboards, whose page shows them as thumbnails.
func (s Section) pictures() bool {
	if s.IsPage() || len(s.Types) == 0 {
		return false
	}
	for _, t := range s.Types {
		if t != string(model.TypeGallery) && t != SectionWhiteboard {
			return false
		}
	}
	return true
}

func slicesContainsSection(c *Config, name string) bool {
	for _, s := range c.Sections {
		if s.Name == name {
			return true
		}
	}
	return false
}

// CheckConfigText parses a Hugo config file's text as its extension says
// (YAML, TOML or JSON) and reports a syntax error.
func CheckConfigText(file, text string) error {
	var v map[string]any
	var err error
	switch strings.ToLower(filepath.Ext(file)) {
	case ".toml":
		err = toml.Unmarshal([]byte(text), &v)
	case ".yaml", ".yml", ".json": // JSON is YAML
		err = yaml.Unmarshal([]byte(text), &v)
	default:
		return fmt.Errorf("%s: unknown config format", filepath.Base(file))
	}
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	return nil
}

// sectionConfig is the config.yaml a new section of a domains site gets.
// params.content names the section, for themes that show a site by kind
// (lunar shows its home animation for "home").
func sectionConfig(c *Config, i int) []byte { return sectionConfigAt(c, i, "") }

// sectionConfigAt is sectionConfig with baseURL base ("" = the preview's).
func sectionConfigAt(c *Config, i int, base string) []byte {
	s := c.Sections[i]
	if base == "" {
		base = fmt.Sprintf("http://localhost:%d/", c.PreviewPort(i))
	}
	return []byte(fmt.Sprintf(`# Hugo config of the section %q, merged over the shared Hugo config of
# the site folder. Set baseURL to the (sub)domain this section is published
# at; the menu links to it.
baseURL: %s
# title: %s
params:
  content: %s
`, s.Name, strconv.Quote(base), strconv.Quote(s.DisplayTitle()), s.Name))
}

// EnsureSectionSites gives every section of a domains site its folder and
// config.yaml when missing; existing files are left alone.
func EnsureSectionSites(dir string, c *Config) error {
	if !c.Domains() {
		return nil
	}
	for i, s := range c.Sections {
		d := SectionDir(dir, s.Name)
		if err := os.MkdirAll(filepath.Join(d, "content"), 0o755); err != nil {
			return err
		}
		p := filepath.Join(d, SectionConfigName)
		if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
			if err := os.WriteFile(p, sectionConfig(c, i), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// SectionBaseURL is the baseURL of a section's own config.yaml (domains),
// "" when it has none or the file cannot be read.
func SectionBaseURL(dir, section string) string {
	b, err := os.ReadFile(filepath.Join(SectionDir(dir, section), SectionConfigName))
	if err != nil {
		return ""
	}
	var m map[string]any
	if yaml.Unmarshal(b, &m) != nil {
		return ""
	}
	for k, v := range m {
		if strings.EqualFold(k, "baseURL") {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
}

// Built lists the sections a build makes: page sections always, items
// sections with at least one page.
func (c *Config) Built(res *Result) []Section {
	used := map[string]bool{}
	for _, p := range res.Pages {
		used[p.Section] = true
	}
	var out []Section
	for _, s := range c.Sections {
		if s.IsPage() || used[s.Name] {
			out = append(out, s)
		}
	}
	return out
}

// navEntry is one link of the generated menu.
type navEntry struct {
	Name       string `yaml:"name"`
	Identifier string `yaml:"identifier"`
	URL        string `yaml:"url"`
	Weight     int    `yaml:"weight,omitempty"`
}

// navigation is the generated menu: params.navigation, as some themes read
// it (lunar), and menus.main, as most do.
func navigation(dir string, c *Config, built []Section, preview bool) []navEntry {
	index := map[string]int{}
	for i, s := range c.Sections {
		index[s.Name] = i
	}
	var out []navEntry
	for i, s := range built {
		if !s.InMenu() {
			continue // built, not linked (decision 0133)
		}
		if url := sectionURL(dir, c, index[s.Name], s.Name, preview); url != "" {
			out = append(out, navEntry{Name: s.DisplayTitle(), Identifier: s.Name, URL: url, Weight: i + 1})
		}
	}
	return out
}

// sectionURL is where a section is: /<name>/, or with layout domains its
// site's address (its preview server's in a preview); "" when it has none.
func sectionURL(dir string, c *Config, place int, name string, preview bool) string {
	if !c.Domains() {
		return "/" + name + "/"
	}
	if preview {
		return fmt.Sprintf("http://localhost:%d/", c.PreviewPort(place))
	}
	return SectionBaseURL(dir, name)
}

// mainURL is the address of the main domain's site with layout domains:
// the home section's (decision 0133), "" otherwise. Themes such as lunar
// link the site's title to params.mainURL, so the title still leads home
// when the home section is not in the menu.
func mainURL(dir string, c *Config, preview bool) string {
	if !c.Domains() {
		return ""
	}
	for i, s := range c.Sections {
		if s.Name == HomeSection {
			return sectionURL(dir, c, i, s.Name, preview)
		}
	}
	return ""
}

// writeGenerated writes the Hugo config Life generates: the menu and the
// build's version. It returns its path.
func writeGenerated(dir string, c *Config, built []Section, preview bool) (string, error) {
	nav := navigation(dir, c, built, preview)
	navParams := []map[string]string{}
	for _, n := range nav {
		navParams = append(navParams, map[string]string{"name": n.Name, "identifier": n.Identifier, "url": n.URL})
	}
	params := map[string]any{"navigation": navParams, "build": buildInfo(dir, preview)}
	if u := mainURL(dir, c, preview); u != "" {
		params["mainURL"] = u
	}
	doc := map[string]any{"params": params, "menus": map[string]any{"main": nav}}
	b, err := yaml.Marshal(doc)
	if err != nil {
		return "", err
	}
	head := "# Written by life site build from site.toml; rewritten by every build. Your own Hugo\n" +
		"# config is read after this file: a key you set there (params.navigation, …) wins.\n"
	name := generatedName
	if preview {
		name = generatedPreview
	}
	if err := os.MkdirAll(filepath.Join(dir, stateDir), 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(dir, stateDir, name)
	return p, os.WriteFile(p, append([]byte(head), b...), 0o644)
}

// BuildInfo is params.build of the generated config, which themes such as
// lunar show with params.showBuildVersion.
type BuildInfo struct {
	Type   string `yaml:"type"`             // "dev" (a preview) or "release" (a build)
	Number int    `yaml:"number"`           // counts the builds; a preview shows the last one's
	Commit string `yaml:"commit,omitempty"` // the site folder's git commit, short; "" = not a git repository
}

// buildInfo counts a build (not a preview) in .life-site/build-number and
// reads the site folder's git commit, if it has one.
func buildInfo(dir string, preview bool) BuildInfo {
	b := BuildInfo{Type: "release"}
	file := filepath.Join(dir, stateDir, buildNumberName)
	if raw, err := os.ReadFile(file); err == nil {
		b.Number, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
	}
	if preview {
		b.Type = "dev"
	} else {
		b.Number++
		_ = os.MkdirAll(filepath.Dir(file), 0o755)
		_ = os.WriteFile(file, []byte(strconv.Itoa(b.Number)+"\n"), 0o644)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		if out, err := exec.Command("git", "-C", dir, "rev-parse", "--short", "HEAD").Output(); err == nil {
			b.Commit = strings.TrimSpace(string(out))
		}
	}
	return b
}

// readConfigMap reads a Hugo config file (YAML, JSON or TOML); nil when it
// is missing or does not parse.
func readConfigMap(file string) map[string]any {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	return parseConfigMap(file, b)
}

// parseConfigMap parses a Hugo config file's bytes as its name says; nil
// when they do not parse.
func parseConfigMap(file string, b []byte) map[string]any {
	var m map[string]any
	var err error
	if strings.EqualFold(filepath.Ext(file), ".toml") {
		err = toml.Unmarshal(b, &m)
	} else {
		err = yaml.Unmarshal(b, &m)
	}
	if err != nil {
		return nil
	}
	return m
}

// Target is one Hugo site a build runs: the whole site (layout single) or
// one section (layout domains).
type Target struct {
	Section   string   // "" = the whole site
	Title     string   // for messages
	Source    string   // hugo --source
	Configs   []string // hugo --config, lowest precedence first
	ThemesDir string
	Public    string // where the built site goes
	Port      int    // preview port (domains); 0 = the caller's
}

// Targets writes the generated menu and lists the Hugo sites to run for
// the build res describes; not for a preview, it records them in
// .life-site/sites.json too (writeSites). public is where built sites go (dir/public
// when ""): the site itself, or public/<section> per section. preview: the
// menu links to the preview servers.
func Targets(dir string, c *Config, res *Result, public string, preview bool) ([]Target, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if public == "" {
		public = filepath.Join(abs, "public")
	}
	notes, err := MoveIdentity(abs, c)
	if err != nil {
		return nil, err
	}
	res.Notes = append(res.Notes, notes...)
	if c.homeAdded {
		if err := SaveConfig(abs, c); err != nil {
			return nil, err
		}
		if err := EnsureSectionSites(abs, c); err != nil {
			return nil, err
		}
		c.homeAdded = false
		res.Notes = append(res.Notes, fmt.Sprintf("%s now has the page section %q first: with a site per section it is the main domain's site, always there (its page: %s)",
			ConfigName, HomeSection, filepath.Join(sectionsDir, HomeSection, "content", "_index.md")))
	}
	built := c.Built(res)
	nav, err := writeGenerated(abs, c, built, preview)
	if err != nil {
		return nil, err
	}
	themes := filepath.Join(abs, "themes")
	if !c.Domains() {
		one := []Target{{Title: "site", Source: abs, Configs: []string{nav, HugoConfigPath(abs, c)}, ThemesDir: themes, Public: public}}
		if preview {
			return one, nil
		}
		return one, writeSites(abs, c, one)
	}
	index := map[string]int{}
	for i, s := range c.Sections {
		index[s.Name] = i
	}
	var out []Target
	for _, s := range built {
		src := SectionDir(abs, s.Name)
		out = append(out, Target{Section: s.Name, Title: s.DisplayTitle(), Source: src,
			Configs:   []string{nav, HugoConfigPath(abs, c), filepath.Join(src, SectionConfigName)},
			ThemesDir: themes, Public: filepath.Join(public, s.Name), Port: c.PreviewPort(index[s.Name])})
	}
	if preview {
		return out, nil
	}
	return out, writeSites(abs, c, out)
}

// args are hugo's arguments for the target, before the caller's.
func (t Target) args() []string {
	return []string{"--source", t.Source, "--config", strings.Join(t.Configs, ","), "--themesDir", t.ThemesDir}
}

// BuildTargets runs hugo for each target into its Public folder, one after
// the other, hugo's output to w. With sections as sites of their own, what
// else is in the folder that holds their Public folders goes, as hugo
// --cleanDestinationDir does for one site: an earlier layout's output, or a
// section no longer built.
func BuildTargets(ctx context.Context, c *Config, ts []Target, w io.Writer) error {
	if err := cleanPublic(ts); err != nil {
		return err
	}
	for _, t := range ts {
		if len(ts) > 1 {
			fmt.Fprintf(w, "== %s\n", t.Title)
		}
		args := append(t.args(), "--destination", t.Public, "--cleanDestinationDir", "--logLevel", "warn")
		if err := runHugo(ctx, c, w, args...); err != nil {
			if t.Section != "" {
				return fmt.Errorf("section %q: %w", t.Section, err)
			}
			return err
		}
	}
	return nil
}

// cleanPublic removes the entries of the section targets' common parent
// folder that are not one of their Public folders; dot files stay.
func cleanPublic(ts []Target) error {
	if len(ts) == 0 || ts[0].Section == "" {
		return nil
	}
	parent := filepath.Dir(ts[0].Public)
	keep := map[string]bool{}
	for _, t := range ts {
		if filepath.Dir(t.Public) != parent {
			return nil
		}
		keep[filepath.Base(t.Public)] = true
	}
	entries, err := os.ReadDir(parent)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if keep[e.Name()] || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if err := os.RemoveAll(filepath.Join(parent, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// ServeTarget runs hugo server for the target until ctx ends.
func ServeTarget(ctx context.Context, c *Config, t Target, bind string, port int, w io.Writer) error {
	if t.Port > 0 {
		port = t.Port
	}
	args := append(t.args(), "server", "--bind", bind, "--port", strconv.Itoa(port))
	return runHugo(ctx, c, w, args...)
}
