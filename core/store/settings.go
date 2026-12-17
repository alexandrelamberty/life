package store

import (
	"context"
	"database/sql"
	"errors"

	"life/core/model"
)

// Settings are device settings kept in a client database (migration 0005,
// decision 0033), such as the default collections. They are not synced and
// write no outbox row: each device has its own.

// Setting returns a setting, or "" when it is not set.
func (db *DB) Setting(ctx context.Context, key string) (string, error) {
	if db.role != RoleClient {
		return "", errors.New("store: settings are client-only")
	}
	return setting(ctx, db, key)
}

// Setting returns a setting inside the transaction, or "".
func (t *Tx) Setting(key string) (string, error) {
	if err := t.mustBeClient("Setting"); err != nil {
		return "", err
	}
	return setting(t.ctx, t.q(), key)
}

func setting(ctx context.Context, q querier, key string) (string, error) {
	var v string
	err := q.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetSetting sets a setting; "" deletes it.
func (t *Tx) SetSetting(key, value string) error {
	if err := t.mustBeClient("SetSetting"); err != nil {
		return err
	}
	if value == "" {
		return t.exec(`DELETE FROM settings WHERE key = ?`, key)
	}
	return t.exec(`INSERT INTO settings(key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
}

// Collections lists live collections of a kind ("" = all) inside the
// transaction, ordered by kind and slug.
func (t *Tx) Collections(kind model.CollectionKind) ([]*model.Collection, error) {
	return listCollections(t.ctx, t.q(), kind, false)
}

// Contents counts what live collections hold: for each collection ID, its
// live items (archived ones included) under "" and its live DAV objects
// under their component.
func (db *DB) Contents(ctx context.Context) (map[string]map[model.Component]int, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT collection_id, '', count(*) FROM items WHERE deleted = 0 GROUP BY collection_id
		UNION ALL
		SELECT collection_id, component, count(*) FROM dav_objects WHERE deleted = 0 GROUP BY collection_id, component`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[model.Component]int{}
	for rows.Next() {
		var id string
		var comp model.Component
		var n int
		if err := rows.Scan(&id, &comp, &n); err != nil {
			return nil, err
		}
		if out[id] == nil {
			out[id] = map[model.Component]int{}
		}
		out[id][comp] = n
	}
	return out, rows.Err()
}

// LiveDavOfComponent counts the live DAV objects of one component in a
// collection, inside the transaction.
func (t *Tx) LiveDavOfComponent(collectionID string, comp model.Component) (int, error) {
	var n int
	err := t.tx.QueryRowContext(t.ctx, `SELECT count(*) FROM dav_objects WHERE collection_id = ? AND component = ? AND deleted = 0`,
		collectionID, comp).Scan(&n)
	return n, err
}

// SettingsPrefix returns the settings whose key starts with prefix.
func (db *DB) SettingsPrefix(ctx context.Context, prefix string) (map[string]string, error) {
	if db.role != RoleClient {
		return nil, errors.New("store: settings are client-only")
	}
	return settingsPrefix(ctx, db, prefix)
}

// SettingsPrefix returns the settings whose key starts with prefix, inside
// the transaction.
func (t *Tx) SettingsPrefix(prefix string) (map[string]string, error) {
	if err := t.mustBeClient("SettingsPrefix"); err != nil {
		return nil, err
	}
	return settingsPrefix(t.ctx, t.q(), prefix)
}

func settingsPrefix(ctx context.Context, q querier, prefix string) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT key, value FROM settings WHERE substr(key, 1, length(?)) = ?`, prefix, prefix)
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

// SetSettings sets several settings in one transaction; "" deletes one.
func (db *DB) SetSettings(ctx context.Context, kv map[string]string) error {
	return db.Update(ctx, func(tx *Tx) error {
		for k, v := range kv {
			if err := tx.SetSetting(k, v); err != nil {
				return err
			}
		}
		return nil
	})
}
