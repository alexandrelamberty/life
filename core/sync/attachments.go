package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"life/core/attachfiles"
	"life/core/blobs"
	"life/core/model"
	"life/core/store"
)

// Attachments (section 13, decision 0032). The rows sync like any object;
// the bytes go through /api/v1/blobs. A row is pushed only after its bytes
// are on the server, which refuses a row without them (code "blob"). An
// attachment never changes, so there is nothing to merge: a delete wins.

// reconcileAttachment settles a remote state against local outbox rows.
func (e *Engine) reconcileAttachment(tx *store.Tx, id string, remoteDeleted bool, rev int64, obj json.RawMessage, localDeleted bool) error {
	switch {
	case remoteDeleted:
		// Deleted elsewhere. The local row cannot hold an edit, so the
		// delete wins over a pending put as well.
		if err := tx.DropOutboxFor(model.EntityAttachment, id); err != nil {
			return err
		}
		return tx.ApplyDelete(model.EntityAttachment, id, rev)
	case localDeleted:
		// Deleted here: delete again on top of the server's rev.
		var remote model.Attachment
		if err := json.Unmarshal(obj, &remote); err != nil {
			return err
		}
		if err := tx.SetBase(model.EntityAttachment, id, rev, &remote); err != nil {
			return err
		}
		if err := tx.SetRev(model.EntityAttachment, id, rev); err != nil {
			return err
		}
		return tx.RebaseOutbox(model.EntityAttachment, id, 0, rev)
	}
	// The same row on both sides: take the server's.
	var remote model.Attachment
	if err := json.Unmarshal(obj, &remote); err != nil {
		return err
	}
	if err := tx.DropOutboxFor(model.EntityAttachment, id); err != nil {
		return err
	}
	return tx.ApplyAttachment(&remote)
}

// sweepEvery is how often a sync looks for files no attachment needs, and
// how old such a file must be: long enough for its row to be written.
const sweepEvery = 24 * time.Hour

// dropFiles removes the files of the attachments whose delete this sync
// brought or sent (decision 0144), and once a day (sweep) every other file
// nothing needs. The deletes are committed by then; a file that cannot be
// removed now is found by a later sweep.
func (e *Engine) dropFiles(ctx context.Context, r *Report, sweep bool) {
	f := attachfiles.Files{DB: e.DB, Blobs: e.Blobs, OpenDir: e.OpenDir}
	done := map[string]bool{}
	for _, a := range r.deleted {
		if !done[a.ID] {
			done[a.ID] = true
			_ = f.Drop(ctx, a)
		}
	}
	if !sweep || e.Blobs == nil {
		return
	}
	last, err := e.DB.SyncState(ctx, store.StateFilesSwept)
	if err != nil {
		return
	}
	now := time.Now() // not e.Now: compared with file times
	if t, err := time.Parse(time.RFC3339, last); err == nil && now.Sub(t) < sweepEvery && !t.After(now) {
		return
	}
	if _, err := f.Sweep(ctx, sweepEvery, now); err != nil {
		return
	}
	e.DB.SetSyncState(ctx, store.StateFilesSwept, now.UTC().Format(time.RFC3339))
}

// uploadFor sends the bytes of the attachment puts among the rows about to
// be pushed, when the server lacks them. A row whose bytes are not on this
// device cannot be pushed: it is left out (and kept) with an error.
func (e *Engine) uploadFor(ctx context.Context, r *Report, todo []store.OutboxEntry, skip map[string]bool) ([]store.OutboxEntry, error) {
	out := todo[:0:0]
	for _, o := range todo {
		if o.Entity != model.EntityAttachment || o.Op != model.OpPut {
			out = append(out, o)
			continue
		}
		var a model.Attachment
		if err := json.Unmarshal([]byte(o.Payload), &a); err != nil {
			return nil, err
		}
		err := e.upload(ctx, r, a.SHA256)
		switch {
		case errors.Is(err, blobs.ErrNotFound), errors.Is(err, errNoBlobStore):
			skip[o.OpID] = true
			msg := fmt.Sprintf("the file of attachment %s (%s) is not on this device", a.ID, a.Filename)
			if errors.Is(err, errNoBlobStore) {
				msg = fmt.Sprintf("attachment %s (%s) waits: this client does not store attachment files", a.ID, a.Filename)
			}
			r.notice("%s", msg)
			if err := e.DB.SetOutboxError(ctx, []string{o.OpID}, msg); err != nil {
				return nil, err
			}
			continue
		case err != nil:
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

var errNoBlobStore = errors.New("no blob store")

// upload sends one file unless the server has it already.
func (e *Engine) upload(ctx context.Context, r *Report, sum string) error {
	if e.Blobs == nil {
		return errNoBlobStore
	}
	f, err := e.Blobs.Open(sum)
	if err != nil {
		return err
	}
	defer f.Close()
	if ok, err := e.T.HasBlob(ctx, sum); err != nil || ok {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := e.T.PutBlob(ctx, sum, f, fi.Size()); err != nil {
		return fmt.Errorf("upload attachment file %s: %w", sum[:12], err)
	}
	r.Uploaded++
	return nil
}

// reupload sends every file this device holds that the server lacks. It
// runs after a resync caused by a server restore.
func (e *Engine) reupload(ctx context.Context, r *Report) error {
	if e.Blobs == nil {
		return nil
	}
	all, err := e.DB.Attachments(ctx)
	if err != nil {
		return err
	}
	done := map[string]bool{}
	for _, a := range all {
		if done[a.SHA256] {
			continue
		}
		done[a.SHA256] = true
		if err := e.upload(ctx, r, a.SHA256); err != nil && !errors.Is(err, blobs.ErrNotFound) {
			return err
		}
	}
	return nil
}

// Fetch makes sure the bytes with digest sum are on this device, downloading
// them when missing. ErrNoBlob: the server does not have them (yet).
func (e *Engine) Fetch(ctx context.Context, sum string) error {
	if e.Blobs == nil {
		return errNoBlobStore
	}
	if ok, err := e.Blobs.Has(sum); err != nil || ok {
		return err
	}
	rc, err := e.T.GetBlob(ctx, sum)
	if err != nil {
		return err
	}
	defer rc.Close()
	if _, _, err := e.Blobs.Put(rc, sum); err != nil {
		return fmt.Errorf("download attachment file %s: %w", sum[:12], err)
	}
	return nil
}

// downloadMissing fetches the bytes of every live attachment this device
// lacks (sync.attachments = "all"). A file the server lacks is reported and
// skipped; it comes on a later sync.
func (e *Engine) downloadMissing(ctx context.Context, r *Report) error {
	if e.Blobs == nil {
		return nil
	}
	all, err := e.DB.Attachments(ctx)
	if err != nil {
		return err
	}
	for _, a := range all {
		ok, err := e.Blobs.Has(a.SHA256)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		err = e.Fetch(ctx, a.SHA256)
		switch {
		case errors.Is(err, ErrNoBlob):
			r.notice("the server does not have the file of attachment %s (%s) yet", a.ID, a.Filename)
		case err != nil:
			return err
		default:
			r.Downloaded++
		}
	}
	return nil
}
