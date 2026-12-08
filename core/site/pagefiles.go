package site

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"life/core/render"
	"life/core/sheet"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"
)

// A page section's files are yours (decision 0042): its pages in Markdown,
// the files they use, and data files for the theme's shortcodes. They are
// named by a slash path in one of two folders:
//
//	content/_index.md        the section's page
//	content/cv/index.md      a page under it, at /cv/ (/<name>/cv/ in one site)
//	content/cv/photo.jpg     a file of that page, for {{< image src="photo.jpg" >}}
//	data/movies.json         a data file, hugo.Data.movies in templates
//
// With layout = "domains" the folders are sections/<name>/content and
// sections/<name>/data; in one site content/<name> and the site's data/,
// which every section shares.
const (
	PageContentDir = "content"
	PageDataDir    = "data"
	PageIndex      = "content/_index.md"
	maxPageText    = 1 << 20 // text a page file may hold to be edited
)

// PageFile is one file of a page section.
type PageFile struct {
	Path string // content/cv/index.md
	Size int64
	Text bool   // a page or data file that can be edited as text
	Kind string // the shortcode that shows it: image, audio, video, pdf, sheet, text, model, file; "" for pages and data
}

var (
	// ErrBadPagePath: the path leaves the section's folders or names one of them.
	ErrBadPagePath = errors.New("a path in content/ or data/ is needed")
	pageSlugRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	dataExts       = map[string]bool{".json": true, ".yaml": true, ".yml": true, ".toml": true}
	textExts       = map[string]bool{".md": true, ".markdown": true, ".html": true, ".txt": true, ".csv": true,
		".json": true, ".yaml": true, ".yml": true, ".toml": true}
)

// pageRoots are the folders of a page section: content and data.
func pageRoots(dir string, c *Config, section string) (content, data string, err error) {
	if _, err := PageFilePath(dir, c, section); err != nil {
		return "", "", err
	}
	if c.Domains() {
		root := SectionDir(dir, section)
		return filepath.Join(root, "content"), filepath.Join(root, "data"), nil
	}
	return filepath.Join(dir, "content", section), filepath.Join(dir, "data"), nil
}

// resolvePage turns a page file's slash path into a path on disk, inside the
// section's folders, refusing "..", absolute paths, hidden names and links
// out of the folder.
func resolvePage(dir string, c *Config, section, rel string) (string, error) {
	content, data, err := pageRoots(dir, c, section)
	if err != nil {
		return "", err
	}
	clean := path.Clean(strings.ReplaceAll(rel, "\\", "/"))
	if clean != rel || strings.HasPrefix(clean, "/") {
		return "", fmt.Errorf("%q: %w", rel, ErrBadPagePath)
	}
	area, sub, ok := strings.Cut(clean, "/")
	if !ok || sub == "" {
		return "", fmt.Errorf("%q: %w", rel, ErrBadPagePath)
	}
	for _, part := range strings.Split(sub, "/") {
		if part == ".." || strings.HasPrefix(part, ".") {
			return "", fmt.Errorf("%q: %w", rel, ErrBadPagePath)
		}
	}
	var root string
	switch area {
	case PageContentDir:
		root = content
	case PageDataDir:
		root = data
		if !dataExts[strings.ToLower(path.Ext(sub))] {
			return "", fmt.Errorf("%q: a data file is .json, .yaml or .toml", rel)
		}
	default:
		return "", fmt.Errorf("%q: %w", rel, ErrBadPagePath)
	}
	p := filepath.Join(root, filepath.FromSlash(sub))
	// A link in the way must not lead out of the folder.
	if real, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
		rootReal, rerr := filepath.EvalSymlinks(root)
		if rerr != nil {
			return "", rerr
		}
		if r, err := filepath.Rel(rootReal, real); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("%q: %w", rel, ErrBadPagePath)
		}
	}
	if fi, err := os.Lstat(p); err == nil && !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%q is not a file", rel)
	}
	return p, nil
}

// PageFileDiskPath is where a page section's file is on disk.
func PageFileDiskPath(dir string, c *Config, section, rel string) (string, error) {
	return resolvePage(dir, c, section, rel)
}

// ListPageFiles lists a page section's files, pages first by path, then
// data files. A content/_index.md not written yet is listed, with size 0.
func ListPageFiles(dir string, c *Config, section string) ([]PageFile, error) {
	content, data, err := pageRoots(dir, c, section)
	if err != nil {
		return nil, err
	}
	var out []PageFile
	hasIndex := false
	for _, a := range []struct{ name, root string }{{PageContentDir, content}, {PageDataDir, data}} {
		err := filepath.WalkDir(a.root, func(p string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) && p == a.root {
				return nil
			}
			if err != nil {
				return err
			}
			if strings.HasPrefix(d.Name(), ".") && p != a.root {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			rel, _ := filepath.Rel(a.root, p)
			sp := a.name + "/" + filepath.ToSlash(rel)
			if a.name == PageDataDir && !dataExts[strings.ToLower(path.Ext(sp))] {
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return err
			}
			hasIndex = hasIndex || sp == PageIndex
			out = append(out, PageFile{Path: sp, Size: fi.Size(), Text: textExts[strings.ToLower(path.Ext(sp))], Kind: pageFileKind(sp)})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if !hasIndex {
		out = append(out, PageFile{Path: PageIndex, Text: true})
	}
	sort.SliceStable(out, func(i, j int) bool { return pageOrder(out[i].Path) < pageOrder(out[j].Path) })
	return out, nil
}

// pageOrder sorts the section's page first, then by folder, a folder's page
// (index.md, _index.md) before its files, data last.
func pageOrder(p string) string {
	d, f := path.Split(p)
	rank := "1"
	if f == "index.md" || f == "_index.md" {
		rank = "0"
	}
	if strings.HasPrefix(p, PageDataDir+"/") {
		d = "~" + d
	}
	return d + "\x00" + rank + f
}

// ReadPageFile reads a page section's text file; content/_index.md before
// you write it is the starter a build would write.
func ReadPageFile(dir string, c *Config, section, rel string) (string, error) {
	p, err := resolvePage(dir, c, section, rel)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) && rel == PageIndex {
		for _, s := range c.Sections {
			if s.Name == section {
				return PageStarter(s), nil
			}
		}
	}
	if err != nil {
		return "", err
	}
	if len(b) > maxPageText || !utf8.Valid(b) {
		return "", fmt.Errorf("%s is not a text file to edit here", rel)
	}
	return string(b), nil
}

// WritePageFile writes a page section's text file, making its folders. A
// data file must parse (JSON, YAML or TOML, as its extension says).
func WritePageFile(dir string, c *Config, section, rel, text string) error {
	p, err := resolvePage(dir, c, section, rel)
	if err != nil {
		return err
	}
	if !textExts[strings.ToLower(filepath.Ext(p))] {
		return fmt.Errorf("%s is not a text file to edit here", rel)
	}
	if strings.HasPrefix(rel, PageDataDir+"/") {
		if err := checkDataText(p, text); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(text), 0o644)
}

// NewSubpage makes content/<name>/index.md, a page at /<name>/ with its own
// folder for its files, and returns its path. name is lower-case letters,
// digits, - and _.
func NewSubpage(dir string, c *Config, section, name, title string) (string, error) {
	if !pageSlugRe.MatchString(name) {
		return "", fmt.Errorf("page name %q: lower-case letters, digits, - and _", name)
	}
	rel := PageContentDir + "/" + name + "/index.md"
	p, err := resolvePage(dir, c, section, rel)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Dir(p)); err == nil {
		return "", fmt.Errorf("content/%s exists already", name)
	}
	if title == "" {
		title = name
	}
	return rel, WritePageFile(dir, c, section, rel, PageStarter(Section{Name: name, Title: title}))
}

// AddPageFile copies a file of this computer into a folder of the section
// ("content", "content/cv", "data"), under its own name, and returns its
// path. A file of that name is replaced.
func AddPageFile(dir string, c *Config, section, folder, src string) (string, error) {
	rel := path.Join(folder, filepath.Base(src))
	p, err := resolvePage(dir, c, section, rel)
	if err != nil {
		return "", err
	}
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	if fi, err := in.Stat(); err != nil || !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a file", src)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".add-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		return "", err
	}
	if pageFileKind(rel) == "sheet" {
		if err := writeSheetJSON(p); err != nil {
			return rel, fmt.Errorf("%s added, but its table is not readable: %w", rel, err)
		}
	}
	return rel, nil
}

// pageFileKind is the shortcode for a file of a page, as Life's app picks
// it; "" for a page, a data file or a sheet's table.
func pageFileKind(rel string) string {
	if !strings.HasPrefix(rel, PageContentDir+"/") || isPage(rel) {
		return ""
	}
	if base, ok := strings.CutSuffix(rel, ".json"); ok && pageFileKind(base) == "sheet" {
		return "" // a sheet's table
	}
	ext := strings.ToLower(path.Ext(rel))
	mt := mime.TypeByExtension(ext)
	if ext == ".csv" {
		mt = "text/csv"
	}
	return render.KindOfFile(mt, path.Base(rel))
}

func isPage(rel string) bool {
	return strings.EqualFold(path.Ext(rel), ".md") || strings.EqualFold(path.Ext(rel), ".markdown")
}

// writeSheetJSON writes the table of a CSV or XLSX file next to it,
// <file>.json, for {{< sheet src="x.csv" data="x.csv.json" >}}.
func writeSheetJSON(p string) error {
	data, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	mt := mime.TypeByExtension(strings.ToLower(filepath.Ext(p)))
	if strings.EqualFold(filepath.Ext(p), ".csv") {
		mt = "text/csv"
	}
	book, err := sheet.Read(data, mt, "", sheet.DefaultLimits)
	if err != nil {
		return err
	}
	b, err := json.Marshal(book)
	if err != nil {
		return err
	}
	return os.WriteFile(p+".json", append(b, '\n'), 0o644)
}

// RemovePageFile deletes a page section's file and the folders it leaves
// empty. Without content/_index.md the next build writes the starter again.
func RemovePageFile(dir string, c *Config, section, rel string) error {
	p, err := resolvePage(dir, c, section, rel)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil {
		return err
	}
	if pageFileKind(rel) == "sheet" {
		os.Remove(p + ".json") // its table, if added here
	}
	content, data, _ := pageRoots(dir, c, section)
	for d := filepath.Dir(p); inside(content, d) || inside(data, d); d = filepath.Dir(d) {
		if os.Remove(d) != nil {
			break // not empty
		}
	}
	return nil
}

// inside reports whether p is a folder below root (not root itself).
func inside(root, p string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && r != "." && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}

// checkDataText parses a data file as its extension says: a list or a map.
func checkDataText(file, text string) error {
	var v any
	var err error
	switch strings.ToLower(filepath.Ext(file)) {
	case ".json":
		err = json.Unmarshal([]byte(text), &v)
	case ".toml":
		err = toml.Unmarshal([]byte(text), &v)
	default:
		err = yaml.Unmarshal([]byte(text), &v)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	return nil
}
