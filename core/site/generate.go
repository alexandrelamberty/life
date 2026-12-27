package site

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"life/core/blobs"
	"life/core/exportfmt"
	"life/core/model"
	"life/core/office"
	"life/core/render"
	"life/core/sheet"
	"life/core/store"
)

// hugoFiles are the layouts every items section gets: the app's
// shortcodes (layouts/shortcodes/<kind>.html), the partial they share and
// the alert render hook (layouts/_default/_markup, decision 0055). all: because
// go:embed leaves out names that start with _ otherwise.
//
//go:embed all:hugofiles
var hugoFiles embed.FS

// siteStatic is what a section with diagrams gets under static/life/
// (decision 0056): the script that draws them and the libraries it loads,
// kept gzipped here (scripts/vendor-site-js.sh) and written out whole.
//
//go:embed sitestatic
var siteStatic embed.FS

// diagramFiles maps each of siteStatic's files to its path under static/.
func diagramFiles() (map[string][]byte, error) {
	out := map[string][]byte{}
	err := fs.WalkDir(siteStatic, "sitestatic", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Base(p) == "VERSIONS" {
			return err
		}
		b, err := siteStatic.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.HasSuffix(p, ".gz") {
			zr, err := gzip.NewReader(bytes.NewReader(b))
			if err != nil {
				return err
			}
			if b, err = io.ReadAll(zr); err != nil {
				return err
			}
			p = strings.TrimSuffix(p, ".gz")
		}
		out[path.Join("static", strings.TrimPrefix(p, "sitestatic/"))] = b
		return nil
	})
	return out, err
}

// layoutFiles maps each of hugoFiles to its path under layouts/.
func layoutFiles() map[string][]byte {
	out := map[string][]byte{}
	fs.WalkDir(hugoFiles, "hugofiles", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := hugoFiles.ReadFile(p)
			out[path.Join("layouts", strings.TrimPrefix(p, "hugofiles/"))] = b
		}
		return nil
	})
	return out
}

// stateDir holds what the generator knows about its last run.
const (
	stateDir     = ".life-site"
	manifestName = "generated.json"
)

// manifest maps each file the generator wrote (slash path from the site
// folder) to the SHA-256 of its content.
type manifest struct {
	Files map[string]string `json:"files"`
}

// Result is what a build did (or, dry, would do).
type Result struct {
	Pages     []Page
	Elsewhere []*model.Item // marked published, in no section's notebook
	Scheduled []*model.Item // website items published on a later day (decision 0127)
	Written   int           // files written (unchanged files are skipped)
	Removed   int           // files of earlier builds no longer published
	// MissingFiles are attachments not on this device and not
	// downloadable; their pages link to a file that is not there.
	MissingFiles []string
	// Notes are changes to your files to tell you about, such as the
	// title moved from site.toml into the Hugo config (Targets).
	Notes []string
}

// ErrNotOwned means a page would overwrite a file the generator did not write.
var ErrNotOwned = errors.New("file exists and was not written by life site build; rename the page (extra key slug) or move the file")

// ErrPageFile means a page item would replace a section page you wrote:
// move it into Life first (life site import-pages, decision 0129).
var ErrPageFile = errors.New("a page item takes this section page, which is yours: move it into Life with life site import-pages, or remove it")

// photoExt are the pictures whose copies lose their GPS data (stripGPS).
var photoExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true}

// output is one file to write: data, or an attachment to copy.
type output struct {
	data []byte
	sum  string // attachment SHA-256 when data is nil
	keep bool   // a section page the user may own: never overwrite theirs
}

// Generate writes the Hugo content of the site in dir: a page bundle per
// published item (content/<section>/<slug>/index.md and its attachments),
// an _index.md per section that has pages and per page section unless you
// wrote one, and the life-embed shortcode. With layout domains all of it
// goes under sections/<name>/, each section a Hugo site of its own. Files of earlier builds that are no longer published are
// removed unless you changed them; files you wrote are never touched. dry: plan only.
func Generate(ctx context.Context, db *store.DB, dir string, c *Config, files exportfmt.Files, dry bool) (*Result, error) {
	sel, err := Select(ctx, db, c)
	if err != nil {
		return nil, err
	}
	res := &Result{Pages: sel.Pages, Elsewhere: sel.Elsewhere, Scheduled: sel.Scheduled}
	byID := map[string]Page{}
	for _, p := range sel.Pages {
		byID[p.Item.ID] = p
	}
	lookup := Lookup{
		Attachment: func(id string) (*model.Attachment, bool) {
			a, err := db.Attachment(ctx, id)
			return a, err == nil
		},
		Page: func(id string) (Page, bool) { p, ok := byID[id]; return p, ok },
	}

	if c.Domains() {
		lookup.Base = func(section string) string { return SectionBaseURL(dir, section) }
	}

	outs := map[string]output{}
	used := map[string]bool{}
	diagrams := map[string]bool{} // content roots with a diagram
	claimed := map[string]bool{}  // section pages a page item writes (decision 0129)
	for _, p := range sel.Pages {
		used[p.Section] = true
		if HasDiagrams(p.Item.Body) {
			diagrams[contentRoot(c, p.Section)] = true
		}
	}
	if len(diagrams) > 0 {
		files, err := diagramFiles()
		if err != nil {
			return nil, err
		}
		for root := range diagrams {
			for rel, b := range files {
				outs[path.Join(root, rel)] = output{data: b}
			}
		}
	}
	for _, s := range c.Sections {
		root := contentRoot(c, s.Name)
		index := output{data: []byte(PageStarter(s)), keep: true}
		switch {
		case s.IsPage():
			// Written once, then yours: a page section's content is what you write.
			if c.Domains() {
				outs[path.Join(root, "content", "_index.md")] = index
			} else {
				outs[path.Join("content", s.Name, "_index.md")] = index
			}
		case used[s.Name]:
			outs[path.Join(root, "content", s.Name, "_index.md")] = index
			for rel, b := range layoutFiles() {
				outs[path.Join(root, rel)] = output{data: b}
			}
		}
		// An items section without published items gets no pages at all.
	}
	// The feed of the whole site, for the home site (feed.go).
	feed := c.Domains() && slices.ContainsFunc(c.Sections, func(s Section) bool { return s.Name == HomeSection })
	var entries []feedEntry
	var md *render.Renderer
	if feed {
		md = render.New()
	}
	for _, p := range sel.Pages {
		b, fs, fm, err := renderPage(p, lookup)
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", p.Item.Type, p.Item.ID, err)
		}
		if feed {
			if e, ok := feedItem(p, fm, fs, feedBase(dir, c, p.Section), md); ok {
				entries = append(entries, e)
			}
		}
		base := path.Join(contentRoot(c, p.Section), "content", p.dir())
		outs[path.Join(base, p.file())] = output{data: b}
		if p.Index {
			claimed[path.Join(base, p.file())] = true
		}
		for _, f := range fs {
			if f.Sheet != nil {
				// The table, read now; a file not on this device has none,
				// and the shortcode shows a download link instead.
				if b := sheetJSON(ctx, files, f.Sheet, dry); b != nil {
					outs[path.Join(base, f.Name)] = output{data: b}
				}
				continue
			}
			if f.Doc != nil { // likewise, the document's HTML (decision 0057)
				if b := docJSON(ctx, files, f.Doc, dry); b != nil {
					outs[path.Join(base, f.Name)] = output{data: b}
				}
				continue
			}
			if !dry && photoExt[strings.ToLower(path.Ext(f.Name))] {
				// A picture's copy without where it was taken (decision 0132).
				if data := blob(ctx, files, f.SHA256, dry); data != nil {
					if clean, changed := stripGPS(data, http.DetectContentType(data)); changed {
						outs[path.Join(base, f.Name)] = output{data: clean}
						continue
					}
				}
			}
			outs[path.Join(base, f.Name)] = output{sum: f.SHA256}
		}
	}

	if feed {
		b, err := feedYAML(entries)
		if err != nil {
			return nil, err
		}
		outs[path.Join(contentRoot(c, HomeSection), FeedDataPath)] = output{data: b}
	}

	old, err := readManifest(dir)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(outs))
	for p := range outs {
		paths = append(paths, p)
	}
	slices.Sort(paths)

	// Check before writing anything: a build either runs or changes nothing.
	for _, p := range paths {
		if claimed[p] {
			// A page item takes a section's own page: one you wrote, or
			// changed since the build wrote it, stays yours.
			sum, ours := old.Files[p]
			if dst := filepath.Join(dir, filepath.FromSlash(p)); (!ours || !fileHasSum(dst, sum)) && exists(dst) {
				return nil, fmt.Errorf("%s: %w", p, ErrPageFile)
			}
			continue
		}
		if _, ours := old.Files[p]; ours || outs[p].keep {
			continue
		}
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(p))); err == nil {
			return nil, fmt.Errorf("%s: %w", p, ErrNotOwned)
		}
	}

	var stale []string
	for p := range old.Files {
		if _, still := outs[p]; !still {
			stale = append(stale, p)
		}
	}
	slices.Sort(stale)
	res.Removed = len(stale)
	if dry {
		for _, p := range paths {
			o := outs[p]
			if o.data != nil {
				continue
			}
			if files.Blobs == nil {
				res.MissingFiles = append(res.MissingFiles, o.sum)
			} else if has, _ := files.Blobs.Has(o.sum); !has && files.Fetch == nil {
				res.MissingFiles = append(res.MissingFiles, o.sum)
			}
		}
		return res, nil
	}

	if err := EnsureSectionSites(dir, c); err != nil {
		return nil, err
	}
	next := manifest{Files: map[string]string{}}
	for _, p := range paths {
		o := outs[p]
		dst := filepath.Join(dir, filepath.FromSlash(p))
		if o.keep {
			sum, ours := old.Files[p]
			if !ours || !fileHasSum(dst, sum) {
				if _, err := os.Lstat(dst); err == nil {
					continue // the user's section page, or one they edited
				}
			}
		}
		sum := o.sum
		if o.data != nil {
			h := sha256.Sum256(o.data)
			sum = hex.EncodeToString(h[:])
		}
		if old.Files[p] == sum && sameFile(dst, o) {
			next.Files[p] = sum
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if o.data != nil {
			err = os.WriteFile(dst, o.data, 0o644)
		} else {
			err = files.Copy(ctx, o.sum, dst)
			if errors.Is(err, blobs.ErrNotFound) {
				res.MissingFiles = append(res.MissingFiles, o.sum)
				continue
			}
			if err == nil {
				err = os.Chmod(dst, 0o644)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		next.Files[p] = sum
		res.Written++
	}
	for _, p := range stale {
		dst := filepath.Join(dir, filepath.FromSlash(p))
		if !fileHasSum(dst, old.Files[p]) {
			continue // changed since the build wrote it: now yours
		}
		if err := os.Remove(dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		removeEmptyParents(dir, filepath.Dir(dst))
	}
	return res, writeManifest(dir, next)
}

// feedBase is the address of a section's site for the feed: its
// config.yaml's baseURL, or the one EnsureSectionSites gives a new section.
func feedBase(dir string, c *Config, section string) string {
	if u := SectionBaseURL(dir, section); u != "" {
		return u
	}
	for i, s := range c.Sections {
		if s.Name == section {
			if _, err := os.Stat(filepath.Join(SectionDir(dir, section), SectionConfigName)); errors.Is(err, fs.ErrNotExist) {
				return fmt.Sprintf("http://localhost:%d/", c.PreviewPort(i))
			}
		}
	}
	return ""
}

// sheetJSON reads a spreadsheet attachment as the app shows it (core/sheet,
// its limits) and returns the table as JSON: {sheets, sheet, rows, cut}.
// nil when the file is not here (dry runs do not download it) or is not a
// sheet.
// blob reads an attachment's file, fetching it when this device lacks it
// (never in a dry run); nil when it cannot.
func blob(ctx context.Context, files exportfmt.Files, sum string, dry bool) []byte {
	if files.Blobs == nil {
		return nil
	}
	if has, _ := files.Blobs.Has(sum); !has {
		if dry || files.Fetch == nil || files.Fetch(ctx, sum) != nil {
			return nil
		}
	}
	f, err := files.Blobs.Open(sum)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil
	}
	return data
}

// docJSON is a document's sanitised HTML as the doc shortcode reads it:
// {"html", "words", "cut"}; nil when it cannot be read.
func docJSON(ctx context.Context, files exportfmt.Files, src *DocSource, dry bool) []byte {
	data := blob(ctx, files, src.SHA256, dry)
	if data == nil {
		return nil
	}
	var d *office.Document
	if src.Render {
		html, err := docRenderer().Rendered(render.RenderFileKind(src.MIME, src.Filename), string(data), render.Options{})
		if err != nil {
			return nil
		}
		d = &office.Document{HTML: html}
	} else {
		var err error
		if d, err = office.Read(data, src.MIME, src.Filename); err != nil {
			return nil
		}
		d.HTML = docRenderer().SanitizeDocument(d.HTML)
	}
	b, err := json.Marshal(d)
	if err != nil {
		return nil
	}
	return append(b, '\n')
}

// docRenderer is made once: it is only needed for its sanitiser.
var docRenderer = sync.OnceValue(render.New)

func sheetJSON(ctx context.Context, files exportfmt.Files, src *SheetSource, dry bool) []byte {
	data := blob(ctx, files, src.SHA256, dry)
	if data == nil {
		return nil
	}
	book, err := sheet.Read(data, sheet.MediaType(src.MIME, src.Filename), src.Sheet, sheet.DefaultLimits)
	if err != nil {
		return nil
	}
	b, err := json.Marshal(book)
	if err != nil {
		return nil
	}
	return append(b, '\n')
}

// sameFile reports whether dst still holds what an earlier build wrote:
// for written data, the same bytes; for an attachment, a file of any size
// (attachments are not re-hashed on every build).
func sameFile(dst string, o output) bool {
	if o.data == nil {
		st, err := os.Stat(dst)
		return err == nil && st.Mode().IsRegular()
	}
	b, err := os.ReadFile(dst)
	return err == nil && bytes.Equal(b, o.data)
}

// fileHasSum reports whether the file at p holds bytes with SHA-256 sum
// (attachments are copied byte for byte, so their sum is the file's too).
func fileHasSum(p, sum string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == sum
}

// removeEmptyParents removes d and its parents while empty, stopping at
// the folders a site is made of: content/, layouts/, sections/<name>/.
func removeEmptyParents(root, d string) {
	stop := func(d string) bool {
		switch filepath.Base(d) {
		case "content", "layouts", sectionsDir:
			return true
		}
		return d == root || filepath.Base(filepath.Dir(d)) == sectionsDir
	}
	for !stop(d) && strings.HasPrefix(d, root) {
		if os.Remove(d) != nil {
			return
		}
		d = filepath.Dir(d)
	}
}

func readManifest(dir string) (manifest, error) {
	m := manifest{Files: map[string]string{}}
	b, err := os.ReadFile(filepath.Join(dir, stateDir, manifestName))
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("%s: %w", filepath.Join(stateDir, manifestName), err)
	}
	if m.Files == nil {
		m.Files = map[string]string{}
	}
	return m, nil
}

func writeManifest(dir string, m manifest) error {
	if err := os.MkdirAll(filepath.Join(dir, stateDir), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, stateDir, manifestName), append(b, '\n'), 0o644)
}
