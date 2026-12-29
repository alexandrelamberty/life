package sync

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"life/core/blobs"
	"life/core/model"
	"life/core/store"
	"life/core/syncapi"
)

// Engine runs sync cycles for one client database.
type Engine struct {
	DB         *store.DB
	T          Transport
	DeviceID   string                 // recorded with conflicts
	DeviceName string                 // used in conflict copy titles
	Now        func() model.Timestamp // nil = model.Now
	PageSize   int                    // pull page size; 0 = server default
	// Blobs holds attachment bytes on this device. nil = attachment rows
	// sync, but their bytes are neither uploaded nor downloaded, and new
	// attachments made here wait in the outbox.
	Blobs *blobs.Store
	// DownloadAll fetches every attachment's bytes after each sync
	// (sync.attachments = "all"); otherwise they come when opened.
	DownloadAll bool
	// OpenDir holds the copies of attachments opened in other programs; the
	// copy goes with the attachment. "" = none.
	OpenDir string
}

// Report says what a sync did.
type Report struct {
	Pulled         int      `json:"pulled"`
	Pushed         int      `json:"pushed"`
	Merged         int      `json:"merged"`
	Conflicts      int      `json:"conflicts"`
	ConflictCopies int      `json:"conflict_copies"`
	Rejected       int      `json:"rejected"`
	Uploaded       int      `json:"uploaded,omitempty"`   // attachment files sent
	Downloaded     int      `json:"downloaded,omitempty"` // attachment files fetched (DownloadAll)
	Pending        int      `json:"pending"`              // outbox rows left (rejected or still stale)
	Resync         string   `json:"resync,omitempty"`     // why a snapshot resync ran: first, full, gone, epoch
	Cursor         int64    `json:"cursor"`
	Notices        []string `json:"notices,omitempty"`

	deleted []*model.Attachment // attachments whose delete this sync settled
}

func (r *Report) notice(format string, args ...any) {
	r.Notices = append(r.Notices, fmt.Sprintf(format, args...))
}

func (e *Engine) now() model.Timestamp {
	if e.Now != nil {
		return e.Now()
	}
	return model.Now()
}

// retryAfterUpgrade sends the rejected changes again when the server's
// version is not the one this device last saw with rejected changes: a
// server updated since may accept them (a new item type, decision 0121).
// It asks the server's version only while rejected changes wait, so a
// normal sync makes no extra request. A change refused again stays
// rejected until the next version.
func (e *Engine) retryAfterUpgrade(ctx context.Context, r *Report) error {
	st, err := e.DB.OutboxStats(ctx)
	if err != nil || st.Rejected == 0 {
		return err
	}
	h, err := e.T.Health(ctx)
	if err != nil {
		return err
	}
	seen, err := e.DB.SyncState(ctx, store.StateServerVersion)
	if err != nil || seen == h.Version {
		return err
	}
	n, err := e.DB.RetryRejected(ctx)
	if err != nil {
		return err
	}
	if seen != "" {
		r.notice("the server was updated (%s): %d rejected change(s) sent again", h.Version, n)
	}
	return e.DB.SetSyncState(ctx, store.StateServerVersion, h.Version)
}

// maxPushRounds bounds the push loop: a round pushes at most one op per
// object, so an object with an in-flight op and a newer one needs two, and a
// stale result needs another (section 8: stop after 3 stale rounds).
const maxPushRounds = 5

// Sync runs one sync cycle (section 8): push ops whose result is unknown,
// pull (or resync from a snapshot), push the outbox. full forces a snapshot
// resync. Local data is never lost on failure: the outbox stays.
func (e *Engine) Sync(ctx context.Context, full bool) (*Report, error) {
	r := &Report{}
	err := e.sync(ctx, r, full)
	if err != nil {
		e.DB.SetSyncState(ctx, store.StateLastError, err.Error())
		e.DB.SetSyncState(ctx, store.StateLastErrorAt, e.now().String())
	} else {
		e.DB.SetSyncState(ctx, store.StateLastSync, e.now().String())
		e.DB.SetSyncState(ctx, store.StateLastError, "")
		e.DB.SetSyncState(ctx, store.StateLastErrorAt, "")
	}
	e.dropFiles(ctx, r, err == nil)
	if st, serr := e.DB.OutboxStats(ctx); serr == nil {
		r.Pending = st.Pending
	}
	return r, err
}

func (e *Engine) sync(ctx context.Context, r *Report, full bool) error {
	epoch, err := e.DB.SyncState(ctx, store.StateEpoch)
	if err != nil {
		return err
	}
	cursor, err := e.cursor(ctx)
	if err != nil {
		return err
	}

	// 1. Ops sent before whose result never arrived: learn it first, so an
	// applied op is not merged against itself.
	if epoch != "" && !full {
		inflight, err := e.hasInflight(ctx)
		if err != nil {
			return err
		}
		if inflight {
			h, err := e.T.Health(ctx)
			if err != nil {
				return err
			}
			if h.Epoch == epoch {
				if _, err := e.push(ctx, r, true); err != nil {
					return err
				}
			}
		}
	}

	// 2. Pull, or resync from a snapshot.
	if err := e.pullOrResync(ctx, r, epoch, cursor, full); err != nil {
		return err
	}

	// 3. Push. Changes rejected by an older server go again first, once
	// the server's version changed (decision 0121). Some rejections are
	// repaired by pulling again (a notebook deleted or created elsewhere
	// meanwhile): one more round trip.
	if err := e.retryAfterUpgrade(ctx, r); err != nil {
		return err
	}
	again, err := e.push(ctx, r, false)
	if err != nil {
		return err
	}
	if again {
		epoch, _ = e.DB.SyncState(ctx, store.StateEpoch)
		cursor, _ = e.cursor(ctx)
		if err := e.pullOrResync(ctx, r, epoch, cursor, false); err != nil {
			return err
		}
		if _, err := e.push(ctx, r, false); err != nil {
			return err
		}
	}
	r.Cursor, _ = e.cursor(ctx)
	if e.DownloadAll {
		return e.downloadMissing(ctx, r)
	}
	return nil
}

func (e *Engine) cursor(ctx context.Context) (int64, error) {
	v, err := e.DB.SyncState(ctx, store.StateCursor)
	if err != nil || v == "" {
		return 0, err
	}
	return strconv.ParseInt(v, 10, 64)
}

func (e *Engine) hasInflight(ctx context.Context) (bool, error) {
	ob, err := e.DB.Outbox(ctx)
	if err != nil {
		return false, err
	}
	for _, o := range ob {
		if o.Attempts > 0 && !o.Rejected {
			return true, nil
		}
	}
	return false, nil
}

func (e *Engine) pullOrResync(ctx context.Context, r *Report, epoch string, cursor int64, full bool) error {
	davSynced, err := e.DB.SyncState(ctx, store.StateDavSynced)
	if err != nil {
		return err
	}
	switch {
	case full:
		return e.resync(ctx, r, "full")
	case epoch == "":
		return e.resync(ctx, r, "first")
	case davSynced != "1":
		// Calendars and contacts were not synced before M4 (decision 0025).
		return e.resync(ctx, r, "dav")
	}
	changes, srvEpoch, next, err := e.fetch(ctx, cursor)
	switch {
	case errors.Is(err, ErrGone):
		return e.resync(ctx, r, "gone")
	case err != nil:
		return err
	case srvEpoch != epoch:
		// The server was restored from a backup (decision 0003).
		return e.resync(ctx, r, "epoch")
	}
	return e.DB.Update(ctx, func(tx *store.Tx) error {
		if err := tx.DeferForeignKeys(); err != nil {
			return err
		}
		for _, ch := range changes {
			if err := e.pulled(tx, r, ch); err != nil {
				return fmt.Errorf("apply %s %s: %w", ch.Entity, ch.ID, err)
			}
		}
		return tx.SetCursor(next) // same transaction as the changes (section 8, step 4)
	})
}

// fetch reads every page after since. All pages are applied in one
// transaction: an item can come before a later change to its notebook.
func (e *Engine) fetch(ctx context.Context, since int64) (changes []syncapi.Change, epoch string, cursor int64, err error) {
	cursor = since
	limit := cmp.Or(e.PageSize, syncapi.DefaultPullLimit)
	for {
		p, err := e.T.Pull(ctx, cursor, limit)
		if err != nil {
			return nil, "", 0, err
		}
		if epoch == "" {
			epoch = p.Epoch
		} else if p.Epoch != epoch {
			return nil, "", 0, errors.New("server epoch changed during a pull; sync again")
		}
		changes = append(changes, p.Changes...)
		cursor = max(cursor, p.Cursor)
		if !p.HasMore {
			return changes, epoch, cursor, nil
		}
	}
}

// pulled applies a change from a pull or snapshot. It counts as received
// unless this device already holds that revision (the echo of its own push)
// or the change is its own push whose answer was lost.
func (e *Engine) pulled(tx *store.Tx, r *Report, ch syncapi.Change) error {
	if !e.known(tx, ch) {
		r.Pulled++
	}
	return e.handle(tx, r, ch.Entity, ch.ID, ch.Op, ch.Rev, ch.Object, ch.OpID)
}

func (e *Engine) known(tx *store.Tx, ch syncapi.Change) bool {
	if ch.OpID != "" {
		if o, err := tx.OutboxEntry(ch.OpID); err == nil && o.EntityID == ch.ID {
			return true
		}
	}
	var rev int64 = -1
	switch ch.Entity {
	case model.EntityItem:
		if it, err := tx.ItemAny(ch.ID); err == nil {
			rev = it.Rev
		}
	case model.EntityCollection:
		if c, err := tx.CollectionAny(ch.ID); err == nil {
			rev = c.Rev
		}
	case model.EntityDav:
		if o, err := tx.DavAny(ch.ID); err == nil {
			rev = o.Rev
		}
	case model.EntityAttachment:
		if a, err := tx.AttachmentAny(ch.ID); err == nil {
			rev = a.Rev
		}
	case model.EntityEntry:
		if en, err := tx.EntryAny(ch.ID); err == nil {
			rev = en.Rev
		}
	}
	return rev == ch.Rev
}

// handle applies one remote state: the object's latest state on the server,
// from a pull, a snapshot, or a stale/gone push result.
func (e *Engine) handle(tx *store.Tx, r *Report, entity model.Entity, id string, op model.Op, rev int64, obj json.RawMessage, opID string) error {
	switch entity {
	case model.EntityItem, model.EntityCollection, model.EntityDav, model.EntityAttachment, model.EntityEntry:
	default:
		return nil // not stored by this client version
	}
	if entity == model.EntityAttachment && op == model.OpDelete {
		if a, err := tx.AttachmentAny(id); err == nil {
			r.deleted = append(r.deleted, a)
		} else if !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	ob, err := tx.OutboxFor(entity, id)
	if err != nil {
		return err
	}
	if opID != "" {
		for i, o := range ob {
			if o.OpID != opID {
				continue
			}
			// Our own op, applied while its answer was lost: that state is
			// ours. Later local changes are now on top of it.
			for _, done := range ob[:i+1] {
				if err := tx.DropOutbox(done.OpID); err != nil {
					return err
				}
			}
			if i == len(ob)-1 {
				if len(obj) == 0 && op == model.OpPut {
					// A push result: our payload is the server's state.
					if err := tx.SetRev(entity, id, rev); err != nil {
						return err
					}
					return e.setBaseFrom(tx, entity, id, op, rev, nil, o.Payload)
				}
				return e.applyRemote(tx, r, entity, id, op, rev, obj)
			}
			if err := tx.RebaseOutbox(entity, id, o.Seq, rev); err != nil {
				return err
			}
			if err := tx.SetRev(entity, id, rev); err != nil {
				return err
			}
			return e.setBaseFrom(tx, entity, id, op, rev, obj, o.Payload)
		}
	}
	if len(ob) == 0 {
		return e.applyRemote(tx, r, entity, id, op, rev, obj)
	}
	r.Merged++
	localDeleted := ob[len(ob)-1].Op == model.OpDelete
	switch entity {
	case model.EntityItem:
		return e.reconcileItem(tx, r, id, op == model.OpDelete, rev, obj, localDeleted)
	case model.EntityDav:
		return e.reconcileDav(tx, r, id, op == model.OpDelete, rev, obj, localDeleted)
	case model.EntityAttachment:
		return e.reconcileAttachment(tx, id, op == model.OpDelete, rev, obj, localDeleted)
	case model.EntityEntry:
		return e.reconcileEntry(tx, id, op == model.OpDelete, rev, obj)
	}
	return e.reconcileCollection(tx, r, id, op == model.OpDelete, rev, obj, localDeleted)
}

// setBaseFrom records the base after our own op was applied: the remote
// object when the change carries it, else our payload with the new rev.
func (e *Engine) setBaseFrom(tx *store.Tx, entity model.Entity, id string, op model.Op, rev int64, obj json.RawMessage, payload string) error {
	src := []byte(obj)
	if len(src) == 0 {
		src = []byte(payload)
	}
	switch entity {
	case model.EntityItem:
		var it model.Item
		if err := json.Unmarshal(src, &it); err != nil {
			return err
		}
		it.Rev, it.Deleted = rev, op == model.OpDelete
		return tx.SetBase(entity, id, rev, &it)
	case model.EntityDav:
		var o model.DavObject
		if err := json.Unmarshal(src, &o); err != nil {
			return err
		}
		o.Rev, o.Deleted = rev, op == model.OpDelete
		return tx.SetBase(entity, id, rev, &o)
	case model.EntityAttachment:
		var a model.Attachment
		if err := json.Unmarshal(src, &a); err != nil {
			return err
		}
		a.Rev, a.Deleted = rev, op == model.OpDelete
		return tx.SetBase(entity, id, rev, &a)
	case model.EntityEntry:
		if op == model.OpDelete {
			return tx.ApplyDelete(entity, id, rev)
		}
		var s model.EntryState // the payload, or the server's whole entry
		if err := json.Unmarshal(src, &s); err != nil {
			return err
		}
		return tx.SetBase(entity, id, rev, s)
	default:
		var c model.Collection
		if err := json.Unmarshal(src, &c); err != nil {
			return err
		}
		c.Rev, c.Deleted = rev, op == model.OpDelete
		return tx.SetBase(entity, id, rev, &c)
	}
}

// applyRemote writes a remote state when there is nothing local to merge.
func (e *Engine) applyRemote(tx *store.Tx, r *Report, entity model.Entity, id string, op model.Op, rev int64, obj json.RawMessage) error {
	if op == model.OpDelete {
		if entity == model.EntityCollection {
			// A notebook deleted elsewhere while this device put items in
			// it: the edits win (section 9), so the notebook stays.
			n, err := tx.LiveItemsIn(id)
			if err != nil {
				return err
			}
			nd, err := tx.LiveDavIn(id)
			if err != nil {
				return err
			}
			if n+nd > 0 {
				c, err := tx.CollectionAny(id)
				if err != nil {
					return fmt.Errorf("keep notebook %s: %w", id, err)
				}
				return e.keepCollection(tx, r, c, rev)
			}
		}
		return tx.ApplyDelete(entity, id, rev)
	}
	switch entity {
	case model.EntityItem:
		var it model.Item
		if err := json.Unmarshal(obj, &it); err != nil {
			return err
		}
		if err := e.undeleteForRemote(tx, r, it.CollectionID); err != nil {
			return err
		}
		return tx.ApplyItem(&it)
	case model.EntityDav:
		var o model.DavObject
		if err := json.Unmarshal(obj, &o); err != nil {
			return err
		}
		if err := e.undeleteForRemote(tx, r, o.CollectionID); err != nil {
			return err
		}
		return tx.ApplyDav(&o)
	case model.EntityAttachment:
		var a model.Attachment
		if err := json.Unmarshal(obj, &a); err != nil {
			return err
		}
		return tx.ApplyAttachment(&a)
	case model.EntityEntry:
		var en model.Entry
		if err := json.Unmarshal(obj, &en); err != nil {
			return err
		}
		return tx.ApplyEntry(&en)
	default:
		var c model.Collection
		if err := json.Unmarshal(obj, &c); err != nil {
			return err
		}
		return tx.ApplyCollection(&c)
	}
}

// keepCollection re-creates a collection the server deleted, on top of its
// tombstone, because local items still use it.
func (e *Engine) keepCollection(tx *store.Tx, r *Report, c *model.Collection, rev int64) error {
	tomb := *c
	tomb.Deleted, tomb.Rev = true, rev
	if err := tx.SetBase(model.EntityCollection, c.ID, rev, &tomb); err != nil {
		return err
	}
	if err := tx.DropOutboxFor(model.EntityCollection, c.ID); err != nil {
		return err
	}
	c.Deleted, c.Rev, c.Updated = false, rev, e.now()
	r.notice("%s %q was deleted on another device, but this device still has entries in it: kept it", kindName(c.Kind), c.Slug)
	return tx.PutCollection(c)
}

// undeleteForRemote handles an item arriving from the server in a notebook
// this device deleted but has not pushed yet: the other device's new
// content wins over the delete (section 9), so the local delete is dropped
// and the notebook restored to the server's version.
func (e *Engine) undeleteForRemote(tx *store.Tx, r *Report, id string) error {
	c, err := tx.CollectionAny(id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !c.Deleted) {
		return nil
	}
	if err != nil {
		return err
	}
	ob, err := tx.OutboxFor(model.EntityCollection, id)
	if err != nil || len(ob) == 0 {
		return err
	}
	if err := tx.DropOutboxFor(model.EntityCollection, id); err != nil {
		return err
	}
	if base, err := decodeBase[model.Collection](tx, model.EntityCollection, id); err == nil && base != nil {
		c = base
	}
	c.Deleted = false
	r.notice("%s %q was deleted here but has new entries from another device: kept it", kindName(c.Kind), c.Slug)
	return tx.ApplyCollection(c)
}

// ensureCollection makes sure a notebook an item is written into is live
// locally, restoring it (as a local change) if it was deleted remotely.
func (e *Engine) ensureCollection(tx *store.Tx, r *Report, id string) error {
	c, err := tx.CollectionAny(id)
	if err != nil {
		return fmt.Errorf("notebook %s: %w", id, err)
	}
	if !c.Deleted {
		return nil
	}
	return e.keepCollection(tx, r, c, c.Rev)
}

func decodeBase[T any](tx *store.Tx, entity model.Entity, id string) (*T, error) {
	_, snap, err := tx.Base(entity, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var v T
	if err := json.Unmarshal([]byte(snap), &v); err != nil {
		return nil, nil // an unreadable base only makes the merge more cautious
	}
	return &v, nil
}

// pushable selects the outbox rows to send this round: the oldest row of
// each object that is neither rejected nor skipped, notebooks first (items
// need their notebook on the server).
func pushable(ob []store.OutboxEntry, skip map[string]bool, inflightOnly bool) []store.OutboxEntry {
	seen := map[string]bool{}
	var out []store.OutboxEntry
	for _, o := range ob {
		key := string(o.Entity) + "/" + o.EntityID
		if seen[key] {
			continue
		}
		seen[key] = true
		if o.Rejected || skip[o.OpID] || (inflightOnly && o.Attempts == 0) {
			continue
		}
		out = append(out, o)
	}
	slices.SortStableFunc(out, func(a, b store.OutboxEntry) int {
		ra, rb := 1, 1
		if a.Entity == model.EntityCollection {
			ra = 0
		}
		if b.Entity == model.EntityCollection {
			rb = 0
		}
		return cmp.Compare(ra, rb)
	})
	return out
}

// push sends the outbox. It reports whether a rejection asks for another
// pull before the remaining rows can go.
func (e *Engine) push(ctx context.Context, r *Report, inflightOnly bool) (again bool, err error) {
	skip := map[string]bool{}
	for round := 0; round < maxPushRounds; round++ {
		ob, err := e.DB.Outbox(ctx)
		if err != nil {
			return again, err
		}
		todo := pushable(ob, skip, inflightOnly)
		if len(todo) == 0 {
			return again, nil
		}
		// Attachment bytes go up before the rows that name them.
		if todo, err = e.uploadFor(ctx, r, todo, skip); err != nil {
			return again, err
		}
		for len(todo) > 0 {
			batch := todo[:min(len(todo), syncapi.MaxPushOps)]
			todo = todo[len(batch):]
			ops := make([]syncapi.PushOp, len(batch))
			ids := make([]string, len(batch))
			for i, o := range batch {
				ops[i] = syncapi.PushOp{OpID: o.OpID, Entity: o.Entity, ID: o.EntityID, Op: o.Op,
					BaseRev: o.BaseRev, Object: json.RawMessage(o.Payload)}
				ids[i] = o.OpID
			}
			if err := e.DB.MarkAttempt(ctx, ids); err != nil {
				return again, err
			}
			resp, err := e.T.Push(ctx, ops)
			if err != nil {
				e.DB.SetOutboxError(ctx, ids, err.Error())
				return again, err
			}
			err = e.DB.Update(ctx, func(tx *store.Tx) error {
				if err := tx.DeferForeignKeys(); err != nil {
					return err
				}
				for i, res := range resp.Results {
					a, err := e.result(tx, r, batch[i], res, skip)
					if err != nil {
						return fmt.Errorf("push result for %s %s: %w", batch[i].Entity, batch[i].EntityID, err)
					}
					again = again || a
				}
				return nil
			})
			if err != nil {
				return again, err
			}
		}
		if inflightOnly {
			return again, nil
		}
	}
	return again, nil
}

// result handles the server's answer to one pushed row.
func (e *Engine) result(tx *store.Tx, r *Report, o store.OutboxEntry, res syncapi.PushResult, skip map[string]bool) (again bool, err error) {
	if res.OpID != o.OpID {
		return false, fmt.Errorf("server answered op %s for op %s", res.OpID, o.OpID)
	}
	if _, err := tx.OutboxEntry(o.OpID); errors.Is(err, store.ErrNotFound) {
		return false, nil // already settled (by a pull in this cycle)
	} else if err != nil {
		return false, err
	}
	switch res.Status {
	case syncapi.Applied:
		r.Pushed++
		return false, e.handle(tx, r, o.Entity, o.EntityID, o.Op, res.Rev, nil, o.OpID)
	case syncapi.Stale:
		if o.Entity == model.EntityItem || o.Entity == model.EntityDav {
			// The server's version may be in a collection created elsewhere
			// since our last pull: then merge after the next pull, which
			// brings both.
			var cur struct {
				CollectionID string `json:"collection_id"`
			}
			if err := json.Unmarshal(res.Object, &cur); err != nil {
				return false, err
			}
			if _, err := tx.CollectionAny(cur.CollectionID); errors.Is(err, store.ErrNotFound) {
				skip[o.OpID] = true
				return true, nil
			} else if err != nil {
				return false, err
			}
		}
		return false, e.handle(tx, r, o.Entity, o.EntityID, model.OpPut, res.Rev, res.Object, "")
	case syncapi.Gone:
		return false, e.handle(tx, r, o.Entity, o.EntityID, model.OpDelete, res.Rev, nil, "")
	case syncapi.Rejected:
		return e.rejected(tx, r, o, res, skip)
	}
	return false, fmt.Errorf("unknown push status %q", res.Status)
}

func (e *Engine) rejected(tx *store.Tx, r *Report, o store.OutboxEntry, res syncapi.PushResult, skip map[string]bool) (again bool, err error) {
	msg := res.Code + ": " + res.Error
	switch res.Code {
	case syncapi.CodeCollection:
		// The notebook was deleted on the server after our last pull. The
		// next pull brings its tombstone, and the item keeps it alive.
		skip[o.OpID] = true
		return true, nil
	case syncapi.CodeNotEmpty:
		// Another device put items in the notebook we deleted: the edits
		// win, the delete is dropped, and the next pull brings the items.
		if err := tx.DropOutbox(o.OpID); err != nil {
			return false, err
		}
		base, err := decodeBase[model.Collection](tx, model.EntityCollection, o.EntityID)
		if err != nil || base == nil {
			return false, err
		}
		base.Deleted = false
		r.notice("%s %q has entries on another device, so it was not deleted", kindName(base.Kind), base.Slug)
		return true, tx.ApplyCollection(base)
	case syncapi.CodeBlob:
		// The server lost the bytes after our upload (or never kept them):
		// upload again in the next round.
		skip[o.OpID] = true
		return true, nil
	case syncapi.CodeSlugTaken:
		c, err := tx.CollectionAny(o.EntityID)
		if err != nil {
			return false, err
		}
		if c.Rev == 0 && c.Deleted {
			// Created and deleted here before the server ever had it: there
			// is nothing left to merge, and the slug stays taken.
			return false, tx.DropUnsyncedCollection(c.ID)
		}
		if c.Rev == 0 {
			// Created here and elsewhere with the same slug: the next pull
			// merges this one into the server's (decision 0015).
			skip[o.OpID] = true
			return true, nil
		}
		// Renamed here to a slug another notebook took meanwhile.
		if err := tx.DropOutbox(o.OpID); err != nil {
			return false, err
		}
		old := c.Slug
		for n := 2; ; n++ {
			c.Slug = fmt.Sprintf("%s-%d", old, n)
			if _, err := tx.CollectionBySlug(c.Kind, c.Slug); errors.Is(err, store.ErrNotFound) {
				break
			}
		}
		r.notice("%s slug %q is taken on the server; renamed this one to %q", kindName(c.Kind), old, c.Slug)
		return false, tx.PutCollection(c)
	}
	r.Rejected++
	r.notice("the server rejected %s %s: %s", o.Entity, o.EntityID, msg)
	return false, tx.RejectOutbox(o.OpID, msg)
}

// SyncTimeout is the deadline of the automatic sync after a CLI write
// command (section 8, "When clients sync").
const SyncTimeout = 2 * time.Second

// kindName names a collection kind in notices.
func kindName(k model.CollectionKind) string {
	if k == model.KindAddressbook {
		return "address book"
	}
	return string(k)
}
