package sync

import (
	"encoding/json"
	"errors"
	"fmt"

	"life/core/ical"
	"life/core/merge"
	"life/core/model"
	"life/core/store"
)

// reconcileDav merges a remote state of an event, task, journal entry or
// contact into a pending local change (section 9): property by property
// with merge.Dav, and the whole local raw recorded as a conflict when a
// property changed on both sides. An edit beats a delete.
func (e *Engine) reconcileDav(tx *store.Tx, r *Report, id string, remoteDeleted bool, rev int64, obj json.RawMessage, localDeleted bool) error {
	local, err := tx.DavAny(id)
	if errors.Is(err, store.ErrNotFound) {
		if err := tx.DropOutboxFor(model.EntityDav, id); err != nil {
			return err
		}
		op := model.OpPut
		if remoteDeleted {
			op = model.OpDelete
		}
		return e.applyRemote(tx, r, model.EntityDav, id, op, rev, obj)
	}
	if err != nil {
		return fmt.Errorf("local dav object: %w", err)
	}
	var remote *model.DavObject
	if remoteDeleted {
		t := *local
		t.Deleted, t.Rev = true, rev
		remote = &t
	} else {
		remote = new(model.DavObject)
		if err := json.Unmarshal(obj, remote); err != nil {
			return err
		}
	}
	base, err := decodeBase[model.DavObject](tx, model.EntityDav, id)
	if err != nil {
		return err
	}
	if err := tx.DropOutboxFor(model.EntityDav, id); err != nil {
		return err
	}
	name := davName(local)
	switch merge.Resolve(localDeleted, remoteDeleted) {
	case merge.BothDeleted:
		return tx.ApplyDelete(model.EntityDav, id, rev)
	case merge.KeepRemote:
		r.notice("%s was deleted here but edited on another device: kept the edited version", name)
		if err := e.undeleteForRemote(tx, r, remote.CollectionID); err != nil {
			return err
		}
		return tx.ApplyDav(remote)
	case merge.KeepLocal:
		r.notice("%s was deleted on another device but edited here: restored it", name)
		if err := tx.SetBase(model.EntityDav, id, rev, remote); err != nil {
			return err
		}
		local.Deleted, local.Rev = false, rev
		return e.putDav(tx, r, local, nil)
	}

	baseRaw := ""
	if base != nil && !base.Deleted {
		baseRaw = base.Raw
	}
	res := merge.Dav(baseRaw, local.Raw, remote.Raw)
	merged := *remote
	merged.Raw = res.Raw
	// Where the object lives merges like a field: a local move wins when the
	// server did not move it too.
	if base != nil && (base.CollectionID != local.CollectionID || base.Href != local.Href) &&
		base.CollectionID == remote.CollectionID && base.Href == remote.Href {
		merged.CollectionID, merged.Href = local.CollectionID, local.Href
	}
	if res.Conflict() {
		r.Conflicts++
		losing := map[string]any{"properties": res.Conflicts, "local": local, "remote_rev": rev}
		if _, err := tx.AddConflict(model.EntityDav, id, losing, e.DeviceID); err != nil {
			return err
		}
		r.notice("%s was changed here and on another device: the other device's version of %s kept; see `life conflicts`",
			name, propList(res.Conflicts))
	}
	if merged.Raw == remote.Raw && merged.CollectionID == remote.CollectionID && merged.Href == remote.Href {
		if err := e.undeleteForRemote(tx, r, remote.CollectionID); err != nil {
			return err
		}
		return tx.ApplyDav(remote)
	}
	if err := tx.SetBase(model.EntityDav, id, rev, remote); err != nil {
		return err
	}
	merged.Rev, merged.Deleted, merged.Updated = rev, false, e.now()
	return e.putDav(tx, r, &merged, remote)
}

// putDav writes a local change (with its outbox row), first restoring its
// collection if that was deleted remotely. A result the store refuses keeps
// the remote version and records the local one as a conflict.
func (e *Engine) putDav(tx *store.Tx, r *Report, o *model.DavObject, remote *model.DavObject) error {
	if err := e.ensureCollection(tx, r, o.CollectionID); err != nil {
		return err
	}
	err := tx.PutDavObject(o)
	if err == nil || remote == nil || !refused(err) {
		return err
	}
	r.Conflicts++
	if _, err := tx.AddConflict(model.EntityDav, o.ID, map[string]any{"error": err.Error(), "local": o}, e.DeviceID); err != nil {
		return err
	}
	r.notice("%s: the merged version was refused (%v); kept the other device's version, see `life conflicts`", davName(o), err)
	return tx.ApplyDav(remote)
}

// refused reports whether a DAV write failed on the object, not the database.
func refused(err error) bool {
	var ve *model.ValidationError
	var ie *ical.Error
	return errors.As(err, &ve) || errors.As(err, &ie) ||
		errors.Is(err, store.ErrUIDConflict) || errors.Is(err, store.ErrComponentNotAllowed)
}

// davName describes an object in notices: `event "Dentist"`.
func davName(o *model.DavObject) string {
	kind := map[model.Component]string{model.CompEvent: "event", model.CompTodo: "task",
		model.CompJournal: "journal entry", model.CompCard: "contact"}[o.Component]
	if kind == "" {
		kind = "object"
	}
	if o.Summary != nil && *o.Summary != "" {
		return fmt.Sprintf("%s %q", kind, *o.Summary)
	}
	return fmt.Sprintf("%s %s", kind, o.UID)
}

func propList(ps []string) string {
	s := ""
	for i, p := range ps {
		if i > 0 {
			s += ", "
		}
		s += p
	}
	return s
}
