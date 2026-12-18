package sync

import (
	"encoding/json"
	"errors"

	"life/core/merge"
	"life/core/model"
	"life/core/store"
)

// reconcileEntry merges a feed entry's remote state with a pending local
// change of its read or starred state (decision 0116). The server owns the
// rest of the entry, so its content is always taken. A deleted entry is
// dropped with the local change: there is nothing left to mark.
func (e *Engine) reconcileEntry(tx *store.Tx, id string, remoteDeleted bool, rev int64, obj json.RawMessage) error {
	if remoteDeleted {
		return tx.ApplyDelete(model.EntityEntry, id, rev)
	}
	var remote model.Entry
	if err := json.Unmarshal(obj, &remote); err != nil {
		return err
	}
	local, err := tx.EntryAny(id)
	if errors.Is(err, store.ErrNotFound) {
		if err := tx.DropOutboxFor(model.EntityEntry, id); err != nil {
			return err
		}
		return tx.ApplyEntry(&remote)
	}
	if err != nil {
		return err
	}
	base, err := decodeBase[model.EntryState](tx, model.EntityEntry, id)
	if err != nil {
		return err
	}
	merged := merge.EntryState(base, local.State(), remote.State())
	if err := tx.DropOutboxFor(model.EntityEntry, id); err != nil {
		return err
	}
	if err := tx.ApplyEntry(&remote); err != nil {
		return err
	}
	if merged.Read == remote.Read && merged.Starred == remote.Starred {
		return nil
	}
	return tx.SetEntryState(merged) // a new local change on top of the server's rev
}
