package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

// Keys of the client sync_state table (section 6).
const (
	StateServerURL   = "server_url"
	StateDeviceID    = "device_id"
	StateDeviceName  = "device_name"
	StateCursor      = "cursor"
	StateEpoch       = "server_epoch"
	StateSchema      = "schema_version"
	StateLastSync    = "last_sync_at"
	StateLastError   = "last_error"
	StateLastErrorAt = "last_error_at"
	// StateDavSynced is "1" once a snapshot brought calendars and contacts:
	// a client from before M4 resyncs once to receive them (decision 0025).
	StateDavSynced = "dav_synced"
	// StateServerVersion is the server's version when this device last had
	// rejected changes: a newer server may accept them (decision 0121).
	StateServerVersion = "server_version"
	// StateFilesSwept is when this device last removed the attachment files
	// nothing needs (decision 0144).
	StateFilesSwept = "files_swept_at"
)

// SyncState returns a sync_state value ("" when unset).
func (db *DB) SyncState(ctx context.Context, key string) (string, error) {
	return syncState(ctx, db, key)
}

// SyncState returns a sync_state value inside the transaction.
func (t *Tx) SyncState(key string) (string, error) { return syncState(t.ctx, t.q(), key) }

func syncState(ctx context.Context, q querier, key string) (string, error) {
	var v string
	err := q.QueryRowContext(ctx, `SELECT value FROM sync_state WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetSyncState sets a sync_state value; "" deletes it.
func (db *DB) SetSyncState(ctx context.Context, key, value string) error {
	return setSyncState(ctx, db, key, value)
}

// SetSyncState sets a sync_state value inside the transaction; "" deletes it.
func (t *Tx) SetSyncState(key, value string) error { return setSyncState(t.ctx, t.q(), key, value) }

func setSyncState(ctx context.Context, q querier, key, value string) error {
	if value == "" {
		_, err := q.ExecContext(ctx, `DELETE FROM sync_state WHERE key = ?`, key)
		return err
	}
	_, err := q.ExecContext(ctx, `INSERT INTO sync_state(key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// Cursor returns the last server rev this client has applied (0 = none).
func (t *Tx) Cursor() (int64, error) {
	v, err := t.SyncState(StateCursor)
	if err != nil || v == "" {
		return 0, err
	}
	return strconv.ParseInt(v, 10, 64)
}

// SetCursor saves the cursor. Call it in the transaction that applies the
// changes it covers (section 8, step 4).
func (t *Tx) SetCursor(rev int64) error {
	return t.SetSyncState(StateCursor, strconv.FormatInt(rev, 10))
}
