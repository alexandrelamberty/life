package site

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"life/core/blobs"
	"life/core/exportfmt"
	"life/core/model"
	"life/core/store"
)

//go:embed hugofiles/life-embed.html
var embedShortcode []byte

// stateDir holds what the generator knows about its last run.
const (
	stateDir     = ".life-site"
	manifestName = "generated.json"
	shortcodeRel = "layouts/shortcodes/life-embed.html"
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
	Written   int           // files written (unchanged files are skipped)
	Removed   int           // files of earlier builds no longer published
	// MissingFiles are attachments not on this device and not
	// downloadable; their pages link to a file that is not there.
	MissingFiles []string
}

// ErrNotOwned means a page would overwrite a file the generator did not write.
var ErrNotOwned = errors.New("file exists and was not written by life site build; rename the page (extra key slug) or move the file")

// output is one file to write: data, or an attachment to copy.
type output struct {
	data []byte
	sum  string // attachment SHA-256 when data is nil
	keep bool   // a section page the user may own: never overwrite theirs
}

// Generate writes the Hugo content of the site in dir: a page bundle per
// published item (content/<section>/<slug>/index.md and its attachments),
// an _index.md per section that has pages unless you wrote one, and the life-embed
// shortcode. Files of earlier builds that are no longer published are
// removed; files you wrote are never touched. dry: plan only.
func Generate(ctx context.Context, db *store.DB, dir string, c *Config, files exportfmt.Files, dry bool) (*Result, error) {
	sel, err := Select(ctx, db, c)
	if err != nil {
		return nil, err
	}
	res := &Result{Pages: sel.Pages, Elsewhere: sel.Elsewhere}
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

	outs := map[string]output{shortcodeRel: {data: embedShortcode}}
	used := map[string]bool{}
	for _, p := range sel.Pages {
		used[p.Section] = true
	}
	for _, s := range c.Sections {
		if !used[s.Name] {
			continue // no published item: no section page either
		}
		title := s.Title
		if title == "" {
			title = s.Name
		}
		fm, _ := json.Marshal(title) // a JSON string is a valid YAML scalar
		outs[path.Join("content", s.Name, "_index.md")] = output{data: []byte("---\ntitle: " + string(fm) + "\n---\n"), keep: true}
	}
	for _, p := range sel.Pages {
		b, fs, err := RenderPage(p, lookup)
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", p.Item.Type, p.Item.ID, err)
		}
		base := path.Join("content", p.Section, p.Slug)
		outs[path.Join(base, "index.md")] = output{data: b}
		for _, f := range fs {
			outs[path.Join(base, f.Name)] = output{sum: f.SHA256}
		}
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

	next := manifest{Files: map[string]string{}}
	for _, p := range paths {
		o := outs[p]
		dst := filepath.Join(dir, filepath.FromSlash(p))
		if o.keep {
			if _, ours := old.Files[p]; !ours {
				if _, err := os.Lstat(dst); err == nil {
					continue // the user's section page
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
		if err := os.Remove(dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		removeEmptyParents(dir, filepath.Dir(dst))
	}
	return res, writeManifest(dir, next)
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

// removeEmptyParents removes d and its parents while empty, stopping at
// content/ and layouts/ themselves.
func removeEmptyParents(root, d string) {
	stop := map[string]bool{root: true, filepath.Join(root, "content"): true, filepath.Join(root, "layouts"): true}
	for !stop[d] && strings.HasPrefix(d, root) {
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
