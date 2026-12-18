package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"life/core/model"
)

// This file holds the server-only parts of the store: idempotency records,
// devices, pairing codes, pull pages, snapshots and tombstone purging.

// ErrGone: the cursor is older than the oldest purged tombstone, so changes
// were lost to the client; it needs a snapshot resync (HTTP 410).
var ErrGone = errors.New("cursor older than tombstone retention")

// ErrDavAdmin: a DAV app password cannot be an admin (decision 0070).
var ErrDavAdmin = errors.New("only paired app devices can be admins, not DAV app passwords")

func (t *Tx) mustBeServer(what string) error {
	if t.role != RoleServer {
		return fmt.Errorf("store: %s is server-only", what)
	}
	return nil
}

func (db *DB) mustBeServer(what string) error {
	if db.role != RoleServer {
		return fmt.Errorf("store: %s is server-only", what)
	}
	return nil
}

// AppliedOp returns the stored result of an op ID already handled for a
// device, so a replayed push is answered without applying it again.
func (t *Tx) AppliedOp(opID, deviceID string) (result string, ok bool, err error) {
	if err := t.mustBeServer("AppliedOp"); err != nil {
		return "", false, err
	}
	err = t.tx.QueryRowContext(t.ctx, `SELECT result FROM applied_ops WHERE op_id = ? AND device_id = ?`, opID, deviceID).Scan(&result)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return result, err == nil, err
}

// RecordOp stores the result of an op, in the transaction that applied it.
func (t *Tx) RecordOp(opID, deviceID, result string) error {
	if err := t.mustBeServer("RecordOp"); err != nil {
		return err
	}
	return t.exec(`INSERT INTO applied_ops(op_id, device_id, result, at) VALUES (?, ?, ?, ?)`, opID, deviceID, result, model.Now())
}

// Device is a paired client.
type Device struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Scope      string           `json:"scope"`
	Created    model.Timestamp  `json:"created"`
	LastSeen   *model.Timestamp `json:"last_seen,omitempty"`
	LastCursor int64            `json:"last_cursor"`
	Revoked    bool             `json:"revoked"`
	Admin      bool             `json:"admin"` // may use /api/v1/admin (decision 0070)
}

// CreateDevice registers a device with the hash of its token.
func (t *Tx) CreateDevice(name, tokenHash, scope string) (*Device, error) {
	if err := t.mustBeServer("CreateDevice"); err != nil {
		return nil, err
	}
	d := &Device{ID: model.NewID(), Name: name, Scope: scope, Created: model.Now()}
	err := t.exec(`INSERT INTO devices(id, name, token_hash, scope, created) VALUES (?, ?, ?, ?, ?)`,
		d.ID, name, tokenHash, scope, d.Created)
	return d, err
}

const deviceCols = `id, name, scope, created, last_seen, coalesce(last_cursor, 0), revoked, admin`

func scanDevice(row interface{ Scan(...any) error }) (*Device, error) {
	var d Device
	var seen sql.NullString
	if err := row.Scan(&d.ID, &d.Name, &d.Scope, &d.Created, &seen, &d.LastCursor, &d.Revoked, &d.Admin); err != nil {
		return nil, err
	}
	if seen.Valid {
		var ts model.Timestamp
		if err := ts.Scan(seen.String); err != nil {
			return nil, err
		}
		d.LastSeen = &ts
	}
	return &d, nil
}

// DeviceByToken returns the live (not revoked) device with that token hash
// and scope, or ErrNotFound.
func (db *DB) DeviceByToken(ctx context.Context, tokenHash, scope string) (*Device, error) {
	if err := db.mustBeServer("DeviceByToken"); err != nil {
		return nil, err
	}
	d, err := scanDevice(db.QueryRowContext(ctx, `SELECT `+deviceCols+` FROM devices
		WHERE token_hash = ? AND scope = ? AND revoked = 0`, tokenHash, scope))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return d, err
}

// Devices lists all devices, oldest first.
func (db *DB) Devices(ctx context.Context) ([]*Device, error) {
	if err := db.mustBeServer("Devices"); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT `+deviceCols+` FROM devices ORDER BY created, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Device{}
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// RevokeDevice revokes a device by ID or unique ID prefix; its token stops
// working at once.
func (db *DB) RevokeDevice(ctx context.Context, ref string) (*Device, error) {
	return db.changeDevice(ctx, "RevokeDevice", ref, func(tx *sql.Tx, d *Device) error {
		d.Revoked = true
		_, err := tx.ExecContext(ctx, `UPDATE devices SET revoked = 1 WHERE id = ?`, d.ID)
		return err
	})
}

// SetDeviceAdmin makes a device an admin or takes that away (decision 0070),
// by ID or unique ID prefix. Only app devices can be admins.
func (db *DB) SetDeviceAdmin(ctx context.Context, ref string, admin bool) (*Device, error) {
	return db.changeDevice(ctx, "SetDeviceAdmin", ref, func(tx *sql.Tx, d *Device) error {
		if admin && d.Scope != "app" {
			return fmt.Errorf("device %s: %w", d.ID, ErrDavAdmin)
		}
		d.Admin = admin
		_, err := tx.ExecContext(ctx, `UPDATE devices SET admin = ? WHERE id = ?`, admin, d.ID)
		return err
	})
}

// changeDevice finds one device by ID or unique ID prefix and changes it in
// one transaction.
func (db *DB) changeDevice(ctx context.Context, what, ref string, change func(*sql.Tx, *Device) error) (*Device, error) {
	if err := db.mustBeServer(what); err != nil {
		return nil, err
	}
	var d *Device
	err := db.WithTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT `+deviceCols+` FROM devices WHERE id = ? OR substr(id, 1, ?) = ?`,
			ref, len(ref), ref)
		if err != nil {
			return err
		}
		var found []*Device
		for rows.Next() {
			x, err := scanDevice(rows)
			if err != nil {
				rows.Close()
				return err
			}
			found = append(found, x)
		}
		rows.Close()
		switch {
		case len(found) == 0:
			return fmt.Errorf("device %q: %w", ref, ErrNotFound)
		case len(found) > 1:
			return fmt.Errorf("device %q matches %d devices; give more of the ID", ref, len(found))
		}
		d = found[0]
		return change(tx, d)
	})
	return d, err
}

// TouchDevice records that a device was seen and, when cursor >= 0, the
// cursor it pulled up to.
func (db *DB) TouchDevice(ctx context.Context, id string, cursor int64) error {
	if err := db.mustBeServer("TouchDevice"); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `UPDATE devices SET last_seen = ?,
		last_cursor = CASE WHEN ? >= 0 THEN ? ELSE last_cursor END WHERE id = ?`, model.Now(), cursor, cursor, id)
	return err
}

// AddPairingCode stores the hash of a one-time pairing code.
func (db *DB) AddPairingCode(ctx context.Context, codeHash string, ttl time.Duration) error {
	return db.addPairingCode(ctx, codeHash, ttl, false)
}

// AddAdminPairingCode stores a pairing code whose device becomes an admin.
func (db *DB) AddAdminPairingCode(ctx context.Context, codeHash string, ttl time.Duration) error {
	return db.addPairingCode(ctx, codeHash, ttl, true)
}

func (db *DB) addPairingCode(ctx context.Context, codeHash string, ttl time.Duration, admin bool) error {
	if err := db.mustBeServer("AddPairingCode"); err != nil {
		return err
	}
	now := model.Now()
	_, err := db.ExecContext(ctx, `INSERT INTO pairing_codes(code_hash, created, expires, admin) VALUES (?, ?, ?, ?)`,
		codeHash, now, model.Timestamp{Time: now.Add(ttl)}, admin)
	return err
}

// UsePairingCode consumes a pairing code: it reports whether the code existed
// and had not expired, and deletes it (and every expired code) either way.
func (t *Tx) UsePairingCode(codeHash string) (bool, error) {
	ok, _, err := t.UsePairing(codeHash)
	return ok, err
}

// UsePairing is UsePairingCode that also reports whether the code pairs an
// admin device.
func (t *Tx) UsePairing(codeHash string) (ok, admin bool, err error) {
	if err := t.mustBeServer("UsePairingCode"); err != nil {
		return false, false, err
	}
	now := model.Now()
	err = t.tx.QueryRowContext(t.ctx, `DELETE FROM pairing_codes WHERE code_hash = ? AND expires > ? RETURNING admin`,
		codeHash, now).Scan(&admin)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		ok, err = false, nil
	case err == nil:
		ok = true
	default:
		return false, false, err
	}
	if err := t.exec(`DELETE FROM pairing_codes WHERE expires <= ?`, now); err != nil {
		return false, false, err
	}
	return ok, ok && admin, nil
}

// SetAdmin marks a device created in this transaction as an admin.
func (t *Tx) SetAdmin(deviceID string) error {
	if err := t.mustBeServer("SetAdmin"); err != nil {
		return err
	}
	return t.exec(`UPDATE devices SET admin = 1 WHERE id = ?`, deviceID)
}

// CopyDevicesFrom replaces the devices and pairing codes with those of
// the server database at path (decision 0073): after a restore the running
// server's devices keep working, and a device revoked after the backup was
// made stays revoked.
func (db *DB) CopyDevicesFrom(ctx context.Context, path string) error {
	if err := db.mustBeServer("CopyDevicesFrom"); err != nil {
		return err
	}
	c, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err := c.ExecContext(ctx, `ATTACH DATABASE ? AS old`, path); err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer c.ExecContext(context.Background(), `DETACH DATABASE old`)
	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	const devCols = `id, name, token_hash, scope, created, last_seen, last_cursor, revoked, admin`
	for _, q := range []string{
		`DELETE FROM main.devices`,
		`INSERT INTO main.devices(` + devCols + `) SELECT ` + devCols + ` FROM old.devices`,
		`DELETE FROM main.pairing_codes`,
		`INSERT INTO main.pairing_codes(code_hash, created, expires, admin) SELECT code_hash, created, expires, admin FROM old.pairing_codes`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Meta returns a value of server_meta, "" when the key is not set.
func (db *DB) Meta(ctx context.Context, key string) (string, error) {
	if err := db.mustBeServer("Meta"); err != nil {
		return "", err
	}
	var v string
	err := db.QueryRowContext(ctx, `SELECT value FROM server_meta WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// MetaPrefix returns the server_meta values whose keys start with prefix.
func (db *DB) MetaPrefix(ctx context.Context, prefix string) (map[string]string, error) {
	if err := db.mustBeServer("MetaPrefix"); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT key, value FROM server_meta WHERE substr(key, 1, ?) = ?`, len(prefix), prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SetMeta sets values of server_meta in one transaction; an empty value
// removes the key. The keys epoch and purge_horizon are the store's own and
// are refused.
func (db *DB) SetMeta(ctx context.Context, kv map[string]string) error {
	if err := db.mustBeServer("SetMeta"); err != nil {
		return err
	}
	return db.WithTx(ctx, func(tx *sql.Tx) error {
		for k, v := range kv {
			if k == "epoch" || k == "purge_horizon" {
				return fmt.Errorf("store: server_meta key %q is not settable", k)
			}
			var err error
			if v == "" {
				_, err = tx.ExecContext(ctx, `DELETE FROM server_meta WHERE key = ?`, k)
			} else {
				_, err = tx.ExecContext(ctx, `INSERT INTO server_meta(key, value) VALUES (?, ?)
					ON CONFLICT(key) DO UPDATE SET value = excluded.value`, k, v)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// Object is the latest state of one object, as pull and snapshot return it.
type Object struct {
	Rev     int64
	Entity  model.Entity
	ID      string
	Deleted bool
	OpID    string // op ID of the change that produced this state
	Value   any    // *model.Item, *model.Collection, *model.DavObject or *model.Attachment
}

// MarshalValue returns the object's JSON.
func (o Object) MarshalValue() (json.RawMessage, error) { return json.Marshal(o.Value) }

// MaxRev returns the newest rev in the change log.
func (db *DB) MaxRev(ctx context.Context) (int64, error) {
	return maxRev(ctx, db)
}

func maxRev(ctx context.Context, q querier) (int64, error) {
	var r int64
	err := q.QueryRowContext(ctx, `SELECT coalesce(max(rev), 0) FROM changes`).Scan(&r)
	return r, err
}

// PurgeHorizon returns the highest rev of a purged tombstone (0 = none).
func (db *DB) PurgeHorizon(ctx context.Context) (int64, error) {
	return purgeHorizon(ctx, db)
}

func purgeHorizon(ctx context.Context, q querier) (int64, error) {
	var v string
	err := q.QueryRowContext(ctx, `SELECT value FROM server_meta WHERE key = 'purge_horizon'`).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(v, 10, 64)
}

// Changes returns the objects changed after since, each once at its latest
// rev, ordered by rev: at most limit of them, and whether more follow. A
// cursor below the purge horizon is ErrGone. Pull reads the objects rather
// than scanning the change log (decision 0013).
func (db *DB) Changes(ctx context.Context, since int64, limit int) (objs []Object, hasMore bool, err error) {
	if err := db.mustBeServer("Changes"); err != nil {
		return nil, false, err
	}
	err = db.readTx(ctx, func(tx *sql.Tx) error {
		h, err := purgeHorizon(ctx, tx)
		if err != nil {
			return err
		}
		if since < h {
			return ErrGone
		}
		rows, err := tx.QueryContext(ctx, `SELECT 'collection', id, rev FROM collections WHERE rev > ?1
			UNION ALL SELECT 'item', id, rev FROM items WHERE rev > ?1
			UNION ALL SELECT 'dav', id, rev FROM dav_objects WHERE rev > ?1
			UNION ALL SELECT 'attachment', id, rev FROM attachments WHERE rev > ?1
			UNION ALL SELECT 'entry', id, rev FROM feed_entries WHERE rev > ?1 ORDER BY 3 LIMIT ?2`, since, limit+1)
		if err != nil {
			return err
		}
		type key struct {
			entity model.Entity
			id     string
		}
		var keys []key
		for rows.Next() {
			var k key
			var rev int64
			if err := rows.Scan(&k.entity, &k.id, &rev); err != nil {
				rows.Close()
				return err
			}
			keys = append(keys, k)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(keys) > limit {
			keys, hasMore = keys[:limit], true
		}
		for _, k := range keys {
			o, err := loadObject(ctx, tx, k.entity, k.id)
			if err != nil {
				return err
			}
			objs = append(objs, o)
		}
		return nil
	})
	return objs, hasMore, err
}

func loadObject(ctx context.Context, tx *sql.Tx, entity model.Entity, id string) (Object, error) {
	o := Object{Entity: entity, ID: id}
	switch entity {
	case model.EntityItem:
		it, err := getItemAny(ctx, tx, id)
		if err != nil {
			return o, err
		}
		o.Rev, o.Deleted, o.Value = it.Rev, it.Deleted, it
	case model.EntityCollection:
		c, err := getCollection(ctx, tx, `id = ?`, id)
		if err != nil {
			return o, err
		}
		o.Rev, o.Deleted, o.Value = c.Rev, c.Deleted, c
	case model.EntityDav:
		d, err := getDav(ctx, tx, `id = ?`, id)
		if err != nil {
			return o, err
		}
		o.Rev, o.Deleted, o.Value = d.Rev, d.Deleted, d
	case model.EntityAttachment:
		a, err := getAttachment(ctx, tx, `id = ?`, id)
		if err != nil {
			return o, err
		}
		o.Rev, o.Deleted, o.Value = a.Rev, a.Deleted, a
	case model.EntityEntry:
		e, err := getEntry(ctx, tx, `id = ?`, id)
		if err != nil {
			return o, err
		}
		o.Rev, o.Deleted, o.Value = e.Rev, e.Deleted, e
	default:
		return o, fmt.Errorf("store: unsupported entity %q", entity)
	}
	var opID sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT op_id FROM changes WHERE rev = ?`, o.Rev).Scan(&opID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return o, err
	}
	o.OpID = opID.String
	return o, nil
}

// Snapshot calls fn for every object, tombstones included: collections
// first, then items, then attachments, then DAV objects, then the live feed
// entries. It reads one
// consistent state and returns the cursor that state corresponds to.
func (db *DB) Snapshot(ctx context.Context, fn func(Object) error) (cursor int64, err error) {
	if err := db.mustBeServer("Snapshot"); err != nil {
		return 0, err
	}
	err = db.readTx(ctx, func(tx *sql.Tx) error {
		if cursor, err = maxRev(ctx, tx); err != nil {
			return err
		}
		for _, q := range []struct {
			entity model.Entity
			query  string
		}{
			{model.EntityCollection, `SELECT id FROM collections ORDER BY rev`},
			{model.EntityItem, `SELECT id FROM items ORDER BY rev`},
			{model.EntityAttachment, `SELECT id FROM attachments ORDER BY rev`},
			{model.EntityDav, `SELECT id FROM dav_objects ORDER BY rev`},
			// Live entries only: clients keep no entry tombstones (decision 0116).
			{model.EntityEntry, `SELECT id FROM feed_entries WHERE deleted = 0 ORDER BY rev`},
		} {
			rows, err := tx.QueryContext(ctx, q.query)
			if err != nil {
				return err
			}
			var ids []string
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, id)
			}
			rows.Close()
			for _, id := range ids {
				o, err := loadObject(ctx, tx, q.entity, id)
				if err != nil {
					return err
				}
				if err := fn(o); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return cursor, err
}

// readTx runs fn in a read-only transaction: one consistent snapshot of the
// database (WAL), without taking the write lock.
func (db *DB) readTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return fn(tx)
}

// PurgeStats reports what Purge removed.
type PurgeStats struct {
	Items, DavObjects, Attachments, Collections, Entries, Ops int
	Horizon                                                   int64
}

// Purge deletes tombstones whose delete reached the server before cutoff,
// and idempotency records older than cutoff. It raises the purge horizon to
// the newest purged rev, so clients with an older cursor resync (section 6).
func (db *DB) Purge(ctx context.Context, cutoff time.Time) (PurgeStats, error) {
	var s PurgeStats
	if err := db.mustBeServer("Purge"); err != nil {
		return s, err
	}
	at := model.Timestamp{Time: cutoff.UTC()}
	err := db.WithTx(ctx, func(tx *sql.Tx) error {
		old := `SELECT rev FROM changes WHERE op = 'delete' AND at < ?`
		var h sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT max(rev) FROM (
			SELECT rev FROM items WHERE deleted = 1 AND rev IN (`+old+`)
			UNION ALL SELECT rev FROM dav_objects WHERE deleted = 1 AND rev IN (`+old+`)
			UNION ALL SELECT rev FROM attachments WHERE deleted = 1 AND rev IN (`+old+`)
			UNION ALL SELECT rev FROM feed_entries WHERE deleted = 1 AND rev IN (`+old+`)
			UNION ALL SELECT rev FROM collections WHERE deleted = 1 AND rev IN (`+old+`)
				AND id NOT IN (SELECT collection_id FROM items WHERE deleted = 0 OR rev NOT IN (`+old+`))
				AND id NOT IN (SELECT collection_id FROM dav_objects WHERE deleted = 0 OR rev NOT IN (`+old+`)))`,
			at, at, at, at, at, at, at, at).Scan(&h); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM items WHERE deleted = 1 AND rev IN (`+old+`)`, at)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		s.Items = int(n)
		res, err = tx.ExecContext(ctx, `DELETE FROM dav_objects WHERE deleted = 1 AND rev IN (`+old+`)`, at)
		if err != nil {
			return err
		}
		n, _ = res.RowsAffected()
		s.DavObjects = int(n)
		res, err = tx.ExecContext(ctx, `DELETE FROM attachments WHERE deleted = 1 AND rev IN (`+old+`)`, at)
		if err != nil {
			return err
		}
		n, _ = res.RowsAffected()
		s.Attachments = int(n)
		res, err = tx.ExecContext(ctx, `DELETE FROM feed_entries WHERE deleted = 1 AND rev IN (`+old+`)`, at)
		if err != nil {
			return err
		}
		n, _ = res.RowsAffected()
		s.Entries = int(n)
		res, err = tx.ExecContext(ctx, `DELETE FROM collections WHERE deleted = 1 AND rev IN (`+old+`)
			AND id NOT IN (SELECT collection_id FROM items) AND id NOT IN (SELECT collection_id FROM dav_objects)`, at)
		if err != nil {
			return err
		}
		n, _ = res.RowsAffected()
		s.Collections = int(n)
		res, err = tx.ExecContext(ctx, `DELETE FROM applied_ops WHERE at < ?`, at)
		if err != nil {
			return err
		}
		n, _ = res.RowsAffected()
		s.Ops = int(n)
		cur, err := purgeHorizon(ctx, tx)
		if err != nil {
			return err
		}
		s.Horizon = cur
		if h.Valid && h.Int64 > cur {
			s.Horizon = h.Int64
			_, err = tx.ExecContext(ctx, `INSERT INTO server_meta(key, value) VALUES ('purge_horizon', ?)
				ON CONFLICT(key) DO UPDATE SET value = excluded.value`, strconv.FormatInt(h.Int64, 10))
		}
		return err
	})
	return s, err
}
