package editflow

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	gosync "sync"
	"time"

	"life/core/dav"
	"life/core/doc"
	"life/core/items"
	"life/core/merge"
	"life/core/model"
	"life/core/store"
)

// Outcome is how an edit ended.
type Outcome int

const (
	Saved     Outcome = iota + 1
	NoChanges         // the buffer was saved unchanged (or not saved)
	Aborted           // the buffer was emptied
)

func (o Outcome) String() string {
	switch o {
	case Saved:
		return "saved"
	case NoChanges:
		return "no changes"
	case Aborted:
		return "aborted"
	}
	return "unknown"
}

// ErrEditor wraps a failure to run the editor or a non-zero exit. The buffer
// is kept.
type ErrEditor struct{ Err error }

func (e *ErrEditor) Error() string {
	return fmt.Sprintf("editor: %v; your text is kept, see: life recover", e.Err)
}
func (e *ErrEditor) Unwrap() error { return e.Err }

// Flow runs edits of items.
type Flow struct {
	Items    *items.Service
	Dav      *dav.Service // events, tasks, journal entries and contacts
	Buffers  Buffers
	Editor   string         // command line, e.g. "nvim" or "code --wait"; SetEditor changes it later
	Location *time.Location // for created/updated in the buffer; nil = local
	// Local, when set, is the zone instead of Location, and may change while
	// the flow runs (decision 0034).
	Local    *dav.Local
	Stdin    io.Reader    // passed to the editor; nil = os.Stdin
	Stdout   io.Writer    // nil = os.Stdout
	Stderr   io.Writer    // nil = os.Stderr
	Warn     func(string) // warnings for the user; nil = ignored
	Device   string       // device name in conflict copy titles; "" = "local edit"
	DeviceID string       // recorded with conflicts
	Program  string       // names this process in buffers it has open; "" = "life"
	// RunEditor opens path in the editor and waits. nil runs Editor.
	RunEditor func(ctx context.Context, path string) error
}

// Result is the outcome of an edit.
type Result struct {
	Outcome Outcome
	Item    *model.Item // the saved item (Outcome Saved)
	// Merged is set when the item changed while it was being edited (a sync,
	// or another command) and the edit was merged into it (section 10, step 7).
	Merged bool
	// Conflicts lists fields changed on both sides: the other change was
	// kept, the edit's value recorded for `life conflicts`.
	Conflicts []merge.FieldConflict
	// ConflictCopy is the item that holds the edited body when it could not
	// be merged line by line.
	ConflictCopy *model.Item

	// Object is the saved DAV object, and Properties the properties changed
	// both here and elsewhere during the edit (the other change kept).
	Object     *model.DavObject
	Properties []string
}

// Edit renders it to a buffer, opens the editor and saves the result
// (section 10, steps 2–8).
func (f *Flow) Edit(ctx context.Context, it *model.Item) (Result, error) {
	slug, err := f.Items.CollectionSlug(ctx, it.CollectionID)
	if err != nil {
		return Result{}, err
	}
	return f.start(ctx, it, slug, false)
}

// New opens a new item (already filled from its template) in the editor and
// creates it when the buffer is saved with changes. slug is its notebook.
func (f *Flow) New(ctx context.Context, it *model.Item, slug string) (Result, error) {
	if slug == "" {
		var err error
		if slug, err = f.Items.DefaultNotebookSlug(ctx); err != nil {
			return Result{}, err
		}
	}
	return f.start(ctx, it, slug, true)
}

func (f *Flow) start(ctx context.Context, it *model.Item, slug string, isNew bool) (Result, error) {
	sc, err := f.prepareItem(it, slug, isNew)
	if err != nil {
		return Result{}, err
	}
	return f.loop(ctx, sc)
}

// prepareItem renders an item into a new buffer (steps 2–3).
func (f *Flow) prepareItem(it *model.Item, slug string, isNew bool) (*Sidecar, error) {
	rendered, err := doc.Render(it, slug, doc.Options{Location: f.location()})
	if err != nil {
		return nil, err
	}
	sc := &Sidecar{ID: it.ID, Type: it.Type, New: isNew, Rev: it.Rev, Updated: it.Updated, Created: it.Created,
		Collection: slug, Started: model.Now(), Owner: f.owner()}
	if err := f.Buffers.create(sc, rendered); err != nil {
		return nil, err
	}
	return sc, nil
}

// Resume reopens a leftover buffer in the editor (`life recover`).
func (f *Flow) Resume(ctx context.Context, id string) (Result, error) {
	sc, _, err := f.claim(id)
	if err != nil {
		return Result{}, err
	}
	return f.loop(ctx, sc)
}

// claim reads a leftover buffer and makes this process its owner. A buffer
// that another running process has open is refused with *ErrInUse.
func (f *Flow) claim(id string) (*Sidecar, []byte, error) {
	sc, content, err := f.Buffers.read(id)
	if err != nil {
		return nil, nil, err
	}
	me := f.owner()
	if sc.Owner.alive() && sc.Owner.PID != me.PID {
		return nil, nil, &ErrInUse{ID: id, Owner: *sc.Owner}
	}
	if sc.Owner == nil || *sc.Owner != *me {
		sc.Owner = me
		if err := f.Buffers.writeSidecar(sc); err != nil {
			return nil, nil, err
		}
	}
	return sc, content, nil
}

// loop opens the editor until the buffer is saved, unchanged, emptied, or
// fails for a reason the user cannot fix in the buffer.
func (f *Flow) loop(ctx context.Context, sc *Sidecar) (Result, error) {
	path := f.Buffers.mdPath(sc.ID)
	var shown []byte // the buffer with the last error block, as written
	for {
		if err := f.runEditor(ctx, path); err != nil {
			return Result{}, &ErrEditor{Err: err}
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return Result{}, err
		}
		if hashOf(content) == sc.Hash {
			return Result{Outcome: NoChanges}, f.Buffers.remove(sc.ID)
		}
		res, err := f.save(ctx, sc, content)
		var ve *model.ValidationError
		if !errors.As(err, &ve) {
			return res, err
		}
		if shown != nil && bytes.Equal(content, shown) {
			// The editor closed without the user changing the buffer: stop
			// instead of reopening forever. The buffer is kept.
			return Result{}, fmt.Errorf("%w; your text is kept, see: life recover", err)
		}
		shown = withErrorBlock(content, err)
		if werr := f.Buffers.write(sc.ID, shown); werr != nil {
			return Result{}, werr
		}
		// step 5: show the error and reopen
	}
}

// Apply saves a leftover buffer without opening the editor (`life recover`).
// A validation error is returned as is; the buffer is kept.
func (f *Flow) Apply(ctx context.Context, id string) (Result, error) {
	sc, content, err := f.claim(id)
	if err != nil {
		return Result{}, err
	}
	if hashOf(content) == sc.Hash {
		return Result{Outcome: NoChanges}, f.Buffers.remove(id)
	}
	return f.save(ctx, sc, content)
}

// Discard deletes a leftover buffer.
func (f *Flow) Discard(id string) error {
	if _, _, err := f.claim(id); err != nil {
		return err
	}
	return f.Buffers.remove(id)
}

// save parses, validates and writes a buffer (steps 5–8). On success the
// buffer is deleted.
func (f *Flow) save(ctx context.Context, sc *Sidecar, content []byte) (Result, error) {
	if sc.IsDav() {
		return f.saveDav(ctx, sc, content)
	}
	p, err := doc.Parse(content, sc.Type)
	if errors.Is(err, doc.ErrEmpty) {
		return Result{Outcome: Aborted}, f.Buffers.remove(sc.ID)
	}
	if err != nil {
		return Result{}, err
	}
	it := &p.Item
	f.restoreReadOnly(sc, p)

	if !sc.New {
		cur, err := f.Items.DB.ItemAny(ctx, sc.ID)
		if errors.Is(err, store.ErrNotFound) {
			return Result{}, fmt.Errorf("%s is no longer in the database; your text is kept, see: life recover", sc.ID)
		}
		if err != nil {
			return Result{}, err
		}
		if cur.Deleted {
			// Deleted during the edit: the edit wins (section 9), the item
			// comes back with the edited content.
			if f.Warn != nil {
				f.Warn(fmt.Sprintf("%s was deleted while you were editing it; it is restored with your changes", sc.ID))
			}
			it.CollectionID, it.Rev = cur.CollectionID, cur.Rev
		} else if cur.Rev != sc.Rev || !cur.Updated.Equal(sc.Updated.Time) || f.changedSince(ctx, sc, cur) {
			return f.mergeSave(ctx, sc, p, cur)
		} else {
			it.CollectionID = cur.CollectionID
		}
	}
	slug := p.Collection
	if slug == "" {
		slug = sc.Collection
	}
	if err := f.Items.Save(ctx, it, slug); err != nil {
		return Result{}, err
	}
	return Result{Outcome: Saved, Item: it}, f.Buffers.remove(sc.ID)
}

// changedSince reports whether cur differs from what the buffer was
// rendered from. rev and updated catch most changes, but not all: updated
// does not move when another save lands in the same millisecond, or when the
// clock went back (it never goes before created). Comparing the rendering
// with the buffer's base is exact. Buffers from before M2 have no base.
func (f *Flow) changedSince(ctx context.Context, sc *Sidecar, cur *model.Item) bool {
	if sc.Base == "" {
		return false
	}
	slug, err := f.Items.CollectionSlug(ctx, cur.CollectionID)
	if err != nil {
		return true
	}
	now, err := doc.Render(cur, slug, doc.Options{Location: f.location()})
	return err != nil || string(now) != sc.Base
}

// mergeSave handles an item that changed while it was being edited (step
// 7): a 3-way merge with the rendered version as base, the edit as local and
// the current item as remote. Conflicting fields keep the current value and
// are recorded; an unmergeable body goes to a conflict copy. Nothing written
// in the editor is lost, and the buffer is deleted only once all is saved.
func (f *Flow) mergeSave(ctx context.Context, sc *Sidecar, p *doc.Parsed, cur *model.Item) (Result, error) {
	var base *model.Item
	if bp, err := doc.Parse([]byte(sc.Base), sc.Type); err == nil {
		base = &bp.Item
		base.ID, base.Created, base.Rev = sc.ID, sc.Created, sc.Rev
		base.CollectionID = cur.CollectionID
	}
	local := &p.Item
	local.CollectionID = cur.CollectionID // a notebook change in the buffer is applied after the merge
	res := merge.Item(base, local, cur)
	merged := res.Item
	merged.Rev = cur.Rev
	slug := ""
	if p.Collection != "" && p.Collection != sc.Collection {
		slug = p.Collection
	}
	var cp *model.Item
	now := model.Now()
	if res.BodyConflict {
		device := f.Device
		if device == "" {
			device = "local edit"
		}
		cp = merge.ConflictCopy(merged, res.LocalBody, model.NewID(), device, now)
	}
	err := f.Items.DB.Update(ctx, func(tx *store.Tx) error {
		if len(res.Conflicts) > 0 {
			losing := map[string]any{"fields": res.Conflicts, "local": local, "remote_rev": cur.Rev}
			if _, err := tx.AddConflict(model.EntityItem, sc.ID, losing, f.DeviceID); err != nil {
				return err
			}
		}
		if err := f.Items.SaveTx(tx, merged, slug); err != nil {
			return err
		}
		if cp != nil {
			return f.Items.SaveTx(tx, cp, "")
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	if f.Warn != nil {
		f.Warn(fmt.Sprintf("%s changed while you were editing it; your edit was merged", sc.ID))
		for _, c := range res.Conflicts {
			f.Warn(fmt.Sprintf("%s was also changed elsewhere: kept that value, yours is in `life conflicts`", c.Field))
		}
		if cp != nil {
			f.Warn(fmt.Sprintf("the body was changed on the same lines elsewhere: your text is in the conflict copy %s", cp.ID))
		}
	}
	return Result{Outcome: Saved, Item: merged, Merged: true, Conflicts: res.Conflicts, ConflictCopy: cp}, f.Buffers.remove(sc.ID)
}

// restoreReadOnly puts back id, type, created, updated and rev (step 6).
func (f *Flow) restoreReadOnly(sc *Sidecar, p *doc.Parsed) {
	it := &p.Item
	warn := func(key, hint string) {
		if f.Warn != nil {
			f.Warn(fmt.Sprintf("%s is read-only; your change was undone%s", key, hint))
		}
	}
	if it.ID != sc.ID {
		warn(doc.KeyID, "")
		it.ID = sc.ID
	}
	if it.Type != sc.Type {
		warn(doc.KeyType, fmt.Sprintf(" (use: life %s convert %s <type>)", sc.Type, sc.ID))
		// The meta was parsed for the wrong type: convert it back, which keeps
		// every field (in extra if needed).
		items.Convert(it, sc.Type)
	}
	if !it.Created.Equal(sc.Created.Time) {
		warn(doc.KeyCreated, "")
		it.Created = sc.Created
	}
	if !it.Updated.Equal(sc.Updated.Time) {
		warn(doc.KeyUpdated, "")
	}
	it.Updated = sc.Updated
	if it.Rev != sc.Rev {
		warn(doc.KeyRev, "")
		it.Rev = sc.Rev
	}
}

// withErrorBlock puts the error at the top of the buffer as "# life:"
// comment lines, replacing an earlier error block.
func withErrorBlock(content []byte, err error) []byte {
	text := string(content)
	for strings.HasPrefix(text, strings.TrimSpace(doc.ErrorPrefix)) {
		_, text, _ = strings.Cut(text, "\n")
	}
	text = strings.TrimLeft(text, "\n")
	var b strings.Builder
	for _, l := range strings.Split(err.Error(), "\n") {
		b.WriteString(doc.ErrorPrefix + l + "\n")
	}
	b.WriteString(doc.ErrorPrefix + "Fix it and save, or save an empty file to cancel.\n\n")
	b.WriteString(text)
	return []byte(b.String())
}

func (f *Flow) runEditor(ctx context.Context, path string) error {
	if f.RunEditor != nil {
		return f.RunEditor(ctx, path)
	}
	cmd := EditorCommand(ctx, f.editor(), path)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = f.Stdin, f.Stdout, f.Stderr
	if cmd.Stdin == nil {
		cmd.Stdin = os.Stdin
	}
	if cmd.Stdout == nil {
		cmd.Stdout = os.Stdout
	}
	if cmd.Stderr == nil {
		cmd.Stderr = os.Stderr
	}
	return cmd.Run()
}

// EditorCommand builds the command that opens path. On Unix the editor
// setting is a shell command line (like git's core.editor), so "code --wait"
// and quoted paths work. On Windows it is split on spaces.
func EditorCommand(ctx context.Context, editor, path string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		args := strings.Fields(editor)
		if len(args) == 0 {
			args = []string{"notepad"}
		}
		return exec.CommandContext(ctx, args[0], append(args[1:], path)...)
	}
	if strings.TrimSpace(editor) == "" {
		editor = "vi"
	}
	return exec.CommandContext(ctx, "/bin/sh", "-c", editor+` "$1"`, "sh", path)
}

// location is the zone buffers show times in.
func (f *Flow) location() *time.Location {
	if f.Local != nil {
		return f.Local.Location()
	}
	return f.Location
}

// editorMu guards Flow.Editor once SetEditor may change it (the desktop
// app's settings, decision 0040). One lock for every Flow: editors start
// rarely.
var editorMu gosync.Mutex

// SetEditor changes the editor command while the flow is in use.
func (f *Flow) SetEditor(cmd string) {
	editorMu.Lock()
	f.Editor = cmd
	editorMu.Unlock()
}

func (f *Flow) editor() string {
	editorMu.Lock()
	defer editorMu.Unlock()
	return f.Editor
}
