// Package site turns published items into a Hugo website (decision 0042).
//
// A site is a folder: Hugo's own files (hugo.toml, themes/, layouts/, your
// pages) plus site.toml, which says which notebooks feed which section. Only
// items marked published (the extra key `publish: true`) become pages. The
// generator writes Hugo page bundles, copies the attachments their bodies
// use, and records what it wrote in .life-site/generated.json so a rebuild
// replaces its own files and never touches yours. Like an export, the site
// is a projection of the database (D1): nothing is read back.
package site

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"life/core/model"
)

// ConfigName is the site's Life settings, in the site folder.
const ConfigName = "site.toml"

// Config is site.toml.
type Config struct {
	// Title is the site's name; Description its slogan, a line under the
	// name; License the license of its content ("MIT", "CC BY 4.0"). Each
	// build gives them to Hugo as title, params.description and
	// params.license, under your own Hugo config, which can override them.
	Title       string `toml:"title,omitempty"`
	Description string `toml:"description,omitempty"`
	License     string `toml:"license,omitempty"`
	// Hugo is the hugo binary; "" = hugo on PATH.
	Hugo string `toml:"hugo,omitempty"`
	// ThemeSource is where the theme came from (git URL, archive, folder),
	// kept so `life site theme <dir>` can install it again.
	ThemeSource string `toml:"theme_source,omitempty"`
	// Layout is LayoutSingle ("" too): one Hugo site, a folder per
	// section; or LayoutDomains: a Hugo site per section, each with its
	// own config.yaml, for a (sub)domain each (decision 0042).
	Layout   string    `toml:"layout,omitempty"`
	Sections []Section `toml:"section"`
}

// Layouts of a site.
const (
	LayoutSingle  = "single"
	LayoutDomains = "domains"
)

// Domains reports whether each section is a Hugo site of its own.
func (c *Config) Domains() bool { return c.Layout == LayoutDomains }

// Kinds of section.
const (
	KindItems = "items" // the published items its types and notebooks select ("" too)
	KindPage  = "page"  // no items: pages you write
)

// Section is one part of the site, /<name>/. It takes the published items
// of its types and of its notebooks: an empty list does not filter, and at
// least one of the two is set. An item goes to the first section it matches.
//
// A section of kind "page" takes no items: you write its pages, and it is
// always built and in the menu.
type Section struct {
	Name            string   `toml:"name"`                // URL path segment: a slug
	Title           string   `toml:"title,omitempty"`     // the section page's title; default Name
	Kind            string   `toml:"kind,omitempty"`      // KindItems ("") or KindPage
	Types           []string `toml:"types,omitempty"`     // memo, note, idea, project, article
	Notebooks       []string `toml:"notebooks,omitempty"` // notebook slugs
	IncludeArchived bool     `toml:"include_archived,omitempty"`
	// Port is the preview port of the section's own site (layout
	// domains); 0 = 1313 + its position.
	Port int `toml:"port,omitempty"`
}

// IsPage reports whether the section takes no items.
func (s Section) IsPage() bool { return s.Kind == KindPage }

// DisplayTitle is the title, or the name.
func (s Section) DisplayTitle() string {
	if s.Title != "" {
		return s.Title
	}
	return s.Name
}

// Matches reports whether the section takes an item of type t in the
// notebook with this slug (archived items aside).
func (s Section) Matches(t model.ItemType, notebook string) bool {
	return !s.IsPage() && (len(s.Types) == 0 || slices.Contains(s.Types, string(t))) &&
		(len(s.Notebooks) == 0 || slices.Contains(s.Notebooks, notebook))
}

// TypeSections is the default of a new site: one section per item type,
// /memos/, /notes/, /ideas/, /projects/, /articles/. A section with no
// published item is left out of the site.
func TypeSections() []Section {
	var out []Section
	for _, t := range model.ItemTypes {
		name := string(t) + "s"
		out = append(out, Section{Name: name, Title: strings.ToUpper(name[:1]) + name[1:], Types: []string{string(t)}})
	}
	return out
}

// sectionName is a URL path segment.
var sectionName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// ErrNoConfig means the folder has no site.toml: not a site (life site init).
var ErrNoConfig = errors.New("no " + ConfigName + " (create the site with life site init)")

// LoadConfig reads and validates dir/site.toml.
func LoadConfig(dir string) (*Config, error) {
	b, err := os.ReadFile(filepath.Join(dir, ConfigName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", dir, ErrNoConfig)
	}
	if err != nil {
		return nil, err
	}
	var c Config
	d := toml.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return nil, &model.ValidationError{Field: ConfigName, Msg: err.Error()}
	}
	return &c, c.Validate()
}

// Validate checks the layout, section names, kinds, types and ports, and
// that each items section selects something.
func (c *Config) Validate() error {
	switch c.Layout {
	case "", LayoutSingle, LayoutDomains:
	default:
		return &model.ValidationError{Field: ConfigName, Msg: fmt.Sprintf("layout %q: want single or domains", c.Layout)}
	}
	for _, f := range []struct {
		name, v string
		max     int
	}{{"title", c.Title, 200}, {"description", c.Description, 500}, {"license", c.License, 100}} {
		if len(f.v) > f.max || strings.ContainsAny(f.v, "\r\n") {
			return &model.ValidationError{Field: ConfigName, Msg: fmt.Sprintf("%s: one line of at most %d bytes", f.name, f.max)}
		}
	}
	names := map[string]bool{}
	ports := map[int]string{}
	for i, s := range c.Sections {
		field := fmt.Sprintf("%s: section %d", ConfigName, i+1)
		if !sectionName.MatchString(s.Name) {
			return &model.ValidationError{Field: field, Msg: fmt.Sprintf("name %q: want lower-case letters, digits, - and _", s.Name)}
		}
		if names[s.Name] {
			return &model.ValidationError{Field: field, Msg: fmt.Sprintf("name %q is used twice", s.Name)}
		}
		names[s.Name] = true
		switch s.Kind {
		case "", KindItems:
			if len(s.Types) == 0 && len(s.Notebooks) == 0 {
				return &model.ValidationError{Field: field, Msg: fmt.Sprintf("%q names no types and no notebooks (a section without items is kind = \"page\")", s.Name)}
			}
		case KindPage:
			if len(s.Types) > 0 || len(s.Notebooks) > 0 || s.IncludeArchived {
				return &model.ValidationError{Field: field, Msg: fmt.Sprintf("%q is a page section: it takes no types, notebooks or archived items", s.Name)}
			}
		default:
			return &model.ValidationError{Field: field, Msg: fmt.Sprintf("%q: kind %q: want items or page", s.Name, s.Kind)}
		}
		for _, t := range s.Types {
			if _, err := model.ParseItemType(t); err != nil {
				return &model.ValidationError{Field: field, Msg: fmt.Sprintf("%q: type %q: want memo, note, idea, project or article", s.Name, t)}
			}
		}
		if s.Port < 0 || s.Port > 65535 {
			return &model.ValidationError{Field: field, Msg: fmt.Sprintf("%q: port %d: want 1 to 65535", s.Name, s.Port)}
		}
		p := c.PreviewPort(i)
		if o, ok := ports[p]; ok && c.Domains() {
			return &model.ValidationError{Field: field, Msg: fmt.Sprintf("%q: preview port %d is %q's too", s.Name, p, o)}
		}
		ports[p] = s.Name
	}
	return nil
}

// PreviewPort is the port of section i's preview server (layout domains).
func (c *Config) PreviewPort(i int) int {
	if p := c.Sections[i].Port; p > 0 {
		return p
	}
	return 1313 + i
}

// SaveConfig writes dir/site.toml.
func SaveConfig(dir string, c *Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	b, err := toml.Marshal(c)
	if err != nil {
		return err
	}
	head := "# Life site settings (life site build). Hugo's own settings are in hugo.toml.\n" +
		"# title, description (a slogan) and license name the site; your Hugo config can override them.\n" +
		"# Each [[section]] publishes at /<name>/ the marked items (life <type> publish) of its types\n" +
		"# (memo, note, idea, project, article) and notebooks; an empty list takes all. An item goes to\n" +
		"# the first section it matches; a section with no published item is left out. A section with\n" +
		"# kind = \"page\" takes no items: you write its pages. layout = \"domains\" makes each section a\n" +
		"# Hugo site of its own, in sections/<name>/ with its own config.yaml.\n\n"
	return os.WriteFile(filepath.Join(dir, ConfigName), append([]byte(head), b...), 0o644)
}

// Extra keys a page takes over: DescriptionKey becomes the page's
// description (themes show it as its summary), CoverKey its params.cover
// (true or the file name of an image the page uses, for themes that show a
// cover). No other extra key goes on the site.
const (
	DescriptionKey = "description"
	CoverKey       = "cover"
)

// PublishKey is the extra key that marks an item for the website.
const PublishKey = "publish"

// IsPublished reports whether it is marked for the website.
func IsPublished(it *model.Item) bool {
	v, ok := it.Extra[PublishKey].(bool)
	return ok && v
}

// SetPublished marks or unmarks it; false when nothing changed. Unmarking
// removes the key, so an item never published and one unpublished look alike.
func SetPublished(it *model.Item, on bool) bool {
	if on {
		if IsPublished(it) {
			return false
		}
		if it.Extra == nil {
			it.Extra = map[string]any{}
		}
		it.Extra[PublishKey] = true
		return true
	}
	if _, has := it.Extra[PublishKey]; !has {
		return false
	}
	delete(it.Extra, PublishKey)
	return true
}
