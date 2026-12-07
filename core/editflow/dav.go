package editflow

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"life/core/davdoc"
	"life/core/doc"
	"life/core/merge"
	"life/core/model"
	"life/core/store"
)

// EditDav opens an event, task, journal entry or contact in the editor. Only
// the fields the user changes are written back to its iCalendar or vCard
// text; everything else keeps its bytes (D2).
func (f *Flow) EditDav(ctx context.Context, o *model.DavObject) (Result, error) {
	sc, err := f.prepareDav(ctx, o)
	if err != nil {
		return Result{}, err
	}
	return f.loop(ctx, sc)
}

// prepareDav renders a DAV object into a new buffer.
func (f *Flow) prepareDav(ctx context.Context, o *model.DavObject) (*Sidecar, error) {
	rendered, notes, err := f.Dav.Document(ctx, o)
	if err != nil {
		return nil, err
	}
	f.warnNotes(davdoc.KindOf(o.Component), notes)
	slug := ""
	if c, err := f.Dav.DB.Collection(ctx, o.CollectionID); err == nil {
		slug = c.Slug
	}
	sc := &Sidecar{ID: o.ID, Entity: EntityDav, Kind: davdoc.KindOf(o.Component), UID: o.UID, Rev: o.Rev,
		Updated: o.Updated, Created: o.Created, Collection: slug, Raw: o.Raw, Started: model.Now(), Owner: f.owner()}
	if err := f.Buffers.create(sc, rendered); err != nil {
		return nil, err
	}
	return sc, nil
}

// NewDav opens a new object of kind, filled with fields, in the editor and
// creates it when the buffer is saved with changes. slug names its
// collection ("" = the default, see dav.Service.Collection).
func (f *Flow) NewDav(ctx context.Context, kind davdoc.Kind, slug string, fields davdoc.Fields) (Result, error) {
	sc, err := f.prepareNewDav(ctx, kind, slug, fields)
	if err != nil {
		return Result{}, err
	}
	return f.loop(ctx, sc)
}

// prepareNewDav renders a new DAV object into a new buffer.
func (f *Flow) prepareNewDav(ctx context.Context, kind davdoc.Kind, slug string, fields davdoc.Fields) (*Sidecar, error) {
	c, err := f.Dav.Collection(ctx, kind, slug)
	if err != nil {
		return nil, err
	}
	m := davdoc.Meta{ID: model.NewID(), Kind: kind, Collection: c.Slug}
	rendered, err := davdoc.Render(m, fields, f.location())
	if err != nil {
		return nil, err
	}
	sc := &Sidecar{ID: m.ID, Entity: EntityDav, Kind: kind, New: true, Collection: c.Slug, Started: model.Now(), Owner: f.owner()}
	if err := f.Buffers.create(sc, rendered); err != nil {
		return nil, err
	}
	return sc, nil
}

// warnNotes tells the user what the document does not show.
func (f *Flow) warnNotes(kind davdoc.Kind, n davdoc.Notes) {
	if f.Warn == nil {
		return
	}
	if n.Overrides > 0 {
		f.Warn(fmt.Sprintf("this %s has %d changed occurrence(s); they are kept, and edited only in a calendar app", kind, n.Overrides))
	}
	if n.Alarms > 0 {
		f.Warn(fmt.Sprintf("this %s has %d reminder(s); they are kept as they are", kind, n.Alarms))
	}
}

// saveDav parses, validates and writes a DAV buffer (steps 5–8).
func (f *Flow) saveDav(ctx context.Context, sc *Sidecar, content []byte) (Result, error) {
	m, fields, err := davdoc.Parse(content, sc.Kind)
	if errors.Is(err, doc.ErrEmpty) {
		return Result{Outcome: Aborted}, f.Buffers.remove(sc.ID)
	}
	if err != nil {
		return Result{}, err
	}
	if m.Kind != sc.Kind {
		return Result{}, &model.ValidationError{Field: davdoc.KeyKind, Msg: fmt.Sprintf(
			"is read-only: a %s cannot become a %s; set it back to %s", sc.Kind, m.Kind, sc.Kind)}
	}
	f.warnDavReadOnly(sc, m)
	if err := davdoc.Validate(sc.Kind, fields); err != nil {
		return Result{}, err
	}
	slug := m.Collection
	if slug == "" {
		slug = sc.Collection
	}
	if sc.New {
		o, err := f.Dav.CreateID(ctx, sc.ID, sc.Kind, slug, fields)
		if err != nil {
			return Result{}, err
		}
		return Result{Outcome: Saved, Object: o}, f.Buffers.remove(sc.ID)
	}

	cur, err := f.Dav.DB.DavAny(ctx, sc.ID)
	if errors.Is(err, store.ErrNotFound) {
		return Result{}, fmt.Errorf("%s is no longer in the database; your text is kept, see: life recover", sc.ID)
	}
	if err != nil {
		return Result{}, err
	}
	_, old, _, err := davdoc.Extract(sc.Raw)
	if err != nil {
		return Result{}, fmt.Errorf("%s: %w; your text is kept, see: life recover", sc.ID, err)
	}
	// The edit, applied to the text it was rendered from.
	local, err := davdoc.Apply(sc.Raw, sc.Kind, old, fields, f.Dav.Options())
	if err != nil {
		return Result{}, err
	}
	switch {
	case cur.Deleted:
		// Deleted during the edit: the edit wins (section 9).
		if f.Warn != nil {
			f.Warn(fmt.Sprintf("%s was deleted while you were editing it; it is restored with your changes", sc.ID))
		}
	case cur.Rev != sc.Rev || cur.Raw != sc.Raw:
		return f.mergeDav(ctx, sc, cur, local, slug)
	case local == cur.Raw && slug == sc.Collection:
		// Only formatting changed.
		return Result{Outcome: NoChanges}, f.Buffers.remove(sc.ID)
	}
	if err := f.Dav.SaveRaw(ctx, cur, local, slug); err != nil {
		return Result{}, err
	}
	return Result{Outcome: Saved, Object: cur}, f.Buffers.remove(sc.ID)
}

// mergeDav handles an object that changed while it was being edited (step
// 7): its text when rendered is the base, the edit applied to it is local
// and the current text is remote. Properties changed on both sides keep the
// current value; the edit is recorded for `life conflicts`.
func (f *Flow) mergeDav(ctx context.Context, sc *Sidecar, cur *model.DavObject, local, slug string) (Result, error) {
	res := merge.Dav(sc.Raw, local, cur.Raw)
	localObj := *cur
	localObj.Raw = local
	merged := cur
	merged.Raw = res.Raw
	if slug != sc.Collection { // a move in the buffer wins unless the object was moved too
		if c, err := f.Dav.DB.Collection(ctx, cur.CollectionID); err == nil && c.Slug == sc.Collection {
			if err := f.Dav.SetCollection(ctx, merged, slug); err != nil {
				return Result{}, err
			}
		}
	}
	err := f.Dav.DB.Update(ctx, func(tx *store.Tx) error {
		if res.Conflict() {
			losing := map[string]any{"properties": res.Conflicts, "local": &localObj, "remote_rev": cur.Rev}
			if _, err := tx.AddConflict(model.EntityDav, sc.ID, losing, f.DeviceID); err != nil {
				return err
			}
		}
		return f.Dav.SaveTx(tx, merged)
	})
	if err != nil {
		return Result{}, err
	}
	if f.Warn != nil {
		f.Warn(fmt.Sprintf("%s changed while you were editing it; your edit was merged", sc.ID))
		if res.Conflict() {
			f.Warn(fmt.Sprintf("%s also changed elsewhere: kept that version, yours is in `life conflicts`",
				strings.Join(res.Conflicts, ", ")))
		}
	}
	return Result{Outcome: Saved, Object: merged, Merged: true, Properties: res.Conflicts}, f.Buffers.remove(sc.ID)
}

// warnDavReadOnly tells the user that edits to read-only keys are ignored
// (step 6): they are never written, since the object keeps its own.
func (f *Flow) warnDavReadOnly(sc *Sidecar, m davdoc.Meta) {
	if f.Warn == nil {
		return
	}
	warn := func(key string) { f.Warn(fmt.Sprintf("%s is read-only; your change was undone", key)) }
	if m.ID != sc.ID {
		warn(davdoc.KeyID)
	}
	if !sc.New {
		if m.UID != sc.UID {
			warn(davdoc.KeyUID)
		}
		if m.Rev != sc.Rev {
			warn(davdoc.KeyRev)
		}
		if !m.Updated.Equal(sc.Updated.Time) {
			warn(davdoc.KeyUpdated)
		}
	}
}
