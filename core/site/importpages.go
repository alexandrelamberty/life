package site

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"

	"life/core/items"
	"life/core/model"
	"life/core/render"
	"life/core/store"
)

// Moving the pages you wrote into Life (decision 0129): each page file of
// the site folder (a page section's pages, an items section's
// introduction, the site's own pages in one site) becomes a page item with
// its place, its frontmatter's title, description, date, weight and menu,
// and the files of its bundle as attachments. The file is removed once its
// item is saved, so the next build writes that place from the item.

// ImportedPage is one page file and the item it became.
type ImportedPage struct {
	File    string   `json:"file"` // slash path from the site folder
	Title   string   `json:"title"`
	Section string   `json:"section"`
	Path    string   `json:"path"`
	Files   []string `json:"files,omitempty"` // bundle files attached, slash paths
	ID      string   `json:"id,omitempty"`    // the item; "" in a dry run
	// Extra are frontmatter keys kept as the item's extra keys that are
	// not on the site any more (layout and type are, decision 0133).
	Extra []string `json:"extra,omitempty"`
}

// SkippedPage is a page file left where it is, and why.
type SkippedPage struct {
	File   string `json:"file"`
	Reason string `json:"reason"`
}

// PageImport is what ImportPages did, or would do.
type PageImport struct {
	Pages   []ImportedPage `json:"pages"`
	Skipped []SkippedPage  `json:"skipped,omitempty"`
}

// pageCandidate is a page file found in the site folder.
type pageCandidate struct {
	file       string   // on disk
	rel        string   // slash path from the site folder
	section    string   // "" = the site's root (one site)
	path       string   // "" = the section's own page
	bundle     []string // files on disk that go with it
	bundleRoot string
}

// ImportPages makes a page item of every page file in the site folder dir,
// in notebook ("" = the default). A file a build wrote and nobody changed
// is not a page you wrote and stays. dry: report only.
func ImportPages(ctx context.Context, svc *items.Service, dir string, c *Config, notebook string, dry bool) (*PageImport, error) {
	cands, skipped, err := pageCandidates(dir, c)
	if err != nil {
		return nil, err
	}
	res := &PageImport{Skipped: skipped}
	taken, err := pagePlaces(ctx, svc.DB)
	if err != nil {
		return nil, err
	}
	for _, pc := range cands {
		place := pc.section + "/" + pc.path
		if taken[place] {
			res.Skipped = append(res.Skipped, SkippedPage{pc.rel, "a page item already has this place"})
			continue
		}
		raw, err := os.ReadFile(pc.file)
		if err != nil {
			return nil, err
		}
		it, extra, err := pageItem(svc, raw, pc)
		if err != nil {
			res.Skipped = append(res.Skipped, SkippedPage{pc.rel, err.Error()})
			continue
		}
		ip := ImportedPage{File: pc.rel, Title: it.Title, Section: pc.section, Path: pc.path, Extra: extra}
		for _, f := range pc.bundle {
			if rel, err := filepath.Rel(dir, f); err == nil {
				ip.Files = append(ip.Files, filepath.ToSlash(rel))
			}
		}
		taken[place] = true
		if dry {
			res.Pages = append(res.Pages, ip)
			continue
		}
		if err := svc.Save(ctx, it, notebook); err != nil {
			return nil, fmt.Errorf("%s: %w", pc.rel, err)
		}
		ip.ID = it.ID
		// Its files, then the body pointing at them.
		names := map[string]string{} // name in the bundle → attachment ID
		for _, f := range pc.bundle {
			r, err := os.Open(f)
			if err != nil {
				return nil, err
			}
			a, err := svc.Attach(ctx, it.ID, filepath.Base(f), r, false)
			r.Close()
			if err != nil {
				return nil, fmt.Errorf("%s: %w", f, err)
			}
			rel, _ := filepath.Rel(pc.bundleRoot, f)
			names[filepath.ToSlash(rel)] = a.ID
		}
		if len(names) > 0 {
			saved, err := svc.DB.Item(ctx, it.ID)
			if err != nil {
				return nil, err
			}
			if body := linkBundleFiles(saved.Body, names); body != saved.Body {
				saved.Body = body
				if err := svc.Save(ctx, saved, ""); err != nil {
					return nil, fmt.Errorf("%s: %w", pc.rel, err)
				}
			}
		}
		for _, f := range append([]string{pc.file}, pc.bundle...) {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			removeEmptyParents(dir, filepath.Dir(f))
		}
		res.Pages = append(res.Pages, ip)
	}
	return res, nil
}

// pagePlaces are the places page items already have: section + "/" + path.
func pagePlaces(ctx context.Context, db *store.DB) (map[string]bool, error) {
	its, err := db.Items(ctx, store.ItemFilter{Type: model.TypePage, Archived: store.ArchivedInclude})
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, it := range its {
		m := it.Meta.(*model.PageMeta)
		out[m.Section+"/"+m.Path] = true
	}
	return out, nil
}

// pageCandidates finds the page files of the site, in path order.
func pageCandidates(dir string, c *Config) ([]pageCandidate, []SkippedPage, error) {
	old, err := readManifest(dir)
	if err != nil {
		return nil, nil, err
	}
	var out []pageCandidate
	var skipped []SkippedPage
	untouched := func(f string) bool { // written by a build, never changed
		rel, err := filepath.Rel(dir, f)
		if err != nil {
			return false
		}
		sum, ours := old.Files[filepath.ToSlash(rel)]
		return ours && fileHasSum(f, sum)
	}
	add := func(root, section string, sections map[string]bool) error {
		found, skip, err := walkPages(dir, root, section, sections)
		if err != nil {
			return err
		}
		skipped = append(skipped, skip...)
		for _, pc := range found {
			if !untouched(pc.file) {
				out = append(out, pc)
			}
		}
		return nil
	}
	sectionNames := map[string]bool{}
	for _, s := range c.Sections {
		sectionNames[s.Name] = true
	}
	for _, s := range c.Sections {
		if s.IsPage() {
			content, _, err := pageRoots(dir, c, s.Name)
			if err != nil {
				return nil, nil, err
			}
			if err := add(content, s.Name, nil); err != nil {
				return nil, nil, err
			}
			continue
		}
		intro, err := IntroFilePath(dir, c, s.Name)
		if err != nil {
			return nil, nil, err
		}
		if _, err := os.Stat(intro); err == nil && !untouched(intro) {
			rel, _ := filepath.Rel(dir, intro)
			out = append(out, pageCandidate{file: intro, rel: filepath.ToSlash(rel), section: s.Name, bundleRoot: filepath.Dir(intro)})
		}
	}
	if !c.Domains() { // the site's own pages, outside every section
		if err := add(filepath.Join(dir, "content"), "", sectionNames); err != nil {
			return nil, nil, err
		}
	}
	slices.SortFunc(out, func(a, b pageCandidate) int { return strings.Compare(a.rel, b.rel) })
	return out, skipped, nil
}

// walkPages lists the pages under root (a content folder): _index.md is
// the section's own page, <p>/index.md (or _index.md) and <p>.md the page
// at p; the files of a bundle go with its page. Folders named in skipDirs
// (other sections, at the top) are left out.
func walkPages(dir, root, section string, skipDirs map[string]bool) ([]pageCandidate, []SkippedPage, error) {
	var out []pageCandidate
	var skipped []SkippedPage
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return nil, nil, nil
	}
	isPageMD := func(name string) bool {
		ext := strings.ToLower(path.Ext(name))
		return ext == ".md" || ext == ".markdown"
	}
	hasIndex := func(d string) string {
		for _, n := range []string{"index.md", "_index.md"} {
			if _, err := os.Stat(filepath.Join(d, n)); err == nil {
				return n
			}
		}
		return ""
	}
	// bundleFiles are the files of the bundle in d: not Markdown, not in a
	// folder that is a page of its own; only d's own files for a branch
	// bundle whose folders are other pages.
	bundleFiles := func(d string, top bool) []string {
		var fs_ []string
		filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if strings.HasPrefix(e.Name(), ".") && p != d {
				if e.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if e.IsDir() {
				if p != d && (top || hasIndex(p) != "") {
					return filepath.SkipDir
				}
				return nil
			}
			if !isPageMD(e.Name()) && e.Type().IsRegular() {
				fs_ = append(fs_, p)
			}
			return nil
		})
		return fs_
	}
	rel := func(f string) string {
		r, _ := filepath.Rel(dir, f)
		return filepath.ToSlash(r)
	}
	err := filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(e.Name(), ".") && p != root {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		r, _ := filepath.Rel(root, p)
		r = filepath.ToSlash(r)
		if e.IsDir() {
			if skipDirs[r] {
				return filepath.SkipDir
			}
			return nil
		}
		if !isPageMD(e.Name()) {
			return nil
		}
		d, name := path.Split(r)
		d = strings.TrimSuffix(d, "/")
		pc := pageCandidate{file: p, rel: rel(p), section: section, bundleRoot: filepath.Dir(p)}
		switch {
		case d == "" && name == "_index.md":
			pc.bundle = bundleFiles(root, true)
		case name == "index.md" || name == "_index.md":
			if d != "" && hasIndex(filepath.Dir(p)) != name {
				skipped = append(skipped, SkippedPage{pc.rel, "a folder with both index.md and _index.md"})
				return nil
			}
			pc.path = d
			pc.bundle = bundleFiles(filepath.Dir(p), name == "_index.md")
		case d != "" && hasIndex(filepath.Join(root, filepath.FromSlash(d))) != "":
			return nil // a resource of the bundle's page, not a page
		default:
			pc.path = strings.TrimSuffix(r, path.Ext(r))
			pc.bundleRoot = filepath.Dir(p)
		}
		if !validPagePath(pc.path) {
			skipped = append(skipped, SkippedPage{pc.rel, fmt.Sprintf("%q is not a page path: lower-case letters, digits, - and _ in at most %d levels", pc.path, model.MaxPageDepth)})
			return nil
		}
		out = append(out, pc)
		return nil
	})
	return out, skipped, err
}

// validPagePath checks a path as PageMeta does.
func validPagePath(p string) bool {
	m := model.PageMeta{WebFields: model.WebFields{Status: model.WebDraft}, Path: p}
	return m.Validate() == nil
}

// pageItem makes the page item of a page file: frontmatter title,
// description, summary, date, draft, weight and menu fill its fields; the
// other keys become extra keys.
func pageItem(svc *items.Service, raw []byte, pc pageCandidate) (*model.Item, []string, error) {
	fm, body, err := splitFrontmatter(raw)
	if err != nil {
		return nil, nil, err
	}
	it, err := svc.NewItem(model.TypePage)
	if err != nil {
		return nil, nil, err
	}
	m := it.Meta.(*model.PageMeta)
	m.Section, m.Path, m.Status = pc.section, pc.path, model.WebPublished
	it.Body = body
	var extra []string
	for _, k := range sortedKeys(fm) {
		v := fm[k]
		switch k {
		case "title":
			it.Title = fmt.Sprint(v)
		case "description", "summary":
			if s, ok := v.(string); ok && m.Summary == "" {
				m.Summary = cleanSummary(s)
			}
		case "date", "publishDate":
			if d := dateOf(v); d != "" && (m.Published == "" || k == "publishDate") {
				m.Published = d
			}
		case "draft":
			if b, ok := v.(bool); ok && b {
				m.Status = model.WebDraft
			}
		case "weight":
			if n, ok := intOf(v); ok && n >= -model.MaxPageWeight && n <= model.MaxPageWeight {
				m.Weight = n
			}
		case "menu", "menus":
			if v != nil && v != false {
				m.Menu = "true"
				if mm, ok := v.(map[string]any); ok && m.Weight == 0 {
					if main, ok := mm["main"].(map[string]any); ok {
						if n, ok := intOf(main["weight"]); ok && n >= -model.MaxPageWeight && n <= model.MaxPageWeight {
							m.Weight = n
						}
					}
				}
			}
		case "lastmod", "layout", "type", "slug", "url", "aliases", "id", "tags", "categories":
			if k == "tags" {
				for _, t := range listOf(v) {
					if tag := model.NormalizeTag(t); model.ValidateTag(tag) == nil && !slices.Contains(it.Tags, tag) {
						it.Tags = append(it.Tags, tag)
					}
				}
				continue
			}
			fallthrough
		default:
			if reservedPageKey(k) {
				continue
			}
			jv, err := jsonValue(v)
			if err != nil {
				continue
			}
			it.Extra[k] = jv
			if k != "layout" && k != "type" { // these still reach the page (decision 0133)
				extra = append(extra, k)
			}
		}
	}
	if strings.TrimSpace(it.Title) == "" {
		it.Title = pageTitle(pc)
	}
	return it, extra, nil
}

// pageTitle is a title for a page file without one: its place's last level.
func pageTitle(pc pageCandidate) string {
	name := path.Base(pc.path)
	if pc.path == "" {
		name = pc.section
	}
	if name == "" || name == "." {
		return "Home"
	}
	r := []rune(strings.ReplaceAll(name, "-", " "))
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// reservedPageKey: frontmatter keys that are Life's own fields.
func reservedPageKey(k string) bool {
	switch k {
	case "id", "type", "title", "collection", "tags", "links", "pinned", "archived", "created", "updated", "rev":
		return true
	}
	for _, f := range model.MetaFields(&model.PageMeta{}) {
		if f.Name == k {
			return true
		}
	}
	return false
}

// splitFrontmatter splits a Hugo page into its frontmatter (YAML between
// ---, TOML between +++, or none) and its body.
func splitFrontmatter(raw []byte) (map[string]any, string, error) {
	s := strings.TrimPrefix(string(raw), "\ufeff")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	fm := map[string]any{}
	for _, d := range []string{"---", "+++"} {
		if !strings.HasPrefix(s, d+"\n") {
			continue
		}
		rest := s[len(d)+1:]
		end := strings.Index(rest, "\n"+d+"\n")
		head, body := "", ""
		switch {
		case strings.HasPrefix(rest, d+"\n"):
			head, body = "", rest[len(d)+1:]
		case end >= 0:
			head, body = rest[:end], rest[end+len(d)+2:]
		case strings.HasSuffix(rest, "\n"+d):
			head, body = strings.TrimSuffix(rest, "\n"+d), ""
		default:
			return nil, "", fmt.Errorf("frontmatter not closed with %s", d)
		}
		var err error
		if d == "---" {
			err = yaml.Unmarshal([]byte(head), &fm)
		} else {
			err = toml.Unmarshal([]byte(head), &fm)
		}
		if err != nil {
			return nil, "", fmt.Errorf("frontmatter: %w", err)
		}
		if fm == nil {
			fm = map[string]any{}
		}
		return fm, strings.TrimPrefix(body, "\n"), nil
	}
	return fm, s, nil
}

func sortedKeys(m map[string]any) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

// cleanSummary makes a description a valid summary: no control characters
// but newlines, at most model.MaxSummary characters.
func cleanSummary(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' {
			return ' '
		}
		return r
	}, strings.TrimSpace(s))
	if utf8.RuneCountInString(s) > model.MaxSummary {
		s = string([]rune(s)[:model.MaxSummary])
	}
	return s
}

// dateOf reads a frontmatter date: a time or a string starting with
// YYYY-MM-DD.
func dateOf(v any) model.Date {
	switch x := v.(type) {
	case time.Time:
		return model.DateOf(x)
	case toml.LocalDate:
		return model.Date(x.String())
	case toml.LocalDateTime:
		return model.Date(x.LocalDate.String())
	case string:
		if len(x) >= 10 {
			if d := model.Date(x[:10]); d.Validate() == nil {
				return d
			}
		}
	}
	return ""
}

func intOf(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		if x == float64(int(x)) {
			return int(x), true
		}
	}
	return 0, false
}

func listOf(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// jsonValue makes a frontmatter value an extra value: as JSON reads it.
func jsonValue(v any) (any, error) {
	if t, ok := v.(time.Time); ok {
		return t.Format(time.RFC3339), nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var out any
	return out, dec.Decode(&out)
}

// bundleRef matches a reference to a bundle file in a page: a Markdown
// link or image target, or a shortcode's src.
var bundleRef = regexp.MustCompile(`(\]\()([^)\s"]+)((?:\s+"[^"]*")?\))|(src=)"([^"]+)"|(src=)([^\s"}>]+)`)

// linkBundleFiles points a page's references to its bundle files at their
// attachments: ](photo.jpg) → ](attachment:<id>), src="photo.jpg" →
// attachment:<id>.
func linkBundleFiles(body string, names map[string]string) string {
	return bundleRef.ReplaceAllStringFunc(body, func(m string) string {
		g := bundleRef.FindStringSubmatch(m)
		switch {
		case g[1] != "":
			if id, ok := names[strings.TrimPrefix(g[2], "./")]; ok {
				return g[1] + render.AttachmentScheme + id + g[3]
			}
		case g[4] != "":
			if id, ok := names[strings.TrimPrefix(g[5], "./")]; ok {
				return render.AttachmentScheme + id
			}
		case g[6] != "":
			if id, ok := names[strings.TrimPrefix(g[7], "./")]; ok {
				return render.AttachmentScheme + id
			}
		}
		return m
	})
}
