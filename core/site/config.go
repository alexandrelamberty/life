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
	"time"

	"github.com/pelletier/go-toml/v2"

	"life/core/model"
)

// ConfigName is the site's Life settings, in the site folder.
const ConfigName = "site.toml"

// Config is site.toml.
type Config struct {
	// Title, Description and License are read from a site.toml of before
	// decision 0051 only, which kept the site's name, slogan and license
	// here: the next build moves them into the Hugo config (MoveIdentity)
	// and they are not written again.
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

	// Today is the day a build publishes for: a website item published on a
	// later day is scheduled and left out (decision 0127). "" = today on
	// this computer. Not in site.toml.
	Today model.Date `toml:"-"`

	// homeAdded: LoadConfig added the home section (layout domains), which
	// the file lacked; the next build saves it (Targets).
	homeAdded bool
}

// HomeSection is the page section that, with layout domains, is the site
// of the main domain (the apex, such as example.org): always there and
// first, built into public/home/ (decision 0052). Themes show their home
// page for it (lunar its animation, through params.content: home).
const HomeSection = "home"

// ensureHome makes a domains site's home section the first one: it adds
// a page section home when there is none, and moves it first when it is
// elsewhere. It reports whether it changed the sections.
func (c *Config) ensureHome() bool {
	if !c.Domains() {
		return false
	}
	for i, s := range c.Sections {
		if s.Name != HomeSection {
			continue
		}
		if i == 0 {
			return false
		}
		c.Sections = append([]Section{s}, append(c.Sections[:i:i], c.Sections[i+1:]...)...)
		return true
	}
	c.Sections = append([]Section{{Name: HomeSection, Title: "Home", Kind: KindPage}}, c.Sections...)
	return true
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
	// Menu false leaves the section out of the generated menu (decision
	// 0133): it is still built and published. nil = in the menu.
	Menu *bool `toml:"menu,omitempty"`
	// Port is the preview port of the section's own site (layout
	// domains); 0 = 1313 + its position.
	Port int `toml:"port,omitempty"`
}

// InMenu reports whether the generated menu links to the section.
func (s Section) InMenu() bool { return s.Menu == nil || *s.Menu }

// SetInMenu sets Menu: nil when in the menu, as site.toml leaves it out.
func (s *Section) SetInMenu(on bool) {
	if on {
		s.Menu = nil
	} else {
		off := false
		s.Menu = &off
	}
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
//
// A whiteboard (a note with board: true, decision 0089) matches the
// section type "whiteboard" and, as before, "note": a new site puts its
// whiteboards section first, so boards go there and notes to the notes.
func (s Section) Matches(t model.ItemType, board bool, notebook string) bool {
	typeOK := len(s.Types) == 0 || slices.Contains(s.Types, string(t)) || board && slices.Contains(s.Types, SectionWhiteboard)
	return !s.IsPage() && typeOK && (len(s.Notebooks) == 0 || slices.Contains(s.Notebooks, notebook))
}

// SectionWhiteboard is the section type of whiteboards: notes with
// board: true, which have no item type of their own (decision 0132).
const SectionWhiteboard = "whiteboard"

// SectionTypes are the types a section can take: the publishable item
// types and whiteboards, in the order a new site lists them.
func SectionTypes() []string {
	var out []string
	for _, t := range model.ItemTypes {
		if !model.Publishable(t) || t == model.TypePage {
			continue // pages say where they go (decision 0129)
		}
		if t == model.TypeNote {
			out = append(out, SectionWhiteboard)
		}
		out = append(out, string(t))
	}
	return out
}

// TypeSections is the default of a new site: one section per item type,
// /memos/, /notes/, /ideas/, /projects/, /articles/ (bookmarks and feeds
// are not published, decision 0112). A section with no
// published item is left out of the site.
func TypeSections() []Section {
	var out []Section
	for _, t := range SectionTypes() {
		name := sectionPlural(t)
		out = append(out, Section{Name: name, Title: strings.ToUpper(name[:1]) + name[1:], Types: []string{t}})
	}
	return out
}

// sectionPlural is the name of a new site's section of type t: notes,
// news, work (a portfolio), galleries.
func sectionPlural(t string) string {
	switch t {
	case string(model.TypeNews), string(model.TypeWork):
		return t
	case "gallery":
		return "galleries"
	}
	return t + "s"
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
	c.homeAdded = c.ensureHome()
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
		if c.Domains() && s.Name == HomeSection && !s.IsPage() {
			return &model.ValidationError{Field: field, Msg: `"home" is the main domain's site with a site per section: kind = "page"`}
		}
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
			if !slices.Contains(SectionTypes(), t) {
				return &model.ValidationError{Field: field, Msg: fmt.Sprintf("%q: type %q: want %s", s.Name, t, strings.Join(SectionTypes(), ", "))}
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
	c.ensureHome()
	if err := c.Validate(); err != nil {
		return err
	}
	b, err := toml.Marshal(c)
	if err != nil {
		return err
	}
	head := "# Life site settings (life site build). Hugo's own settings, the site's title, slogan\n" +
		"# (params.description) and license (params.license) among them, are in hugo.toml.\n" +
		"# Each [[section]] publishes at /<name>/ the published items of its types (memo, note, idea,\n" +
		"# project, article, news, work, gallery, whiteboard) and notebooks; an empty list takes all. An\n" +
		"# item goes to the first section it matches; a section with no published item is left out. A\n" +
		"# section with kind = \"page\" takes no items: you write its pages. menu = false leaves a section\n" +
		"# out of the menu. layout = \"domains\" makes each section a Hugo site of its own, in\n" +
		"# sections/<name>/ with its own config.yaml; the page section \"home\", always first, is then the\n" +
		"# site of the main domain.\n\n"
	return os.WriteFile(filepath.Join(dir, ConfigName), append([]byte(head), b...), 0o644)
}

// Extra keys a page takes over: DescriptionKey becomes the page's
// description (themes show it as its summary), CoverKey its params.cover
// (true or the file name of an image the page uses, for themes that show a
// cover), AnnounceKey (true) its params.announce: feeds then date the item
// from its last change, to announce a rewrite. No other extra key goes on
// the site.
const (
	DescriptionKey = "description"
	CoverKey       = "cover"
	AnnounceKey    = "announce"
)

// PublishKey is the extra key that marks an item for the website: the
// globe of the user's own items. Website items have a status instead
// (decision 0127), and the key means nothing on them.
const PublishKey = "publish"

// IsPublished reports whether it is marked for the website with the globe.
func IsPublished(it *model.Item) bool {
	v, ok := it.Extra[PublishKey].(bool)
	return ok && v
}

// OnSite reports whether it goes on the site on day today: a website item
// that is published and not scheduled, or one of the user's own items
// marked with the globe. Personal types never do.
func OnSite(it *model.Item, today model.Date) bool {
	if w, ok := it.Meta.(model.WebMeta); ok {
		return w.Web().IsLive(today)
	}
	return model.GlobeType(it.Type) && IsPublished(it)
}

// today is the day of c's build.
func (c *Config) today() model.Date {
	if c.Today != "" {
		return c.Today
	}
	return model.DateOf(time.Now())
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
