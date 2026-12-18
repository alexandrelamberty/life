package api

import (
	"encoding/json"
	"errors"
	"fmt"

	"life/core/ical"
	"life/core/model"
	"life/core/store"
	"life/core/syncapi"
)

// apply handles one push operation inside the push transaction. It returns
// an error only for database failures, which abort the whole request (the
// client retries it; op IDs make that safe).
//
// Only applied results are stored for replay: stale, gone and rejected wrote
// nothing, and evaluating them again can only give the same answer or a
// fresher one, since revs only grow (decision 0013).
func (s *Server) apply(tx *store.Tx, dev *store.Device, op syncapi.PushOp) (syncapi.PushResult, error) {
	res := syncapi.PushResult{OpID: op.OpID}
	reject := func(code, format string, args ...any) (syncapi.PushResult, error) {
		res.Status, res.Code, res.Error = syncapi.Rejected, code, fmt.Sprintf(format, args...)
		return res, nil
	}
	if !model.IsID(op.OpID) {
		return reject(syncapi.CodeInvalid, "op_id %q is not a ULID", op.OpID)
	}
	if stored, ok, err := tx.AppliedOp(op.OpID, dev.ID); err != nil || ok {
		if err != nil {
			return res, err
		}
		if err := json.Unmarshal([]byte(stored), &res); err != nil {
			return res, fmt.Errorf("stored result of %s: %w", op.OpID, err)
		}
		return res, nil
	}
	if op.Op != model.OpPut && op.Op != model.OpDelete {
		return reject(syncapi.CodeInvalid, "unknown op %q", op.Op)
	}
	tx.SetOrigin(store.Origin{DeviceID: dev.ID, OpID: op.OpID})
	var err error
	switch op.Entity {
	case model.EntityItem:
		res, err = s.applyItem(tx, op)
	case model.EntityCollection:
		res, err = s.applyCollection(tx, op)
	case model.EntityDav:
		res, err = s.applyDav(tx, op)
	case model.EntityAttachment:
		if s.opts.Blobs == nil {
			return reject(syncapi.CodeEntity, "this server does not store attachments")
		}
		res, err = s.applyAttachment(tx, op)
	case model.EntityEntry:
		res, err = s.applyEntry(tx, op)
	default:
		return reject(syncapi.CodeEntity, "this server does not store %q objects yet", op.Entity)
	}
	if err != nil || res.Status != syncapi.Applied {
		return res, err
	}
	b, err := json.Marshal(res)
	if err != nil {
		return res, err
	}
	return res, tx.RecordOp(op.OpID, dev.ID, string(b))
}

// check is the compare-and-swap of section 8, given the current object's
// state: whether it exists (purged tombstones do not), is deleted, and its
// rev. It returns a final result, or ok = true when the write may go ahead.
func check(op syncapi.PushOp, exists, deleted bool, rev int64, current func() (json.RawMessage, error)) (res syncapi.PushResult, ok bool, err error) {
	res.OpID = op.OpID
	switch {
	case !exists && op.BaseRev == 0:
		if op.Op == model.OpDelete {
			res.Status = syncapi.Gone // deleting something the server never had
			return res, false, nil
		}
		return res, true, nil
	case !exists:
		res.Status = syncapi.Gone // purged tombstone
		return res, false, nil
	case op.BaseRev != rev && deleted:
		res.Status, res.Rev = syncapi.Gone, rev
		return res, false, nil
	case op.BaseRev != rev:
		res.Status, res.Rev = syncapi.Stale, rev
		res.Object, err = current()
		return res, false, err
	case op.Op == model.OpDelete && deleted:
		res.Status, res.Rev = syncapi.Applied, rev // already deleted: nothing to do
		return res, false, nil
	}
	return res, true, nil
}

func (s *Server) applyItem(tx *store.Tx, op syncapi.PushOp) (syncapi.PushResult, error) {
	res := syncapi.PushResult{OpID: op.OpID}
	reject := func(code string, err error) (syncapi.PushResult, error) {
		res.Status, res.Code, res.Error = syncapi.Rejected, code, err.Error()
		return res, nil
	}
	var it model.Item
	if err := json.Unmarshal(op.Object, &it); err != nil {
		return reject(syncapi.CodeInvalid, fmt.Errorf("item: %w", err))
	}
	if it.ID != op.ID {
		return reject(syncapi.CodeInvalid, fmt.Errorf("object id %q does not match op id %q", it.ID, op.ID))
	}
	if len(it.Body) > s.opts.ItemBodyBytes {
		return reject(syncapi.CodeInvalid, fmt.Errorf("body: larger than %d bytes", s.opts.ItemBodyBytes))
	}
	cur, err := tx.ItemAny(op.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return res, err
	}
	exists := cur != nil
	var rev int64
	var deleted bool
	if exists {
		rev, deleted = cur.Rev, cur.Deleted
	}
	res, ok, err := check(op, exists, deleted, rev, func() (json.RawMessage, error) { return json.Marshal(cur) })
	if err != nil || !ok {
		return res, err
	}
	if op.Op == model.OpDelete {
		at := it.Updated
		if at.IsZero() {
			at = model.Now()
		}
		if err := tx.DeleteItem(op.ID, at); err != nil {
			return res, err
		}
		after, err := tx.ItemAny(op.ID)
		if err != nil {
			return res, err
		}
		res.Status, res.Rev = syncapi.Applied, after.Rev
		return res, nil
	}
	if err := tx.PutItem(&it); err != nil {
		var ve *model.ValidationError
		if errors.As(err, &ve) {
			code := syncapi.CodeInvalid
			if ve.Field == "collection" {
				code = syncapi.CodeCollection
			}
			return reject(code, err)
		}
		return res, err
	}
	res.Status, res.Rev = syncapi.Applied, it.Rev
	return res, nil
}

func (s *Server) applyCollection(tx *store.Tx, op syncapi.PushOp) (syncapi.PushResult, error) {
	res := syncapi.PushResult{OpID: op.OpID}
	reject := func(code string, err error) (syncapi.PushResult, error) {
		res.Status, res.Code, res.Error = syncapi.Rejected, code, err.Error()
		return res, nil
	}
	var c model.Collection
	if err := json.Unmarshal(op.Object, &c); err != nil {
		return reject(syncapi.CodeInvalid, fmt.Errorf("collection: %w", err))
	}
	if c.ID != op.ID {
		return reject(syncapi.CodeInvalid, fmt.Errorf("object id %q does not match op id %q", c.ID, op.ID))
	}
	cur, err := tx.CollectionAny(op.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return res, err
	}
	exists := cur != nil
	var rev int64
	var deleted bool
	if exists {
		rev, deleted = cur.Rev, cur.Deleted
	}
	res, ok, err := check(op, exists, deleted, rev, func() (json.RawMessage, error) { return json.Marshal(cur) })
	if err != nil || !ok {
		return res, err
	}
	if op.Op == model.OpDelete {
		at := c.Updated
		if at.IsZero() {
			at = model.Now()
		}
		if cur.Kind != model.KindNotebook {
			// A client deletes a calendar or address book only when it is
			// empty on the server too (decision 0025).
			n, err := tx.LiveDavIn(op.ID)
			if err != nil {
				return res, err
			}
			if n > 0 {
				return reject(syncapi.CodeNotEmpty, fmt.Errorf("%s %q holds %d objects", cur.Kind, cur.Slug, n))
			}
		}
		if err := tx.DeleteCollection(op.ID, at); err != nil {
			if errors.Is(err, store.ErrNotEmpty) {
				return reject(syncapi.CodeNotEmpty, err)
			}
			return res, err
		}
		after, err := tx.CollectionAny(op.ID)
		if err != nil {
			return res, err
		}
		res.Status, res.Rev = syncapi.Applied, after.Rev
		return res, nil
	}
	if exists && cur.Kind != c.Kind {
		return reject(syncapi.CodeInvalid, fmt.Errorf("a %s cannot become a %s", cur.Kind, c.Kind))
	}
	if err := tx.PutCollection(&c); err != nil {
		var ve *model.ValidationError
		switch {
		case errors.As(err, &ve):
			return reject(syncapi.CodeInvalid, err)
		case errors.Is(err, store.ErrSlugTaken):
			return reject(syncapi.CodeSlugTaken, err)
		}
		return res, err
	}
	res.Status, res.Rev = syncapi.Applied, c.Rev
	return res, nil
}

func (s *Server) applyDav(tx *store.Tx, op syncapi.PushOp) (syncapi.PushResult, error) {
	res := syncapi.PushResult{OpID: op.OpID}
	reject := func(code string, err error) (syncapi.PushResult, error) {
		res.Status, res.Code, res.Error = syncapi.Rejected, code, err.Error()
		return res, nil
	}
	var o model.DavObject
	if err := json.Unmarshal(op.Object, &o); err != nil {
		return reject(syncapi.CodeInvalid, fmt.Errorf("dav object: %w", err))
	}
	if o.ID != op.ID {
		return reject(syncapi.CodeInvalid, fmt.Errorf("object id %q does not match op id %q", o.ID, op.ID))
	}
	if len(o.Raw) > s.opts.DavObjectBytes {
		return reject(syncapi.CodeInvalid, fmt.Errorf("raw: larger than %d bytes", s.opts.DavObjectBytes))
	}
	cur, err := tx.DavAny(op.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return res, err
	}
	exists := cur != nil
	var rev int64
	var deleted bool
	if exists {
		rev, deleted = cur.Rev, cur.Deleted
	}
	res, ok, err := check(op, exists, deleted, rev, func() (json.RawMessage, error) { return json.Marshal(cur) })
	if err != nil || !ok {
		return res, err
	}
	if op.Op == model.OpDelete {
		if err := tx.DeleteDav(op.ID); err != nil {
			return res, err
		}
		after, err := tx.DavAny(op.ID)
		if err != nil {
			return res, err
		}
		res.Status, res.Rev = syncapi.Applied, after.Rev
		return res, nil
	}
	// A collection that is deleted on the server is no place to write to.
	if c, err := tx.CollectionAny(o.CollectionID); err == nil && (c.Deleted || c.Kind == model.KindNotebook) {
		return reject(syncapi.CodeCollection, fmt.Errorf("%s %q is deleted or not a calendar or address book", c.Kind, c.Slug))
	} else if errors.Is(err, store.ErrNotFound) {
		return reject(syncapi.CodeCollection, fmt.Errorf("no calendar or address book %s", o.CollectionID))
	}
	if err := tx.PutDavObject(&o); err != nil {
		var ve *model.ValidationError
		var ie *ical.Error
		switch {
		case errors.Is(err, store.ErrUIDConflict):
			return reject(syncapi.CodeUIDTaken, err)
		case errors.Is(err, store.ErrComponentNotAllowed):
			return reject(syncapi.CodeComponent, err)
		case errors.As(err, &ve), errors.As(err, &ie):
			return reject(syncapi.CodeInvalid, err)
		}
		return res, err
	}
	res.Status, res.Rev = syncapi.Applied, o.Rev
	return res, nil
}

// applyEntry sets a feed entry's read and starred state (decision 0116).
// Devices never make or delete entries: the server does, from the feeds it
// reads. An entry that is not there (removed, purged) is gone.
func (s *Server) applyEntry(tx *store.Tx, op syncapi.PushOp) (syncapi.PushResult, error) {
	res := syncapi.PushResult{OpID: op.OpID}
	if op.Op != model.OpPut {
		res.Status, res.Code, res.Error = syncapi.Rejected, syncapi.CodeInvalid, "entries are removed by the server only"
		return res, nil
	}
	var st model.EntryState
	if err := json.Unmarshal(op.Object, &st); err != nil || st.ID != op.ID {
		res.Status, res.Code, res.Error = syncapi.Rejected, syncapi.CodeInvalid, fmt.Sprintf("entry state for %s: bad object", op.ID)
		return res, nil
	}
	cur, err := tx.EntryAny(op.ID)
	if errors.Is(err, store.ErrNotFound) {
		res.Status = syncapi.Gone
		return res, nil
	}
	if err != nil {
		return res, err
	}
	res, ok, err := check(op, true, cur.Deleted, cur.Rev, func() (json.RawMessage, error) { return json.Marshal(cur) })
	if err != nil || !ok {
		return res, err
	}
	if cur.Deleted {
		res.Status, res.Rev = syncapi.Gone, cur.Rev
		return res, nil
	}
	if err := tx.SetEntryState(st); err != nil {
		return res, err
	}
	after, err := tx.EntryAny(op.ID)
	if err != nil {
		return res, err
	}
	res.Status, res.Rev = syncapi.Applied, after.Rev
	return res, nil
}
