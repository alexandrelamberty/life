package api

import (
	"encoding/json"
	"errors"
	"fmt"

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
	if c.Kind != model.KindNotebook {
		return reject(syncapi.CodeEntity, fmt.Errorf("%s collections are synced from M3/M4 on", c.Kind))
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
