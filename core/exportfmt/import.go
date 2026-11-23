package exportfmt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"life/core/doc"
	"life/core/model"
	"life/core/store"
)

// Action kinds in an import report.
const (
	ActAdd      = "add"      // not in the database: imported
	ActSame     = "same"     // identical in the database: nothing to do
	ActConflict = "conflict" // differs from the database: reported, never overwritten
	ActSkip     = "skip"     // not importable by this build
)

// Action is one line of an import plan.
type Action struct {
	Kind   string `json:"action"`
	Entity string `json:"entity"` // notebook | item | dav
	ID     string `json:"id,omitempty"`
	Path   string `json:"path"`
	Detail string `json:"detail,omitempty"`
}

// Report is the plan (with --dry-run) or the result of an import.
type Report struct {
	Manifest *Manifest      `json:"manifest"`
	Actions  []Action       `json:"actions"`
	Counts   map[string]int `json:"counts"` // per action kind
	DryRun   bool           `json:"dry_run"`
}

// Conflicts reports whether anything was left out (conflicts or skipped
// objects); the CLI then exits with code 1.
func (r *Report) Conflicts() bool { return r.Counts[ActConflict] > 0 || r.Counts[ActSkip] > 0 }

// Import reads the archive in dir into db (`life import`). Objects are
// matched by ID: new ones are added with their archived timestamps and rev,
// identical ones are skipped, and different ones are reported as conflicts
// and left alone (decision 0009). Each added object gets an outbox row.
// With dryRun nothing is written.
func Import(ctx context.Context, db *store.DB, dir string, dryRun bool) (*Report, error) {
	m, err := readManifest(dir)
	if err != nil {
		return nil, err
	}
	r := &Report{Manifest: m, Counts: map[string]int{}, DryRun: dryRun}
	add := func(a Action) {
		r.Actions = append(r.Actions, a)
		r.Counts[a.Kind]++
	}

	// Notebooks first: items name their notebook by slug.
	var newCols []*model.Collection
	notebookIDs := map[string]string{} // slug -> ID, from the archive and the database
	live, err := db.Collections(ctx, model.KindNotebook)
	if err != nil {
		return nil, err
	}
	for _, c := range live {
		notebookIDs[c.Slug] = c.ID
	}
	nbFiles, _ := filepath.Glob(filepath.Join(dir, "notebooks", "*", "collection.json"))
	sort.Strings(nbFiles)
	for _, p := range nbFiles {
		rel := relPath(dir, p)
		var c model.Collection
		if err := readJSON(p, &c); err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		if err := c.Validate(); err != nil || c.Kind != model.KindNotebook {
			return nil, fmt.Errorf("%s: not a valid notebook: %v", rel, err)
		}
		a := Action{Entity: "notebook", ID: c.ID, Path: rel}
		cur, err := db.Collection(ctx, c.ID)
		switch {
		case err == nil && sameJSON(cur, &c):
			a.Kind = ActSame
		case err == nil:
			a.Kind, a.Detail = ActConflict, "differs from the local notebook "+cur.Slug
		case !errors.Is(err, store.ErrNotFound):
			return nil, err
		case notebookIDs[c.Slug] != "":
			a.Kind, a.Detail = ActConflict, fmt.Sprintf("another local notebook is called %q", c.Slug)
		default:
			a.Kind = ActAdd
			c := c
			newCols = append(newCols, &c)
			notebookIDs[c.Slug] = c.ID
		}
		add(a)
	}

	var newItems []*model.Item
	err = filepath.WalkDir(filepath.Join(dir, "items"), func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return fs.SkipDir
		}
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return err
		}
		rel := relPath(dir, p)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		parsed, err := doc.Parse(b, "")
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		it := &parsed.Item
		a := Action{Entity: "item", ID: it.ID, Path: rel}
		nbID, ok := notebookIDs[parsed.Collection]
		if !ok {
			a.Kind, a.Detail = ActSkip, fmt.Sprintf("notebook %q is neither in the archive nor in the database", parsed.Collection)
			add(a)
			return nil
		}
		it.CollectionID = nbID
		if err := it.Validate(); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		cur, err := db.Item(ctx, it.ID)
		switch {
		case err == nil:
			same, err := sameItem(ctx, db, cur, it, parsed.Collection)
			if err != nil {
				return err
			}
			a.Kind = ActSame
			if !same {
				a.Kind = ActConflict
				a.Detail = fmt.Sprintf("differs from the local version (archive rev %d, updated %s; local rev %d, updated %s)",
					it.Rev, it.Updated, cur.Rev, cur.Updated)
			}
		case !errors.Is(err, store.ErrNotFound):
			return err
		case isTombstone(ctx, db, it.ID):
			a.Kind, a.Detail = ActConflict, "deleted locally"
		default:
			a.Kind = ActAdd
			newItems = append(newItems, it)
		}
		add(a)
		return nil
	})
	if err != nil {
		return nil, err
	}

	for _, kind := range []string{"calendars", "addressbooks"} {
		files, _ := filepath.Glob(filepath.Join(dir, kind, "*", "*"))
		sort.Strings(files)
		for _, p := range files {
			if filepath.Base(p) == "collection.json" {
				continue
			}
			add(Action{Kind: ActSkip, Entity: "dav", Path: relPath(dir, p), Detail: "calendar and contact import arrives in M4"})
		}
	}

	if dryRun || (len(newCols) == 0 && len(newItems) == 0) {
		return r, nil
	}
	err = db.Update(ctx, func(tx *store.Tx) error {
		for _, c := range newCols {
			if err := tx.PutCollection(c); err != nil {
				return err
			}
		}
		for _, it := range newItems {
			if err := tx.PutItem(it); err != nil {
				return fmt.Errorf("item %s: %w", it.ID, err)
			}
		}
		return nil
	})
	return r, err
}

func readManifest(dir string) (*Manifest, error) {
	var m Manifest
	if err := readJSON(filepath.Join(dir, manifestName), &m); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s: not an export (no %s)", dir, manifestName)
		}
		return nil, fmt.Errorf("%s: %w", manifestName, err)
	}
	if m.Format < 1 || m.Format > Format {
		return nil, fmt.Errorf("%s: format %d; this build reads formats 1–%d", manifestName, m.Format, Format)
	}
	return &m, nil
}

func readJSON(p string, v any) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	return dec.Decode(v)
}

func sameJSON(a, b any) bool {
	x, err1 := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && bytes.Equal(x, y)
}

// sameItem compares the archived and the local item through their rendered
// form, which ignores Go-level differences (int vs json.Number in extra).
func sameItem(ctx context.Context, db *store.DB, cur, archived *model.Item, slug string) (bool, error) {
	c, err := db.Collection(ctx, cur.CollectionID)
	if err != nil {
		return false, err
	}
	opt := doc.Options{Location: time.UTC}
	a, err := doc.Render(cur, c.Slug, opt)
	if err != nil {
		return false, err
	}
	b, err := doc.Render(archived, slug, opt)
	if err != nil {
		return false, err
	}
	return bytes.Equal(a, b), nil
}

func isTombstone(ctx context.Context, db *store.DB, id string) bool {
	var n int
	db.QueryRowContext(ctx, `SELECT count(*) FROM items WHERE id = ? AND deleted = 1`, id).Scan(&n)
	return n > 0
}
