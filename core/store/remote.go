package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"life/core/model"
)

// This file holds the client side of applying server state: objects pulled
// from the server are written as they are, with no outbox row, and become the
// base snapshot for later 3-way merges (section 6, "bases").

// ApplyItem writes an item received from the server (live or tombstone) and
// stores it as the base. It writes no outbox row. The item is not validated
// against this build's rules: the server accepted it, and refusing it here
// would lose it.
func (t *Tx) ApplyItem(it *model.Item) error {
	if err := t.mustBeClient("ApplyItem"); err != nil {
		return err
	}
	if it.Extra == nil {
		it.Extra = map[string]any{}
	}
	if err := t.writeItem(it); err != nil {
		return fmt.Errorf("store: apply item %s: %w", it.ID, err)
	}
	return t.SetBase(model.EntityItem, it.ID, it.Rev, it)
}

// ApplyCollection writes a collection received from the server and stores it
// as the base. When another local collection of the same kind holds the slug:
//
//   - a tombstone gives up its slug;
//   - a live one the server has never seen (rev 0) is merged into the remote
//     one: its items move to the remote collection (with new outbox rows) and
//     it disappears (decision 0015). Two devices that each created the
//     default notebook end up with one;
//   - a live one the server knows moves to a placeholder slug: the server
//     only lets one collection hold a slug, so this one's own change, later in
//     the same pull, gives it its new slug.
func (t *Tx) ApplyCollection(c *model.Collection) error {
	if err := t.mustBeClient("ApplyCollection"); err != nil {
		return err
	}
	other, err := t.slugHolder(c)
	if err != nil {
		return err
	}
	if !c.Deleted && other != nil {
		if err := t.releaseSlug(other); err != nil {
			return err
		}
	}
	if err := t.writeCollection(c); err != nil {
		return fmt.Errorf("store: apply collection %s: %w", c.ID, err)
	}
	if !c.Deleted && other != nil && !other.Deleted && other.Rev == 0 {
		if err := t.adopt(other.ID, c.ID); err != nil {
			return err
		}
	}
	return t.SetBase(model.EntityCollection, c.ID, c.Rev, c)
}

// adopt moves the items or DAV objects of a never-synced local collection to
// the remote collection that took its slug, then removes the local one. It was never
// pushed, so it is deleted outright, outbox row included.
func (t *Tx) adopt(localID, remoteID string) error {
	its, err := listItems(t.ctx, t.tx, ItemFilter{CollectionID: localID, Archived: ArchivedInclude, withDeleted: true})
	if err != nil {
		return err
	}
	// The new rows below carry the latest content of what was in it.
	if err := t.DropUnsyncedCollection(localID); err != nil {
		return err
	}
	for _, it := range its {
		it.CollectionID = remoteID
		if it.Deleted {
			if err := t.exec(`UPDATE items SET collection_id = ? WHERE id = ?`, remoteID, it.ID); err != nil {
				return err
			}
			continue
		}
		if err := t.PutItem(it); err != nil {
			return fmt.Errorf("store: move item %s to collection %s: %w", it.ID, remoteID, err)
		}
	}
	objs, err := listDav(t.ctx, t.tx, `collection_id = ?`, localID)
	if err != nil {
		return err
	}
	for _, o := range objs {
		o.CollectionID = remoteID
		if o.Deleted {
			if err := t.exec(`UPDATE dav_objects SET collection_id = ? WHERE id = ?`, remoteID, o.ID); err != nil {
				return err
			}
			continue
		}
		if err := t.PutDavObject(o); err != nil {
			return fmt.Errorf("store: move %s to collection %s: %w", o.Href, remoteID, err)
		}
	}
	if err := t.exec(`DELETE FROM bases WHERE entity = ? AND entity_id = ?`, model.EntityCollection, localID); err != nil {
		return err
	}
	return t.exec(`DELETE FROM collections WHERE id = ?`, localID)
}

// DropUnsyncedCollection drops the outbox rows of a collection the server
// never had, and the rows that put an item or DAV object into it: the server
// cannot have applied those, and would refuse them for ever. Deletes stay:
// what was deleted in it may be on the server, in its former collection.
func (t *Tx) DropUnsyncedCollection(id string) error {
	if err := t.exec(`DELETE FROM outbox WHERE entity IN (?, ?) AND op = ? AND json_extract(payload, '$.collection_id') = ?`,
		model.EntityItem, model.EntityDav, model.OpPut, id); err != nil {
		return err
	}
	return t.DropOutboxFor(model.EntityCollection, id)
}

// SetBase stores the last server version seen of an object.
func (t *Tx) SetBase(entity model.Entity, id string, rev int64, snapshot any) error {
	b, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	return t.exec(`INSERT INTO bases(entity, entity_id, rev, snapshot) VALUES (?, ?, ?, ?)
		ON CONFLICT(entity, entity_id) DO UPDATE SET rev = excluded.rev, snapshot = excluded.snapshot`,
		entity, id, rev, string(b))
}

// Base returns the base snapshot of an object, or ErrNotFound.
func (t *Tx) Base(entity model.Entity, id string) (rev int64, snapshot string, err error) {
	err = t.tx.QueryRowContext(t.ctx, `SELECT rev, snapshot FROM bases WHERE entity = ? AND entity_id = ?`, entity, id).
		Scan(&rev, &snapshot)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return rev, snapshot, err
}

// SetRev records the rev the server gave a local change, without logging it.
func (t *Tx) SetRev(entity model.Entity, id string, rev int64) error {
	switch entity {
	case model.EntityItem:
		return t.exec(`UPDATE items SET rev = ? WHERE id = ?`, rev, id)
	case model.EntityCollection:
		return t.exec(`UPDATE collections SET rev = ? WHERE id = ?`, rev, id)
	case model.EntityDav:
		return t.exec(`UPDATE dav_objects SET rev = ? WHERE id = ?`, rev, id)
	case model.EntityAttachment:
		return t.exec(`UPDATE attachments SET rev = ? WHERE id = ?`, rev, id)
	case model.EntityEntry:
		return t.exec(`UPDATE feed_entries SET rev = ? WHERE id = ?`, rev, id)
	}
	return fmt.Errorf("store: SetRev: unsupported entity %q", entity)
}

// LocalIDs lists every object of an entity, tombstones included, with its
// rev. A snapshot resync compares them with the server's (core/sync).
func (t *Tx) LocalIDs(entity model.Entity) (map[string]int64, error) {
	var table string
	switch entity {
	case model.EntityItem:
		table = "items"
	case model.EntityCollection:
		table = "collections"
	case model.EntityDav:
		table = "dav_objects"
	case model.EntityAttachment:
		table = "attachments"
	case model.EntityEntry:
		table = "feed_entries"
	default:
		return nil, fmt.Errorf("store: LocalIDs: unsupported entity %q", entity)
	}
	rows, err := t.tx.QueryContext(t.ctx, `SELECT id, rev FROM `+table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id string
		var rev int64
		if err := rows.Scan(&id, &rev); err != nil {
			return nil, err
		}
		out[id] = rev
	}
	return out, rows.Err()
}

// Conflict is a field-level merge loss recorded on this client (decision
// 0014). LosingVersion is JSON: the losing fields and the whole local object.
type Conflict struct {
	ID            string          `json:"id"`
	Entity        model.Entity    `json:"entity"`
	EntityID      string          `json:"entity_id"`
	LosingVersion json.RawMessage `json:"losing_version"`
	DeviceID      string          `json:"device_id,omitempty"`
	Created       model.Timestamp `json:"created"`
	Resolved      bool            `json:"resolved"`
}

// AddConflict records a merge loss and returns its ID.
func (t *Tx) AddConflict(entity model.Entity, id string, losing any, deviceID string) (string, error) {
	b, err := json.Marshal(losing)
	if err != nil {
		return "", err
	}
	cid := model.NewID()
	err = t.exec(`INSERT INTO conflicts(id, entity, entity_id, losing_version, device_id, created) VALUES (?, ?, ?, ?, nullif(?, ''), ?)`,
		cid, entity, id, string(b), deviceID, model.Now())
	return cid, err
}

// Conflicts lists recorded conflicts, newest first; resolved ones only when
// all is set.
func (db *DB) Conflicts(ctx context.Context, all bool) ([]Conflict, error) {
	q := `SELECT id, entity, entity_id, losing_version, coalesce(device_id, ''), created, resolved FROM conflicts`
	if !all {
		q += ` WHERE resolved = 0`
	}
	rows, err := db.QueryContext(ctx, q+` ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Conflict{}
	for rows.Next() {
		var c Conflict
		var lv string
		if err := rows.Scan(&c.ID, &c.Entity, &c.EntityID, &lv, &c.DeviceID, &c.Created, &c.Resolved); err != nil {
			return nil, err
		}
		c.LosingVersion = json.RawMessage(lv)
		out = append(out, c)
	}
	return out, rows.Err()
}

// ResolveConflict marks a conflict resolved. It is local bookkeeping, not
// synced data, so it writes no outbox row.
func (db *DB) ResolveConflict(ctx context.Context, id string) error {
	res, err := db.ExecContext(ctx, `UPDATE conflicts SET resolved = 1 WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ApplyDelete applies a delete received from the server: the object becomes
// a tombstone with that rev, and the tombstone becomes the base. An object
// this client never had is ignored.
func (t *Tx) ApplyDelete(entity model.Entity, id string, rev int64) error {
	if err := t.mustBeClient("ApplyDelete"); err != nil {
		return err
	}
	switch entity {
	case model.EntityItem:
		it, err := t.ItemAny(id)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		it.Deleted, it.Rev = true, rev
		return t.ApplyItem(it)
	case model.EntityCollection:
		c, err := t.CollectionAny(id)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		c.Deleted, c.Rev = true, rev
		return t.ApplyCollection(c)
	case model.EntityDav:
		o, err := t.DavAny(id)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		o.Deleted, o.Rev = true, rev
		return t.ApplyDav(o)
	case model.EntityAttachment:
		a, err := t.AttachmentAny(id)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		a.Deleted, a.Rev = true, rev
		return t.ApplyAttachment(a)
	case model.EntityEntry:
		return t.dropEntry(id)
	}
	return fmt.Errorf("store: ApplyDelete: unsupported entity %q", entity)
}

// DeferForeignKeys postpones foreign key checks to the commit of this
// transaction. A pull is applied in one transaction, and an item may arrive
// before a later change to its notebook (pull is ordered by latest rev).
func (t *Tx) DeferForeignKeys() error {
	return t.exec(`PRAGMA defer_foreign_keys = ON`)
}

// LiveItemsIn counts the live items in a collection.
func (t *Tx) LiveItemsIn(collectionID string) (int, error) {
	var n int
	err := t.tx.QueryRowContext(t.ctx, `SELECT count(*) FROM items WHERE collection_id = ? AND deleted = 0`, collectionID).Scan(&n)
	return n, err
}
