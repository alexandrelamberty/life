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
)

// Tx is a client write transaction. Every data mutation made through it
// writes its outbox row, and keeps links and the search index current, in the
// same transaction (section 6, CLAUDE.md).
type Tx struct {
	tx  *sql.Tx
	ctx context.Context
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
		return fmt.Errorf("store: Update is for client databases; server writes go through the change log")
	}
	return db.WithTx(ctx, func(tx *sql.Tx) error { return fn(&Tx{tx: tx, ctx: ctx}) })
}

// q returns the transaction for reads.
func (t *Tx) q() querier { return t.tx }

// enqueue writes the outbox row for a mutation, collapsing unsent rows for the
// same object (decision 0010).
func (t *Tx) enqueue(entity model.Entity, id string, op model.Op, baseRev int64, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("store: outbox payload: %w", err)
	}
	if _, err := t.tx.ExecContext(t.ctx,
		`DELETE FROM outbox WHERE entity = ? AND entity_id = ? AND attempts = 0`, entity, id); err != nil {
		return err
	}
	_, err = t.tx.ExecContext(t.ctx,
		`INSERT INTO outbox(op_id, entity, entity_id, op, base_rev, payload, created) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		model.NewID(), entity, id, op, baseRev, string(b), model.Now())
	return err
}

// OutboxEntry is one pending outbox row.
type OutboxEntry struct {
	Seq      int64
	OpID     string
	Entity   model.Entity
	EntityID string
	Op       model.Op
	BaseRev  int64
	Payload  string
	Attempts int
}

// Outbox returns the pending outbox rows in order.
func (db *DB) Outbox(ctx context.Context) ([]OutboxEntry, error) {
	rows, err := db.QueryContext(ctx, `SELECT seq, op_id, entity, entity_id, op, base_rev, payload, attempts FROM outbox ORDER BY seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OutboxEntry
	for rows.Next() {
		var e OutboxEntry
		if err := rows.Scan(&e.Seq, &e.OpID, &e.Entity, &e.EntityID, &e.Op, &e.BaseRev, &e.Payload, &e.Attempts); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func jsonText(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}
