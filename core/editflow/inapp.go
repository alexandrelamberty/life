package editflow

import (
	"context"
	"os"

	"life/core/davdoc"
	"life/core/model"
)

// Editing inside the desktop app (decision 0031). The app shows the same
// Life Markdown document the external editor gets, in its own editor. The
// buffer and sidecar are the same as for `$EDITOR`, so an edit open in the
// app survives a crash (`life recover` finds it once the app is gone) and is
// saved by the same code: validation, read-only keys, and the merge with
// changes that arrived while it was open (section 10, steps 5–8). Only the
// editor loop differs: the app submits the text, and on a validation error
// it shows the message and keeps the buffer, instead of reopening an editor.

// Draft is an edit open in the app: the buffer's ID and current text.
type Draft struct {
	ID      string         `json:"id"`
	Type    model.ItemType `json:"type,omitempty"`
	Kind    davdoc.Kind    `json:"kind,omitempty"` // a DAV object: event, task, journal or contact
	New     bool           `json:"new"`
	Content string         `json:"content"`
	Changed bool           `json:"changed"` // differs from the text it was rendered as
}

func draftOf(sc *Sidecar, content []byte) Draft {
	return Draft{ID: sc.ID, Type: sc.Type, Kind: sc.Kind, New: sc.New, Content: string(content),
		Changed: hashOf(content) != sc.Hash}
}

// Begin renders an item into a buffer for the app's editor. If a buffer for
// it already exists, the error wraps ErrInProgress: open it with Draft.
func (f *Flow) Begin(ctx context.Context, it *model.Item) (Draft, error) {
	slug, err := f.Items.CollectionSlug(ctx, it.CollectionID)
	if err != nil {
		return Draft{}, err
	}
	return f.begin(f.prepareItem(it, slug, false))
}

// BeginNew opens a new item (filled from its template) in a buffer; it is
// created when the buffer is submitted with changes. slug is its notebook.
func (f *Flow) BeginNew(it *model.Item, slug string) (Draft, error) {
	if slug == "" {
		var err error
		if slug, err = f.Items.DefaultNotebookSlug(context.Background()); err != nil {
			return Draft{}, err
		}
	}
	return f.begin(f.prepareItem(it, slug, true))
}

// BeginDav renders an event, task, journal entry or contact into a buffer.
func (f *Flow) BeginDav(ctx context.Context, o *model.DavObject) (Draft, error) {
	return f.begin(f.prepareDav(ctx, o))
}

// BeginNewDav opens a new DAV object of kind, filled with fields.
func (f *Flow) BeginNewDav(ctx context.Context, kind davdoc.Kind, slug string, fields davdoc.Fields) (Draft, error) {
	return f.begin(f.prepareNewDav(ctx, kind, slug, fields))
}

func (f *Flow) begin(sc *Sidecar, err error) (Draft, error) {
	if err != nil {
		return Draft{}, err
	}
	return draftOf(sc, []byte(sc.Base)), nil
}

// Draft opens an existing buffer: one this process has open, or one left by
// a process that is gone, which this process then owns. A buffer another
// running process has open is refused with *ErrInUse.
func (f *Flow) Draft(id string) (Draft, error) {
	sc, content, err := f.claim(id)
	if err != nil {
		return Draft{}, err
	}
	return draftOf(sc, content), nil
}

// Keep writes the editor's text to the buffer without saving it, so it
// survives a crash.
func (f *Flow) Keep(id string, content []byte) error {
	if _, _, err := f.claim(id); err != nil {
		return err
	}
	return f.Buffers.write(id, content)
}

// Submit saves the editor's text. Text equal to what was rendered is
// NoChanges and an empty text is Aborted; both delete the buffer, as a
// successful save does. On an error (a *model.ValidationError the user can
// fix, or any other) the buffer is kept with the submitted text.
func (f *Flow) Submit(ctx context.Context, id string, content []byte) (Result, error) {
	sc, _, err := f.claim(id)
	if err != nil {
		return Result{}, err
	}
	if err := f.Buffers.write(id, content); err != nil {
		return Result{}, err
	}
	if hashOf(content) == sc.Hash {
		return Result{Outcome: NoChanges}, f.Buffers.remove(id)
	}
	return f.save(ctx, sc, content)
}

// HasBuffer reports whether an edit of id is in progress.
func (f *Flow) HasBuffer(id string) bool {
	_, err := os.Stat(f.Buffers.mdPath(id))
	return err == nil
}
