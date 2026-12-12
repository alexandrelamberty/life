package site

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Switching an existing site between one Hugo site and a Hugo site per
// section (decision 0053). Both layouts read the same Hugo config file
// (HugoConfigPath), so only content and the site's own folders move:
//
//	one site                      a site per section
//	content/<page>/…              sections/<page>/content/…      page section
//	content/<items>/…             sections/<items>/content/<items>/…
//	content/… (anything else)     sections/home/content/…        the main domain
//	static/, assets/, layouts/,   sections/<each>/static/, …     copied to every
//	data/, i18n/, archetypes/                                    section; back:
//	                                                             merged
//
// Files the builds generated move too, with their record, so the next build
// owns them at their new place; generated layouts are left for the next
// build to remove. Nothing is overwritten: a destination that holds other
// bytes stops the switch before anything moves.

// siteFolders are a Hugo site's own folders, besides content/ and themes/.
var siteFolders = []string{"static", "assets", "layouts", "data", "i18n", "archetypes"}

// Move is one file a layout switch moves or copies.
type Move struct {
	From string `json:"from"` // slash path from the site folder
	To   string `json:"to"`
	Copy bool   `json:"copy,omitempty"` // the file stays where it is too
	// Same: To holds these bytes already, so nothing is written (a move
	// removes From).
	Same bool `json:"same,omitempty"`
}

// LayoutPlan is what switching a site's layout does.
type LayoutPlan struct {
	To        string   `json:"to"` // LayoutSingle or LayoutDomains
	Moves     []Move   `json:"moves"`
	Conflicts []string `json:"conflicts"` // destinations with other bytes: the switch is refused
	Notes     []string `json:"notes"`     // what else changes, or stays behind
}

// ErrLayoutConflict means a switch would overwrite a file.
var ErrLayoutConflict = errors.New("files are in the way")

// PlanLayout lists what switching the site in dir to layout to (single or
// domains) would do, without changing anything.
func PlanLayout(dir string, c *Config, to string) (*LayoutPlan, error) {
	if to == "" {
		to = LayoutSingle
	}
	if to != LayoutSingle && to != LayoutDomains {
		return nil, fmt.Errorf("layout %q: want single or domains", to)
	}
	if (to == LayoutDomains) == c.Domains() {
		return nil, fmt.Errorf("the site already has layout %s", to)
	}
	m, err := readManifest(dir)
	if err != nil {
		return nil, err
	}
	p := &LayoutPlan{To: to, Moves: []Move{}, Conflicts: []string{}, Notes: []string{}}
	if to == LayoutDomains {
		err = planDomains(dir, c, m, p)
	} else {
		err = planSingle(dir, c, m, p)
	}
	if err != nil {
		return nil, err
	}
	if err := p.check(dir); err != nil {
		return nil, err
	}
	return p, nil
}

func planDomains(dir string, c *Config, m manifest, p *LayoutPlan) error {
	byName := map[string]Section{}
	for _, s := range c.Sections {
		byName[s.Name] = s
	}
	if s, ok := byName[HomeSection]; ok && !s.IsPage() {
		return fmt.Errorf(`the section "home" takes items; with a site per section "home" is the main domain's site: rename it first`)
	}
	err := walkFiles(dir, "content", func(rel string) {
		inner := strings.TrimPrefix(rel, "content/")
		first, rest, _ := strings.Cut(inner, "/")
		s, ok := byName[first]
		switch {
		case ok && rest != "" && s.IsPage():
			p.add(rel, path.Join(sectionsDir, s.Name, "content", rest), false)
		case ok && rest != "":
			p.add(rel, path.Join(sectionsDir, s.Name, "content", s.Name, rest), false)
		default: // the site's own pages: the main domain's now
			p.add(rel, path.Join(sectionsDir, HomeSection, "content", inner), false)
		}
	})
	if err != nil {
		return err
	}
	nc := c.switched(LayoutDomains)
	for _, f := range siteFolders {
		err := walkFiles(dir, f, func(rel string) {
			if _, gen := m.Files[rel]; gen {
				return // a generated shortcode: each section's build writes its own
			}
			for _, s := range nc.Sections {
				p.add(rel, path.Join(sectionsDir, s.Name, rel), true)
			}
		})
		if err != nil {
			return err
		}
	}
	cfg := filepath.Base(HugoConfigPath(dir, c))
	p.Notes = append(p.Notes,
		fmt.Sprintf("%s stays the Hugo config every section shares; each section gets sections/<name>/config.yaml for its own baseURL", cfg),
		`the page section "home" is the main domain's site, first; it takes the site's own pages and its baseURL`)
	if slices.ContainsFunc(p.Moves, func(m Move) bool { return m.Copy }) {
		p.Notes = append(p.Notes, "the site's static/, layouts/, data/ … are copied into every section and stay where they are (a site per section does not read them)")
	}
	return nil
}

func planSingle(dir string, c *Config, m manifest, p *LayoutPlan) error {
	for _, s := range c.Sections {
		root := path.Join(sectionsDir, s.Name)
		err := walkFiles(dir, path.Join(root, "content"), func(rel string) {
			inner := strings.TrimPrefix(rel, root+"/content/")
			switch {
			case s.Name == HomeSection && s.IsPage():
				p.add(rel, path.Join("content", inner), false)
			case s.IsPage():
				p.add(rel, path.Join("content", s.Name, inner), false)
			case strings.HasPrefix(inner, s.Name+"/"):
				p.add(rel, path.Join("content", inner), false)
			default:
				p.Notes = append(p.Notes, fmt.Sprintf("%s stays: one site has no place for it", rel))
			}
		})
		if err != nil {
			return err
		}
		for _, f := range siteFolders {
			err := walkFiles(dir, path.Join(root, f), func(rel string) {
				if _, gen := m.Files[rel]; !gen {
					p.add(rel, strings.TrimPrefix(rel, root+"/"), false)
				}
			})
			if err != nil {
				return err
			}
		}
	}
	p.Notes = append(p.Notes, fmt.Sprintf("%s becomes the config of the one site; sections/<name>/config.yaml stay in sections/, unused",
		filepath.Base(HugoConfigPath(dir, c))))
	if base := SectionBaseURL(dir, HomeSection); base != "" {
		if root := readConfigMap(HugoConfigPath(dir, c)); lookup(root, "baseURL") == nil {
			p.Notes = append(p.Notes, fmt.Sprintf("baseURL %s, the main domain's, goes into %s", base, filepath.Base(HugoConfigPath(dir, c))))
		}
	}
	if slices.ContainsFunc(c.Sections, func(s Section) bool { return s.Name == HomeSection }) {
		p.Notes = append(p.Notes, `the page section "home" is removed: its pages become the site's own`)
	}
	return nil
}

// add plans a file. Two files bound for one place merge when their bytes
// are the same (the second is Same), else conflict (check).
func (p *LayoutPlan) add(from, to string, copy bool) {
	p.Moves = append(p.Moves, Move{From: from, To: to, Copy: copy})
}

// check marks each move whose destination holds its bytes already and lists
// destinations that hold others: on disk, or from an earlier move of the plan.
func (p *LayoutPlan) check(dir string) error {
	planned := map[string]string{} // To → From of the move that writes it
	for i := range p.Moves {
		mv := &p.Moves[i]
		if from, ok := planned[mv.To]; ok {
			same, err := sameBytes(filepath.Join(dir, from), filepath.Join(dir, mv.From))
			if err != nil {
				return err
			}
			if !same {
				p.Conflicts = append(p.Conflicts, fmt.Sprintf("%s: from %s and from %s", mv.To, from, mv.From))
			}
			mv.Same = true
			continue
		}
		planned[mv.To] = mv.From
		dst := filepath.Join(dir, filepath.FromSlash(mv.To))
		fi, err := os.Lstat(dst)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if fi.Mode().IsRegular() {
			same, err := sameBytes(dst, filepath.Join(dir, filepath.FromSlash(mv.From)))
			if err != nil {
				return err
			}
			if same {
				mv.Same = true
				continue
			}
		}
		p.Conflicts = append(p.Conflicts, mv.To+": exists")
	}
	return nil
}

// SwitchLayout switches the site in dir to layout to: it moves the files of
// PlanLayout's plan, keeps the record of generated files in step, and saves
// site.toml. With conflicts it changes nothing and returns ErrLayoutConflict.
// c is updated to the new layout.
func SwitchLayout(dir string, c *Config, to string) (*LayoutPlan, error) {
	p, err := PlanLayout(dir, c, to)
	if err != nil {
		return nil, err
	}
	if len(p.Conflicts) > 0 {
		return p, fmt.Errorf("%w: %s", ErrLayoutConflict, strings.Join(p.Conflicts, "; "))
	}
	homeBase := SectionBaseURL(dir, HomeSection)
	m, err := readManifest(dir)
	if err != nil {
		return nil, err
	}
	var emptied []string
	for _, mv := range p.Moves {
		src := filepath.Join(dir, filepath.FromSlash(mv.From))
		dst := filepath.Join(dir, filepath.FromSlash(mv.To))
		switch {
		case mv.Same && mv.Copy:
		case mv.Same:
			if err := os.Remove(src); err != nil {
				return nil, err
			}
		case mv.Copy:
			if err := copyFile(src, dst); err != nil {
				return nil, err
			}
		default:
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return nil, err
			}
			if err := os.Rename(src, dst); err != nil {
				return nil, err
			}
		}
		if !mv.Copy {
			emptied = append(emptied, filepath.Dir(src))
			if sum, ok := m.Files[mv.From]; ok {
				delete(m.Files, mv.From)
				m.Files[mv.To] = sum
			}
		}
	}
	for _, d := range emptied {
		removeEmptyParents(dir, d)
	}
	if err := writeManifest(dir, m); err != nil {
		return nil, err
	}

	nc := c.switched(p.To)
	if nc.Domains() {
		// The main domain keeps the address of the one site.
		if base := lookup(readConfigMap(HugoConfigPath(dir, c)), "baseURL"); base != nil && !exists(filepath.Join(SectionDir(dir, HomeSection), SectionConfigName)) {
			if s, ok := base.(string); ok && s != "" {
				if err := os.MkdirAll(SectionDir(dir, HomeSection), 0o755); err != nil {
					return nil, err
				}
				if err := os.WriteFile(filepath.Join(SectionDir(dir, HomeSection), SectionConfigName), sectionConfigAt(nc, 0, s), 0o644); err != nil {
					return nil, err
				}
			}
		}
		if err := EnsureSectionSites(dir, nc); err != nil {
			return nil, err
		}
	} else if homeBase != "" {
		if err := addBaseURL(HugoConfigPath(dir, nc), homeBase); err != nil {
			p.Notes = append(p.Notes, fmt.Sprintf("set baseURL %s in the Hugo config yourself: %v", homeBase, err))
		}
	}
	if err := SaveConfig(dir, nc); err != nil {
		return nil, err
	}
	*c = *nc
	return p, nil
}

// switched is a copy of c with layout to: home first for domains, home
// removed for one site.
func (c *Config) switched(to string) *Config {
	nc := *c
	nc.Sections = slices.Clone(c.Sections)
	nc.homeAdded = false
	if to == LayoutDomains {
		nc.Layout = LayoutDomains
		nc.ensureHome()
		return &nc
	}
	nc.Layout = ""
	nc.Sections = slices.DeleteFunc(nc.Sections, func(s Section) bool { return s.Name == HomeSection && s.IsPage() })
	return &nc
}

// addBaseURL sets baseURL in the Hugo config file p when it has none.
func addBaseURL(p, base string) error {
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if lookup(parseConfigMap(p, b), "baseURL") != nil {
		return nil
	}
	var s string
	switch {
	case isYAML(p):
		s, _ = addYAML(string(b), "baseURL", false, base)
	case strings.EqualFold(filepath.Ext(p), ".toml"):
		s, _ = addTOML(string(b), "baseURL", false, base)
	default:
		return fmt.Errorf("%s: only TOML and YAML are written", filepath.Base(p))
	}
	if err := CheckConfigText(p, s); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(s), 0o644)
}

// walkFiles calls fn with the slash path, from dir, of every regular file
// under dir/sub; a missing sub has none. Links are left alone.
func walkFiles(dir, sub string, fn func(rel string)) error {
	root := filepath.Join(dir, filepath.FromSlash(sub))
	if !exists(root) {
		return nil
	}
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			fn(filepath.ToSlash(rel))
		}
		return nil
	})
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func sameBytes(a, b string) (bool, error) {
	x, err := os.ReadFile(a)
	if err != nil {
		return false, err
	}
	y, err := os.ReadFile(b)
	if err != nil {
		return false, err
	}
	return bytes.Equal(x, y), nil
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
