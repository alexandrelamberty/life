package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"life/core/model"
)

var (
	// ErrNotFound: no live object with that ID (or slug).
	ErrNotFound = errors.New("not found")
	// ErrNotEmpty: a notebook still holds items.
	ErrNotEmpty = errors.New("collection is not empty")
	// ErrSlugTaken: another live collection of the same kind has the slug.
	ErrSlugTaken = errors.New("slug already in use")
	// ErrAmbiguous: a short ID matches several objects.
	ErrAmbiguous = errors.New("several match; give more of the ID")
)

// Tx is a write transaction. Every data mutation made through it writes its
// log row in the same transaction (section 6, CLAUDE.md): an outbox row on a
// client, a changes row on the server, which also gives the object its new
// rev. Links and the search index are kept current in the same transaction.
//
// Clients also apply objects pulled from the server (ApplyItem,
// ApplyCollection): those write the base snapshot instead of an outbox row.
type Tx struct {
	tx     *sql.Tx
	ctx    context.Context
	role   Role
	origin Origin
}

// Origin identifies who caused the server writes that follow: the device and
// the push operation's idempotency key. A zero Origin is a server-side change.
type Origin struct {
	DeviceID string
	OpID     string
}

// querier is satisfied by *sql.DB and *sql.Tx.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Update runs fn in one write transaction on a client database.
func (db *DB) Update(ctx context.Context, fn func(*Tx) error) error {
	if db.role != RoleClient {
		return fmt.Errorf("store: Update is for client databases; use ServerUpdate on the server")
	}
	return db.WithTx(ctx, func(tx *sql.Tx) error { return fn(&Tx{tx: tx, ctx: ctx, role: RoleClient}) })
}

// ServerUpdate runs fn in one write transaction on the server database.
// Every mutation in it gets a changes row and a new rev.
func (db *DB) ServerUpdate(ctx context.Context, fn func(*Tx) error) error {
	if db.role != RoleServer {
		return fmt.Errorf("store: ServerUpdate is for the server database")
	}
	return db.WithTx(ctx, func(tx *sql.Tx) error { return fn(&Tx{tx: tx, ctx: ctx, role: RoleServer}) })
}

// SetOrigin sets the device and op ID recorded with the following changes.
func (t *Tx) SetOrigin(o Origin) { t.origin = o }

// q returns the transaction for reads.
func (t *Tx) q() querier { return t.tx }

func (t *Tx) exec(query string, args ...any) error {
	_, err := t.tx.ExecContext(t.ctx, query, args...)
	return err
}

func (t *Tx) mustBeClient(what string) error {
	if t.role != RoleClient {
		return fmt.Errorf("store: %s is client-only", what)
	}
	return nil
}

// logChange appends to the server change log and returns the new rev (D4).
func (t *Tx) logChange(entity model.Entity, id, collectionID string, op model.Op) (int64, error) {
	res, err := t.tx.ExecContext(t.ctx,
		`INSERT INTO changes(entity, entity_id, collection_id, op, device_id, op_id, at) VALUES (?, ?, nullif(?, ''), ?, nullif(?, ''), nullif(?, ''), ?)`,
		entity, id, collectionID, op, t.origin.DeviceID, t.origin.OpID, model.Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// enqueue writes the outbox row for a mutation, collapsing unsent rows for the
// same object (decision 0010). A rejected row never reached the database on
// the server, so it collapses too.
func (t *Tx) enqueue(entity model.Entity, id string, op model.Op, baseRev int64, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("store: outbox payload: %w", err)
	}
	if err := t.exec(`DELETE FROM outbox WHERE entity = ? AND entity_id = ? AND (attempts = 0 OR rejected = 1)`, entity, id); err != nil {
		return err
	}
	return t.exec(`INSERT INTO outbox(op_id, entity, entity_id, op, base_rev, payload, created) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		model.NewID(), entity, id, op, baseRev, string(b), model.Now())
}

func jsonText(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

// Savepoint runs fn inside a SQL savepoint: when fn fails, only its writes
// are undone and the transaction goes on. The Radicale importer uses it to
// reject one object without losing the others.
func (t *Tx) Savepoint(fn func() error) error {
	if err := t.exec(`SAVEPOINT sp`); err != nil {
		return err
	}
	if err := fn(); err != nil {
		if rerr := t.exec(`ROLLBACK TO sp`); rerr != nil {
			return rerr
		}
		if rerr := t.exec(`RELEASE sp`); rerr != nil {
			return rerr
		}
		return err
	}
	return t.exec(`RELEASE sp`)
}
