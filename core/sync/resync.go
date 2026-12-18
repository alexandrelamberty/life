package sync

import (
	"context"
	"encoding/json"
	"fmt"

	"life/core/merge"
	"life/core/model"
	"life/core/store"
	"life/core/syncapi"
)

// resync replaces the cursor-based pull with the server's full state
// (section 8): on first sync, on `life sync --full`, when the cursor is older
// than the tombstone retention (reason "gone"), and when the server epoch
// changed after a restore (reason "epoch"), and once for a client from
// before calendars and contacts were synced (reason "dav", decision 0025).
// The outbox is always kept.
//
// Objects with pending local changes merge as in a pull. For the others:
//
//   - reason "epoch" (decision 0016): the restored server may be older than
//     this device. A local object the snapshot lacks, or whose local rev is
//     newer than the snapshot's, is queued again so the server gets it back.
//   - any other reason: a local object the snapshot lacks was deleted and its
//     tombstone purged on the server, so it is deleted here too.
func (e *Engine) resync(ctx context.Context, r *Report, reason string) error {
	r.Resync = reason
	var changes []syncapi.Change
	end, err := e.T.Snapshot(ctx, func(c syncapi.Change) error {
		changes = append(changes, c)
		return nil
	})
	if err != nil {
		return err
	}
	err = e.DB.Update(ctx, func(tx *store.Tx) error {
		if err := tx.DeferForeignKeys(); err != nil {
			return err
		}
		seen := map[model.Entity]map[string]bool{model.EntityCollection: {}, model.EntityItem: {}, model.EntityDav: {},
			model.EntityAttachment: {}, model.EntityEntry: {}}
		for _, ch := range changes {
			if seen[ch.Entity] == nil {
				continue
			}
			seen[ch.Entity][ch.ID] = true
			if reason == "epoch" {
				if err := e.keepNewerLocal(tx, ch); err != nil {
					return err
				}
			}
			if err := e.pulled(tx, r, ch); err != nil {
				return fmt.Errorf("apply %s %s: %w", ch.Entity, ch.ID, err)
			}
		}
		// Contents before collections: a collection is only deleted once empty.
		for _, entity := range []model.Entity{model.EntityEntry, model.EntityItem, model.EntityAttachment, model.EntityDav, model.EntityCollection} {
			if err := e.missingFromSnapshot(tx, r, entity, seen[entity], reason); err != nil {
				return err
			}
		}
		if err := tx.SetCursor(end.Cursor); err != nil {
			return err
		}
		if err := tx.SetSyncState(store.StateDavSynced, "1"); err != nil {
			return err
		}
		return tx.SetSyncState(store.StateEpoch, end.Epoch)
	})
	if err != nil || reason != "epoch" {
		return err
	}
	// The server's attachment files are backed up apart from its database,
	// so a restored server can name files it no longer has (decision 0032).
	return e.reupload(ctx, r)
}

func (e *Engine) missingFromSnapshot(tx *store.Tx, r *Report, entity model.Entity, seen map[string]bool, reason string) error {
	ids, err := tx.LocalIDs(entity)
	if err != nil {
		return err
	}
	for id, rev := range ids {
		if seen[id] || rev == 0 {
			continue // rev 0: created here, never synced; its outbox row pushes it
		}
		ob, err := tx.OutboxFor(entity, id)
		if err != nil {
			return err
		}
		if len(ob) > 0 && entity != model.EntityEntry {
			continue // pushed with its base rev; the server answers gone, and the edit wins
		}
		// An entry the server no longer has is gone, also after a restore:
		// only the server makes entries (decision 0116).
		if reason != "epoch" || entity == model.EntityEntry {
			if err := tx.ApplyDelete(entity, id, rev); err != nil {
				return err
			}
			continue
		}
		if err := e.requeue(tx, entity, id, 0); err != nil {
			return err
		}
	}
	return nil
}

// keepNewerLocal queues the local version of an object again when the
// restored server's copy is older than what this device last saw.
func (e *Engine) keepNewerLocal(tx *store.Tx, ch syncapi.Change) error {
	ob, err := tx.OutboxFor(ch.Entity, ch.ID)
	if err != nil || len(ob) > 0 {
		return err
	}
	switch ch.Entity {
	case model.EntityItem:
		local, err := tx.ItemAny(ch.ID)
		if err != nil || local.Rev <= ch.Rev {
			return nil
		}
		if ch.Op == model.OpPut {
			var remote model.Item
			if err := json.Unmarshal(ch.Object, &remote); err != nil {
				return err
			}
			if merge.SameContent(local, &remote) && !local.Deleted {
				return nil
			}
			if err := tx.SetBase(ch.Entity, ch.ID, ch.Rev, &remote); err != nil {
				return err
			}
		}
	case model.EntityCollection:
		local, err := tx.CollectionAny(ch.ID)
		if err != nil || local.Rev <= ch.Rev {
			return nil
		}
		if ch.Op == model.OpPut {
			var remote model.Collection
			if err := json.Unmarshal(ch.Object, &remote); err != nil {
				return err
			}
			if merge.SameCollection(local, &remote) && !local.Deleted {
				return nil
			}
			if err := tx.SetBase(ch.Entity, ch.ID, ch.Rev, &remote); err != nil {
				return err
			}
		}
	case model.EntityDav:
		local, err := tx.DavAny(ch.ID)
		if err != nil || local.Rev <= ch.Rev {
			return nil
		}
		if ch.Op == model.OpPut {
			var remote model.DavObject
			if err := json.Unmarshal(ch.Object, &remote); err != nil {
				return err
			}
			if local.Raw == remote.Raw && local.Href == remote.Href && local.CollectionID == remote.CollectionID && !local.Deleted {
				return nil
			}
			if err := tx.SetBase(ch.Entity, ch.ID, ch.Rev, &remote); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	return e.requeue(tx, ch.Entity, ch.ID, ch.Rev)
}

// requeue writes the object's current local state as a new local change on
// top of base rev.
func (e *Engine) requeue(tx *store.Tx, entity model.Entity, id string, base int64) error {
	switch entity {
	case model.EntityItem:
		it, err := tx.ItemAny(id)
		if err != nil {
			return err
		}
		if it.Deleted {
			if base == 0 {
				return nil // deleted here, unknown there: nothing to restore
			}
			it.Deleted, it.Rev = false, base
			if err := tx.ApplyItem(it); err != nil {
				return err
			}
			return tx.DeleteItem(id, it.Updated)
		}
		it.Rev = base
		return tx.PutItem(it)
	case model.EntityCollection:
		c, err := tx.CollectionAny(id)
		if err != nil {
			return err
		}
		if c.Deleted {
			if base == 0 {
				return nil
			}
			c.Deleted, c.Rev = false, base
			if err := tx.ApplyCollection(c); err != nil {
				return err
			}
			return tx.DeleteCollection(id, c.Updated)
		}
		c.Rev = base
		return tx.PutCollection(c)
	case model.EntityDav:
		o, err := tx.DavAny(id)
		if err != nil {
			return err
		}
		if o.Deleted {
			if base == 0 {
				return nil
			}
			o.Deleted, o.Rev = false, base
			if err := tx.ApplyDav(o); err != nil {
				return err
			}
			return tx.DeleteDav(id)
		}
		o.Rev = base
		return tx.PutDavObject(o)
	case model.EntityAttachment:
		a, err := tx.AttachmentAny(id)
		if err != nil {
			return err
		}
		if a.Deleted {
			if base == 0 {
				return nil
			}
			a.Deleted, a.Rev = false, base
			if err := tx.ApplyAttachment(a); err != nil {
				return err
			}
			return tx.DeleteAttachment(id)
		}
		a.Rev = base
		return tx.PutAttachment(a)
	}
	return nil
}
