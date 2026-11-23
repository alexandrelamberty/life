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
	"time"

	"life/core/doc"
	"life/core/items"
	"life/core/model"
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

// ErrChanged means the item changed in the database while it was being
// edited. The buffer is kept for `life recover` (decision 0008).
var ErrChanged = errors.New("the item changed while you were editing it; your text is kept, see: life recover")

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
	Buffers  Buffers
	Editor   string         // command line, e.g. "nvim" or "code --wait"
	Location *time.Location // for created/updated in the buffer; nil = local
	Stdin    io.Reader      // passed to the editor; nil = os.Stdin
	Stdout   io.Writer      // nil = os.Stdout
	Stderr   io.Writer      // nil = os.Stderr
	Warn     func(string)   // warnings for the user; nil = ignored
	// RunEditor opens path in the editor and waits. nil runs Editor.
	RunEditor func(ctx context.Context, path string) error
}

// Result is the outcome of an edit.
type Result struct {
	Outcome Outcome
	Item    *model.Item // the saved item (Outcome Saved)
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
		slug = f.Items.DefaultNotebook
	}
	return f.start(ctx, it, slug, true)
}

func (f *Flow) start(ctx context.Context, it *model.Item, slug string, isNew bool) (Result, error) {
	rendered, err := doc.Render(it, slug, doc.Options{Location: f.Location})
	if err != nil {
		return Result{}, err
	}
	sc := &Sidecar{ID: it.ID, Type: it.Type, New: isNew, Rev: it.Rev, Updated: it.Updated, Created: it.Created,
		Collection: slug, Started: model.Now()}
	if err := f.Buffers.create(sc, rendered); err != nil {
		return Result{}, err
	}
	return f.loop(ctx, sc)
}

// Resume reopens a leftover buffer in the editor (`life recover`).
func (f *Flow) Resume(ctx context.Context, id string) (Result, error) {
	sc, _, err := f.Buffers.read(id)
	if err != nil {
		return Result{}, err
	}
	return f.loop(ctx, sc)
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
	sc, content, err := f.Buffers.read(id)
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
	if _, _, err := f.Buffers.read(id); err != nil {
		return err
	}
	return f.Buffers.remove(id)
}

// save parses, validates and writes a buffer (steps 5–8). On success the
// buffer is deleted.
func (f *Flow) save(ctx context.Context, sc *Sidecar, content []byte) (Result, error) {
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
		cur, err := f.Items.Get(ctx, sc.ID)
		if errors.Is(err, items.ErrNotFound) {
			return Result{}, fmt.Errorf("%s was deleted while you were editing it; your text is kept, see: life recover", sc.ID)
		}
		if err != nil {
			return Result{}, err
		}
		if cur.Rev != sc.Rev || !cur.Updated.Equal(sc.Updated.Time) {
			return Result{}, ErrChanged
		}
		it.CollectionID = cur.CollectionID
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
	cmd := EditorCommand(ctx, f.Editor, path)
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
