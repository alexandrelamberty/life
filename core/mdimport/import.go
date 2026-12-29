package mdimport

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"life/core/blobs"
	"life/core/items"
	"life/core/model"
	"life/core/render"
	"life/core/secrets"
	"life/core/store"
)

// ExtraImportedFrom is the extra key that records where a note came from:
// its path relative to the imported folder. A note whose path is already
// recorded is not imported again.
const ExtraImportedFrom = "imported_from"

// ExtraImportedPrefix goes before a frontmatter key the item's type drops
// from its documents (an article's rating, decision 0127): imported_rating.
const ExtraImportedPrefix = "imported_"

// Options of an import.
type Options struct {
	Dir      string // the folder to read
	Notebook string // slug of the notebook the notes go to; created when missing
	// Type is the item type the files become ("" = note, decision 0084).
	Type model.ItemType
	// NotebookName names a notebook the import creates ("" = the slug).
	NotebookName string
	DryRun       bool
	Loc          *time.Location                                    // for times written without a zone; nil = UTC
	Now          func() time.Time                                  // nil = time.Now
	Progress     func(done, total int)                             // called after each note when writing
	GitDates     func(dir string) (map[string][2]time.Time, error) // nil = from git log, when git is there
}

// Status of a note in the report.
const (
	StatusAdd    = "add"    // imported (or would be, in a dry run)
	StatusExists = "exists" // imported before: left alone
	StatusFailed = "failed" // could not be imported; see Problems
)

// Note is one Markdown file in the report.
type Note struct {
	Path        string   `json:"path"` // relative to the folder
	ID          string   `json:"id,omitempty"`
	Title       string   `json:"title"`
	Category    string   `json:"category"`
	Tags        []string `json:"tags"`
	Created     string   `json:"created"`
	Updated     string   `json:"updated"`
	Status      string   `json:"status"`
	Lenient     bool     `json:"lenient"` // its frontmatter was not valid YAML and was read leniently
	Attachments []string `json:"attachments"`
	Links       int      `json:"links"` // links to other notes made wikilinks
	Problems    []string `json:"problems"`
}

// CategoryCount is a category and how many imported notes it has.
type CategoryCount struct {
	Category string `json:"category"`
	Count    int    `json:"count"`
}

// Report says what an import did, or would do in a dry run.
type Report struct {
	Dir             string            `json:"dir"`
	Notebook        string            `json:"notebook"`
	Type            model.ItemType    `json:"type"`
	DryRun          bool              `json:"dry_run"`
	Notes           []Note            `json:"notes"`
	Added           int               `json:"added"`
	Existing        int               `json:"existing"`
	Failed          int               `json:"failed"`
	Lenient         int               `json:"lenient"`
	Attachments     int               `json:"attachments"`
	AttachmentBytes int64             `json:"attachment_bytes"`
	Links           int               `json:"links"`
	Categories      []CategoryCount   `json:"categories"`
	Merged          map[string]string `json:"merged"`  // category spellings made one: old -> new
	Skipped         []string          `json:"skipped"` // files left out: no note links to them (decision 0144)
}

// Problems reports whether a note failed or has problems worth a look.
func (r *Report) Problems() bool { return r.Failed > 0 }

// Import reads opts.Dir and adds its notes to the notebook, with their
// attachments, unless DryRun. Notes imported before (by path) are left
// alone. Each note is written in a transaction of its own, with its
// attachments and outbox rows; a note that fails is reported and the
// others go on.
func Import(ctx context.Context, db *store.DB, bs *blobs.Store, opts Options) (*Report, error) {
	dir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(dir); err != nil {
		return nil, err
	} else if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", dir)
	}
	if err := model.ValidateSlug(opts.Notebook); err != nil {
		return nil, &model.ValidationError{Field: "notebook", Msg: err.Error()}
	}
	typ := opts.Type
	if typ == "" {
		typ = model.TypeNote
	}
	if _, err := model.NewMeta(typ); err != nil {
		return nil, err
	}
	loc := opts.Loc
	if loc == nil {
		loc = time.UTC
	}
	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}
	gitDates := opts.GitDates
	if gitDates == nil {
		gitDates = GitDates
	}
	dates, _ := gitDates(dir) // no git, or not a repository: file times instead

	notes, loose, err := scan(dir, loc, dates)
	if err != nil {
		return nil, err
	}
	rep := &Report{Dir: dir, Notebook: opts.Notebook, Type: typ, DryRun: opts.DryRun, Notes: []Note{}, Categories: []CategoryCount{},
		Skipped: append([]string{}, loose...),
		Merged:  mergeSpellings(notes)}

	before, err := db.ItemsByExtra(ctx, ExtraImportedFrom)
	if err != nil {
		return nil, err
	}
	// IDs first, so links between notes can name them. A new ID carries the
	// note's creation time, one millisecond on when another note has that
	// time: IDs sort as the notes were written, and the short refs tables
	// show (the time part) differ.
	ids := map[string]string{}
	used := map[int64]bool{}
	for _, n := range notes {
		if id, ok := before[n.rel]; ok {
			ids[n.rel] = id
			continue
		}
		ms := n.created.UnixMilli()
		for used[ms] {
			ms++
		}
		used[ms] = true
		ids[n.rel] = model.NewIDAt(time.UnixMilli(ms))
	}
	titles := map[string]string{}
	for _, n := range notes {
		titles[n.rel] = n.title
	}

	var collID string
	if !opts.DryRun {
		if collID, err = notebook(ctx, db, opts, now()); err != nil {
			return nil, err
		}
	}
	cats := map[string]int{}
	for i, n := range notes {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		it, problems := shape(typ, n)
		nr := Note{Path: n.rel, ID: ids[n.rel], Title: it.title, Category: model.CategoryOf(it.meta), Tags: nonNil(it.tags),
			Created: n.created.UTC().Format(time.RFC3339), Updated: n.updated.UTC().Format(time.RFC3339),
			Lenient: n.lenient, Attachments: []string{}, Problems: append(append([]string{}, n.problems...), problems...)}
		if n.lenient {
			rep.Lenient++
		}
		if _, ok := before[n.rel]; ok {
			nr.Status = StatusExists
			rep.Existing++
			rep.Notes = append(rep.Notes, nr)
			continue
		}
		body, links := linkNotes(n, ids, titles)
		nr.Links = links
		rep.Skipped = append(rep.Skipped, n.skipped...)
		var sizes int64
		for _, f := range n.files {
			st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f)))
			switch {
			case err != nil:
				nr.Problems = append(nr.Problems, f+": "+err.Error())
			case bs != nil && st.Size() > bs.Limit():
				nr.Problems = append(nr.Problems, fmt.Sprintf("%s: over %d MB, left out", f, bs.Limit()>>20))
			default:
				nr.Attachments = append(nr.Attachments, f)
				sizes += st.Size()
				if why := suspect(filepath.Join(dir, filepath.FromSlash(f)), st.Size()); len(why) > 0 {
					nr.Problems = append(nr.Problems, fmt.Sprintf("%s may hold credentials (%s)", f, strings.Join(why, ", ")))
				}
			}
		}
		if !opts.DryRun {
			if err := write(ctx, db, bs, dir, collID, n, it, ids[n.rel], body, nr.Attachments, now()); err != nil {
				nr.Status = StatusFailed
				nr.Problems = append(nr.Problems, err.Error())
				rep.Failed++
				rep.Notes = append(rep.Notes, nr)
				if opts.Progress != nil {
					opts.Progress(i+1, len(notes))
				}
				continue
			}
		}
		nr.Status = StatusAdd
		rep.Added++
		rep.Links += links
		rep.Attachments += len(nr.Attachments)
		rep.AttachmentBytes += sizes
		if nr.Category != "" {
			cats[nr.Category]++
		}
		rep.Notes = append(rep.Notes, nr)
		if opts.Progress != nil {
			opts.Progress(i+1, len(notes))
		}
	}
	for c, k := range cats {
		rep.Categories = append(rep.Categories, CategoryCount{c, k})
	}
	sort.Strings(rep.Skipped)
	sort.Slice(rep.Categories, func(i, j int) bool {
		return strings.ToLower(rep.Categories[i].Category) < strings.ToLower(rep.Categories[j].Category)
	})
	return rep, nil
}

// notebook returns the ID of the notebook opts names, creating it.
func notebook(ctx context.Context, db *store.DB, opts Options, now time.Time) (string, error) {
	var id string
	err := db.Update(ctx, func(tx *store.Tx) error {
		c, err := tx.CollectionBySlug(model.KindNotebook, opts.Notebook)
		if err == nil {
			id = c.ID
			return nil
		}
		if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		ts := model.Timestamp{Time: now.UTC().Truncate(time.Millisecond)}
		name := opts.NotebookName
		if name == "" {
			name = opts.Notebook
		}
		c = &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: opts.Notebook, DisplayName: name,
			Created: ts, Updated: ts}
		id = c.ID
		return tx.PutCollection(c)
	})
	return id, err
}

// linkNotes rewrites links to other notes of the folder as wikilinks and
// returns the body and how many it rewrote.
func linkNotes(n *source, ids, titles map[string]string) (string, int) {
	count := 0
	body := eachLine(n.body, func(l string) string {
		return mdLink.ReplaceAllStringFunc(l, func(m string) string {
			g := mdLink.FindStringSubmatch(m)
			if g[1] == "!" {
				return m
			}
			to := resolve(n.rel, g[3])
			id, ok := ids[to]
			if to == "" || !isNote(to) || !ok {
				return m
			}
			count++
			label := strings.TrimSpace(g[2])
			if label == "" || label == titles[to] {
				return "[[" + id + "]]"
			}
			return "[[" + id + "|" + strings.ReplaceAll(label, "|", "-") + "]]"
		})
	})
	return body, count
}

// write stores one note and its attachments: the files first (content
// addressed, harmless if the transaction fails), then the item and the
// attachment rows in one transaction, links to the files rewritten.
func write(ctx context.Context, db *store.DB, bs *blobs.Store, dir, collID string, n *source, sh shaped, id, body string,
	files []string, now time.Time) error {
	ts := func(t time.Time) model.Timestamp { return model.Timestamp{Time: t.UTC().Truncate(time.Millisecond)} }
	var atts []*model.Attachment
	byRel := map[string]*model.Attachment{}
	for _, f := range files {
		if bs == nil {
			return items.ErrNoBlobStore
		}
		a, err := putFile(bs, filepath.Join(dir, filepath.FromSlash(f)), id, ts(now))
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		atts = append(atts, a)
		byRel[f] = a
	}
	// Links to attached files point at the attachments. A file linked in
	// a way the rewriting does not reach is listed at the end.
	linked := map[string]bool{}
	body = eachLine(body, func(l string) string {
		return mdLink.ReplaceAllStringFunc(l, func(m string) string {
			g := mdLink.FindStringSubmatch(m)
			a, ok := byRel[resolve(n.rel, g[3])]
			if !ok {
				return m
			}
			linked[a.ID] = true
			return g[1] + "[" + g[2] + "](" + render.AttachmentScheme + a.ID + ")"
		})
	})
	for _, a := range atts {
		if !linked[a.ID] {
			body = items.AppendReference(body, a) + "\n"
		}
	}
	if sh.typ == model.TypeMemo && sh.title != "" {
		body = sh.title + "\n\n" + body // a memo's first line is its title
	}
	extra := map[string]any{}
	for k, v := range sh.extra {
		extra[k] = v
	}
	extra[ExtraImportedFrom] = n.rel
	title := sh.title
	if sh.typ == model.TypeMemo {
		title = ""
	}
	it := &model.Item{ID: id, Type: sh.typ, Title: title, CollectionID: collID, Tags: nonNil(sh.tags),
		Links: []model.Ref{}, Meta: sh.meta, Extra: extra, Body: body, SchemaVer: model.SchemaVersion,
		Created: ts(n.created), Updated: ts(n.updated)}
	return db.Update(ctx, func(tx *store.Tx) error {
		if err := tx.PutItem(it); err != nil {
			return err
		}
		for _, a := range atts {
			// Removing files happens in a write transaction too (decision 0144).
			if ok, err := bs.Has(a.SHA256); err != nil {
				return err
			} else if !ok {
				return items.ErrFileRemoved
			}
			if err := tx.PutAttachment(a); err != nil {
				return err
			}
		}
		return nil
	})
}

// maxSuspect is the largest file read for credentials.
const maxSuspect = 1 << 20

// suspect says why a file about to be attached may hold credentials.
func suspect(abs string, size int64) []string {
	text := ""
	if size <= maxSuspect {
		if b, err := os.ReadFile(abs); err == nil && utf8.Valid(b) && bytes.IndexByte(b, 0) < 0 {
			text = string(b)
		}
	}
	return secrets.Suspect(filepath.Base(abs), text)
}

func putFile(bs *blobs.Store, abs, owner string, created model.Timestamp) (*model.Attachment, error) {
	f, err := os.Open(abs)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, 512)
	k, _ := f.Read(head)
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	sum, size, err := bs.Put(f, "")
	if err != nil {
		return nil, err
	}
	name := filepath.Base(abs)
	if model.ValidateFilename(name) != nil {
		name = "file" + path.Ext(name)
	}
	return &model.Attachment{ID: model.NewID(), OwnerID: owner, Filename: name, MIME: items.DetectMIME(name, head[:k]),
		Size: size, SHA256: sum, Created: created}, nil
}

// GitDates returns, for each file of the git repository at or above dir,
// relative to dir, the times of its first and last commits. An error when
// git is not installed or dir is not in a repository.
func GitDates(dir string) (map[string][2]time.Time, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, err
	}
	top, err := exec.Command("git", "-C", dir, "rev-parse", "--show-prefix").Output()
	if err != nil {
		return nil, err
	}
	prefix := strings.TrimSpace(string(top))
	cmd := exec.Command("git", "-C", dir, "log", "--format=@%aI", "--name-only", "--no-renames", "--", ".")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	dates := map[string][2]time.Time{}
	var cur time.Time
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		l := sc.Text()
		switch {
		case strings.HasPrefix(l, "@"):
			cur, _ = time.Parse(time.RFC3339, l[1:])
		case l != "" && !cur.IsZero():
			rel, ok := strings.CutPrefix(l, prefix)
			if !ok {
				continue
			}
			d := dates[rel]
			if d[1].IsZero() { // newest first: the first seen is the last commit
				d[1] = cur
			}
			d[0] = cur
			dates[rel] = d
		}
	}
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	return dates, sc.Err()
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
