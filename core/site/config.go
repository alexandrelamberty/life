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
	// Hugo is the hugo binary; "" = hugo on PATH.
	Hugo string `toml:"hugo,omitempty"`
	// ThemeSource is where the theme came from (git URL, archive, folder),
	// kept so `life site theme <dir>` can install it again.
	ThemeSource string    `toml:"theme_source,omitempty"`
	Sections    []Section `toml:"section"`
}

// Section is one part of the site, /<name>/. It takes the published items
// of its types and of its notebooks: an empty list does not filter, and at
// least one of the two is set. An item goes to the first section it matches.
type Section struct {
	Name            string   `toml:"name"`                // URL path segment: a slug
	Title           string   `toml:"title,omitempty"`     // the section page's title; default Name
	Types           []string `toml:"types,omitempty"`     // memo, note, idea, project, article
	Notebooks       []string `toml:"notebooks,omitempty"` // notebook slugs
	IncludeArchived bool     `toml:"include_archived,omitempty"`
}

// Matches reports whether the section takes an item of type t in the
// notebook with this slug (archived items aside).
func (s Section) Matches(t model.ItemType, notebook string) bool {
	return (len(s.Types) == 0 || slices.Contains(s.Types, string(t))) &&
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

// Validate checks section names, types, and that each section selects.
func (c *Config) Validate() error {
	names := map[string]bool{}
	for i, s := range c.Sections {
		field := fmt.Sprintf("%s: section %d", ConfigName, i+1)
		if !sectionName.MatchString(s.Name) {
			return &model.ValidationError{Field: field, Msg: fmt.Sprintf("name %q: want lower-case letters, digits, - and _", s.Name)}
		}
		if names[s.Name] {
			return &model.ValidationError{Field: field, Msg: fmt.Sprintf("name %q is used twice", s.Name)}
		}
		names[s.Name] = true
		if len(s.Types) == 0 && len(s.Notebooks) == 0 {
			return &model.ValidationError{Field: field, Msg: fmt.Sprintf("%q names no types and no notebooks", s.Name)}
		}
		for _, t := range s.Types {
			if _, err := model.ParseItemType(t); err != nil {
				return &model.ValidationError{Field: field, Msg: fmt.Sprintf("%q: type %q: want memo, note, idea, project or article", s.Name, t)}
			}
		}
	}
	return nil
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
		"# Each [[section]] publishes at /<name>/ the marked items (life <type> publish) of its types\n" +
		"# (memo, note, idea, project, article) and notebooks; an empty list takes all. An item goes to\n" +
		"# the first section it matches; a section with no published item is left out.\n\n"
	return os.WriteFile(filepath.Join(dir, ConfigName), append([]byte(head), b...), 0o644)
}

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
