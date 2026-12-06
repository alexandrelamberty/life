package exportfmt

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"life/core/blobs"
	"life/core/doc"
	"life/core/ical"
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
	Entity string `json:"entity"` // notebook | calendar | addressbook | item | dav | attachment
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
// With dryRun nothing is written. Attachment files go into bs; with a nil bs
// attachments are skipped.
func Import(ctx context.Context, db *store.DB, dir string, dryRun bool, bs *blobs.Store) (*Report, error) {
	m, err := readManifest(dir)
	if err != nil {
		return nil, err
	}
	r := &Report{Manifest: m, Counts: map[string]int{}, DryRun: dryRun}
	add := func(a Action) {
		r.Actions = append(r.Actions, a)
		r.Counts[a.Kind]++
	}

	// Collections first: items and DAV objects name theirs by slug.
	var newCols []*model.Collection
	colIDs := map[model.CollectionKind]map[string]string{} // kind -> slug -> ID, archive and database
	colByID := map[string]*model.Collection{}
	for _, kind := range []model.CollectionKind{model.KindNotebook, model.KindCalendar, model.KindAddressbook} {
		colIDs[kind] = map[string]string{}
		live, err := db.Collections(ctx, kind)
		if err != nil {
			return nil, err
		}
		for _, c := range live {
			colIDs[kind][c.Slug] = c.ID
			colByID[c.ID] = c
		}
		files, _ := filepath.Glob(filepath.Join(dir, kindDir(kind), "*", "collection.json"))
		sort.Strings(files)
		for _, p := range files {
			rel := relPath(dir, p)
			var c model.Collection
			if err := readJSON(p, &c); err != nil {
				return nil, fmt.Errorf("%s: %w", rel, err)
			}
			if err := c.Validate(); err != nil || c.Kind != kind {
				return nil, fmt.Errorf("%s: not a valid %s: %v", rel, kind, err)
			}
			a := Action{Entity: string(kind), ID: c.ID, Path: rel}
			cur, err := db.Collection(ctx, c.ID)
			switch {
			case err == nil && sameJSON(cur, &c):
				a.Kind = ActSame
			case err == nil:
				a.Kind, a.Detail = ActConflict, fmt.Sprintf("differs from the local %s %s", kind, cur.Slug)
			case !errors.Is(err, store.ErrNotFound):
				return nil, err
			case colIDs[kind][c.Slug] != "":
				a.Kind, a.Detail = ActConflict, fmt.Sprintf("another local %s is called %q", kind, c.Slug)
			default:
				a.Kind = ActAdd
				c := c
				newCols = append(newCols, &c)
				colIDs[kind][c.Slug] = c.ID
				colByID[c.ID] = &c
			}
			add(a)
		}
	}
	notebookIDs := colIDs[model.KindNotebook]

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

	newDav, err := planDav(ctx, db, dir, colIDs, colByID, add)
	if err != nil {
		return nil, err
	}

	newAtts, err := planAttachments(ctx, db, dir, bs, add)
	if err != nil {
		return nil, err
	}

	if dryRun || (len(newCols) == 0 && len(newItems) == 0 && len(newDav) == 0 && len(newAtts) == 0) {
		return r, nil
	}
	// Files before the rows that name them; a file stored for nothing is
	// harmless (content-addressed).
	for _, a := range newAtts {
		if err := importFile(dir, bs, a.SHA256); err != nil {
			return nil, fmt.Errorf("attachment %s (%s): %w", a.ID, a.Filename, err)
		}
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
		for _, o := range newDav {
			if err := tx.PutDavObject(o); err != nil {
				return fmt.Errorf("%s: %w", o.Href, err)
			}
		}
		for _, a := range newAtts {
			if err := tx.PutAttachment(a); err != nil {
				return fmt.Errorf("attachment %s: %w", a.ID, err)
			}
		}
		return nil
	})
	return r, err
}

// planAttachments plans attachments/attachments.json: matched by ID, like
// items. A new attachment needs its file in the archive, with the right
// digest; without it the row is skipped (it could never sync).
func planAttachments(ctx context.Context, db *store.DB, dir string, bs *blobs.Store, add func(Action)) ([]*model.Attachment, error) {
	p := filepath.Join(dir, attachmentsDir, attachmentsJSON)
	rel := relPath(dir, p)
	var as []*model.Attachment
	if err := readJSON(p, &as); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	var out []*model.Attachment
	checked := map[string]error{}
	for _, a := range as {
		if err := a.Validate(); err != nil {
			return nil, fmt.Errorf("%s: attachment %s: %w", rel, a.ID, err)
		}
		act := Action{Entity: "attachment", ID: a.ID, Path: rel}
		cur, err := db.AttachmentAny(ctx, a.ID)
		switch {
		case err == nil && cur.Deleted:
			act.Kind, act.Detail = ActConflict, "deleted locally"
		case err == nil:
			act.Kind = ActSame
			if cur.OwnerID != a.OwnerID || cur.Filename != a.Filename || cur.MIME != a.MIME || cur.SHA256 != a.SHA256 || cur.Size != a.Size {
				act.Kind, act.Detail = ActConflict, "differs from the local attachment with this ID"
			}
		case !errors.Is(err, store.ErrNotFound):
			return nil, err
		case bs == nil:
			act.Kind, act.Detail = ActSkip, "this program does not store attachment files"
		default:
			ferr, ok := checked[a.SHA256]
			if !ok {
				ferr = checkFile(dir, a.SHA256, a.Size)
				checked[a.SHA256] = ferr
			}
			if ferr != nil {
				act.Kind, act.Detail = ActSkip, ferr.Error()
				break
			}
			act.Kind = ActAdd
			out = append(out, a)
		}
		// Every row comes from attachments.json: name the file.
		if act.Detail == "" {
			act.Detail = a.Filename
		} else {
			act.Detail = a.Filename + ": " + act.Detail
		}
		add(act)
	}
	return out, nil
}

// checkFile verifies an archived attachment file: present, of the stated
// size, and with the digest it is named by.
func checkFile(dir, sum string, size int64) error {
	p := filepath.Join(dir, attachmentsDir, sum)
	f, err := os.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("file %s/%s is not in the archive", attachmentsDir, sum)
	}
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sum || n != size {
		return fmt.Errorf("file %s/%s is damaged (%d bytes, SHA-256 %s)", attachmentsDir, sum, n, got)
	}
	return nil
}

// importFile stores an archived file in bs.
func importFile(dir string, bs *blobs.Store, sum string) error {
	f, err := os.Open(filepath.Join(dir, attachmentsDir, sum))
	if err != nil {
		return err
	}
	defer f.Close()
	_, _, err = bs.Put(f, sum)
	return err
}

// planDav plans the import of the DAV objects in calendars/ and
// addressbooks/. The archive keeps them byte for byte without an ID
// (section 10), so an object is matched by its collection and href: the
// same text there is nothing to do, other text is a conflict. A new object
// gets a new ID; one whose UID another object of the collection has is a
// conflict, and one that does not parse or that the calendar does not take is
// skipped.
func planDav(ctx context.Context, db *store.DB, dir string, colIDs map[model.CollectionKind]map[string]string,
	colByID map[string]*model.Collection, add func(Action)) ([]*model.DavObject, error) {
	var out []*model.DavObject
	for _, kind := range []model.CollectionKind{model.KindCalendar, model.KindAddressbook} {
		files, _ := filepath.Glob(filepath.Join(dir, kindDir(kind), "*", "*"))
		sort.Strings(files)
		uids := map[string]map[string]bool{} // collection ID -> UIDs planned
		for _, p := range files {
			href := filepath.Base(p)
			if href == "collection.json" {
				continue
			}
			rel := relPath(dir, p)
			a := Action{Entity: "dav", Path: rel}
			slug := filepath.Base(filepath.Dir(p))
			cid, ok := colIDs[kind][slug]
			if !ok {
				a.Kind, a.Detail = ActSkip, fmt.Sprintf("%s %q is neither in the archive nor in the database", kind, slug)
				add(a)
				continue
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil, err
			}
			raw := string(b)
			cur, err := db.DavObject(ctx, cid, href)
			switch {
			case err == nil:
				a.ID, a.Kind = cur.ID, ActSame
				if cur.Raw != raw {
					a.Kind, a.Detail = ActConflict, fmt.Sprintf("differs from the local version (local rev %d, updated %s)", cur.Rev, cur.Updated)
				}
				add(a)
				continue
			case !errors.Is(err, store.ErrNotFound):
				return nil, err
			}
			obj, err := ical.Parse(b, strings.TrimSuffix(strings.TrimSuffix(href, ".ics"), ".vcf"))
			if err != nil {
				a.Kind, a.Detail = ActSkip, "not a valid object: "+err.Error()
				add(a)
				continue
			}
			c := colByID[cid]
			if (kind == model.KindAddressbook) != (obj.Component == model.CompCard) ||
				(kind == model.KindCalendar && !slices.Contains(c.Components, obj.Component)) {
				a.Kind, a.Detail = ActSkip, fmt.Sprintf("%s %q does not take %s", kind, slug, obj.Component)
				add(a)
				continue
			}
			if uids[cid] == nil {
				uids[cid] = map[string]bool{}
			}
			holder, err := db.FindDav(ctx, store.DavFilter{CollectionID: cid, UID: obj.UID, Limit: 1})
			if err != nil {
				return nil, err
			}
			if len(holder) > 0 || uids[cid][obj.UID] {
				a.Kind, a.Detail = ActConflict, fmt.Sprintf("another object of %s %q has UID %s", kind, slug, obj.UID)
				add(a)
				continue
			}
			uids[cid][obj.UID] = true
			o := &model.DavObject{ID: model.NewID(), CollectionID: cid, Href: href, Raw: raw}
			a.ID, a.Kind = o.ID, ActAdd
			out = append(out, o)
			add(a)
		}
	}
	return out, nil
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
