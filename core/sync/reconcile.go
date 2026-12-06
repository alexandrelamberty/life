package sync

import (
	"encoding/json"
	"errors"
	"fmt"

	"life/core/merge"
	"life/core/model"
	"life/core/store"
)

// reconcileItem merges a remote state of an item into a pending local change
// (section 9). The outbox rows of the item are replaced by at most one new
// row: the merged result when it still differs from the server.
func (e *Engine) reconcileItem(tx *store.Tx, r *Report, id string, remoteDeleted bool, rev int64, obj json.RawMessage, localDeleted bool) error {
	local, err := tx.ItemAny(id)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("local item: %w", err)
	}
	if errors.Is(err, store.ErrNotFound) {
		if err := tx.DropOutboxFor(model.EntityItem, id); err != nil {
			return err
		}
		op := model.OpPut
		if remoteDeleted {
			op = model.OpDelete
		}
		return e.applyRemote(tx, r, model.EntityItem, id, op, rev, obj)
	}
	if err != nil {
		return err
	}
	var remote *model.Item
	if remoteDeleted {
		t := *local
		t.Deleted, t.Rev = true, rev
		remote = &t
	} else {
		remote = new(model.Item)
		if err := json.Unmarshal(obj, remote); err != nil {
			return err
		}
	}
	base, err := decodeBase[model.Item](tx, model.EntityItem, id)
	if err != nil {
		return err
	}
	if err := tx.DropOutboxFor(model.EntityItem, id); err != nil {
		return err
	}
	name := local.DisplayTitle()
	switch merge.Resolve(localDeleted, remoteDeleted) {
	case merge.BothDeleted:
		return tx.ApplyDelete(model.EntityItem, id, rev)
	case merge.KeepRemote:
		r.notice("%s %q was deleted here but edited on another device: kept the edited version", local.Type, name)
		if err := e.undeleteForRemote(tx, r, remote.CollectionID); err != nil {
			return err
		}
		return tx.ApplyItem(remote)
	case merge.KeepLocal:
		r.notice("%s %q was deleted on another device but edited here: restored it", local.Type, name)
		if err := tx.SetBase(model.EntityItem, id, rev, remote); err != nil {
			return err
		}
		local.Deleted, local.Rev = false, rev
		return e.putItem(tx, r, local, remote)
	}

	res := merge.Item(base, local, remote)
	if len(res.Conflicts) > 0 {
		r.Conflicts++
		losing := map[string]any{"fields": res.Conflicts, "local": local, "remote_rev": rev}
		if _, err := tx.AddConflict(model.EntityItem, id, losing, e.DeviceID); err != nil {
			return err
		}
		r.notice("%s %q was changed here and on another device: the other device's %s kept; see `life conflicts`",
			local.Type, name, fieldList(res.Conflicts))
	}
	if res.Changed(remote) {
		if err := tx.SetBase(model.EntityItem, id, rev, remote); err != nil {
			return err
		}
		res.Item.Rev = rev
		if err := e.putItem(tx, r, res.Item, remote); err != nil {
			return err
		}
	} else {
		if err := e.undeleteForRemote(tx, r, remote.CollectionID); err != nil {
			return err
		}
		if err := tx.ApplyItem(remote); err != nil {
			return err
		}
	}
	if res.BodyConflict {
		cp := merge.ConflictCopy(res.Item, res.LocalBody, model.NewID(), e.deviceName(), e.now())
		if err := e.putItem(tx, r, cp, nil); err != nil {
			return err
		}
		r.ConflictCopies++
		r.notice("%s %q: both devices changed the same lines; your text is in the conflict copy %s", local.Type, name, cp.ID)
	}
	return nil
}

// putItem writes a local change (with its outbox row), first restoring its
// notebook if that was deleted remotely. A result that fails validation is
// not written: the remote version is kept and the local one recorded as a
// conflict, so nothing is lost.
func (e *Engine) putItem(tx *store.Tx, r *Report, it *model.Item, remote *model.Item) error {
	if err := e.ensureCollection(tx, r, it.CollectionID); err != nil {
		return err
	}
	err := tx.PutItem(it)
	var ve *model.ValidationError
	if !errors.As(err, &ve) || remote == nil {
		return err
	}
	r.Conflicts++
	if _, err := tx.AddConflict(model.EntityItem, it.ID, map[string]any{"error": err.Error(), "local": it}, e.DeviceID); err != nil {
		return err
	}
	r.notice("%s %q: the merged version was invalid (%v); kept the other device's version, see `life conflicts`", it.Type, it.DisplayTitle(), err)
	return tx.ApplyItem(remote)
}

// reconcileCollection merges a remote state of a collection into a pending
// local change. Remote wins each property both sides changed.
func (e *Engine) reconcileCollection(tx *store.Tx, r *Report, id string, remoteDeleted bool, rev int64, obj json.RawMessage, localDeleted bool) error {
	local, err := tx.CollectionAny(id)
	if errors.Is(err, store.ErrNotFound) {
		if err := tx.DropOutboxFor(model.EntityCollection, id); err != nil {
			return err
		}
		op := model.OpPut
		if remoteDeleted {
			op = model.OpDelete
		}
		return e.applyRemote(tx, r, model.EntityCollection, id, op, rev, obj)
	}
	if err != nil {
		return err
	}
	var remote *model.Collection
	if remoteDeleted {
		t := *local
		t.Deleted, t.Rev = true, rev
		remote = &t
	} else {
		remote = new(model.Collection)
		if err := json.Unmarshal(obj, remote); err != nil {
			return err
		}
	}
	base, err := decodeBase[model.Collection](tx, model.EntityCollection, id)
	if err != nil {
		return err
	}
	if err := tx.DropOutboxFor(model.EntityCollection, id); err != nil {
		return err
	}
	switch merge.Resolve(localDeleted, remoteDeleted) {
	case merge.BothDeleted:
		return tx.ApplyDelete(model.EntityCollection, id, rev)
	case merge.KeepRemote:
		r.notice("%s %q was deleted here but changed on another device: kept it", kindName(remote.Kind), remote.Slug)
		return tx.ApplyCollection(remote)
	case merge.KeepLocal:
		return e.keepCollection(tx, r, local, rev)
	}
	res := merge.Collection(base, local, remote)
	if len(res.Conflicts) > 0 {
		r.Conflicts++
		losing := map[string]any{"fields": res.Conflicts, "local": local, "remote_rev": rev}
		if _, err := tx.AddConflict(model.EntityCollection, id, losing, e.DeviceID); err != nil {
			return err
		}
	}
	if merge.SameCollection(res.Collection, remote) {
		return tx.ApplyCollection(remote)
	}
	if err := tx.ApplyCollection(remote); err != nil {
		return err
	}
	res.Collection.Rev = rev
	if err := tx.PutCollection(res.Collection); err != nil {
		if errors.Is(err, store.ErrSlugTaken) {
			r.notice("%s %q: the local slug %q is taken; kept %q", kindName(remote.Kind), remote.DisplayName, res.Collection.Slug, remote.Slug)
			return nil
		}
		return err
	}
	return nil
}

func (e *Engine) deviceName() string {
	if e.DeviceName != "" {
		return e.DeviceName
	}
	return "this device"
}

func fieldList(cs []merge.FieldConflict) string {
	s := ""
	for i, c := range cs {
		if i > 0 {
			s += ", "
		}
		s += c.Field
	}
	if len(cs) == 1 {
		return s + " was"
	}
	return fmt.Sprintf("%s were", s)
}
