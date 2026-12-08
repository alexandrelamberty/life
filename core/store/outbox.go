package store

import (
	"context"
	"strings"

	"life/core/model"
)

// OutboxEntry is one pending outbox row.
type OutboxEntry struct {
	Seq       int64
	OpID      string
	Entity    model.Entity
	EntityID  string
	Op        model.Op
	BaseRev   int64
	Payload   string
	Attempts  int
	LastError string
	Rejected  bool
}

const outboxCols = `seq, op_id, entity, entity_id, op, base_rev, payload, attempts, coalesce(last_error, ''), rejected`

func scanOutbox(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]OutboxEntry, error) {
	var out []OutboxEntry
	for rows.Next() {
		var e OutboxEntry
		if err := rows.Scan(&e.Seq, &e.OpID, &e.Entity, &e.EntityID, &e.Op, &e.BaseRev, &e.Payload,
			&e.Attempts, &e.LastError, &e.Rejected); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Outbox returns the pending outbox rows in order.
func (db *DB) Outbox(ctx context.Context) ([]OutboxEntry, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+outboxCols+` FROM outbox ORDER BY seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOutbox(rows)
}

// OutboxFor returns the outbox rows of one object in order.
func (t *Tx) OutboxFor(entity model.Entity, id string) ([]OutboxEntry, error) {
	rows, err := t.tx.QueryContext(t.ctx, `SELECT `+outboxCols+` FROM outbox WHERE entity = ? AND entity_id = ? ORDER BY seq`, entity, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOutbox(rows)
}

// OutboxEntry returns one outbox row by op ID.
func (t *Tx) OutboxEntry(opID string) (*OutboxEntry, error) {
	rows, err := t.tx.QueryContext(t.ctx, `SELECT `+outboxCols+` FROM outbox WHERE op_id = ?`, opID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	es, err := scanOutbox(rows)
	if err != nil {
		return nil, err
	}
	if len(es) == 0 {
		return nil, ErrNotFound
	}
	return &es[0], nil
}

// MarkAttempt counts a send attempt for each op before it is sent, in its
// own transaction. A row with attempts > 0 may have reached the server, so
// later local changes no longer collapse into it (decision 0010).
func (db *DB) MarkAttempt(ctx context.Context, opIDs []string) error {
	if len(opIDs) == 0 {
		return nil
	}
	args := make([]any, len(opIDs))
	for i, id := range opIDs {
		args[i] = id
	}
	_, err := db.ExecContext(ctx, `UPDATE outbox SET attempts = attempts + 1 WHERE op_id IN (?`+
		strings.Repeat(", ?", len(opIDs)-1)+`)`, args...)
	return err
}

// SetOutboxError records the last error of a send attempt.
func (db *DB) SetOutboxError(ctx context.Context, opIDs []string, msg string) error {
	for _, id := range opIDs {
		if _, err := db.ExecContext(ctx, `UPDATE outbox SET last_error = ? WHERE op_id = ?`, msg, id); err != nil {
			return err
		}
	}
	return nil
}

// RejectOutbox marks a row the server rejected: it is kept, shown by `life
// sync status`, and not sent again until the object changes.
func (t *Tx) RejectOutbox(opID, msg string) error {
	return t.exec(`UPDATE outbox SET rejected = 1, last_error = ? WHERE op_id = ?`, msg, opID)
}

// RetryRejected clears the rejected mark of every outbox row, so the next
// sync sends them again: after the server was updated to accept what it
// refused (decision 0041). It returns how many rows it cleared.
func (db *DB) RetryRejected(ctx context.Context) (int, error) {
	res, err := db.ExecContext(ctx, `UPDATE outbox SET rejected = 0, last_error = NULL WHERE rejected = 1`)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// DropOutbox deletes one outbox row.
func (t *Tx) DropOutbox(opID string) error {
	return t.exec(`DELETE FROM outbox WHERE op_id = ?`, opID)
}

// DropOutboxFor deletes every outbox row of an object.
func (t *Tx) DropOutboxFor(entity model.Entity, id string) error {
	return t.exec(`DELETE FROM outbox WHERE entity = ? AND entity_id = ?`, entity, id)
}

// RebaseOutbox sets the base rev of an object's outbox rows that follow seq:
// the server applied the change at seq, so later local changes are on top of
// its new rev.
func (t *Tx) RebaseOutbox(entity model.Entity, id string, afterSeq, baseRev int64) error {
	return t.exec(`UPDATE outbox SET base_rev = ? WHERE entity = ? AND entity_id = ? AND seq > ?`, baseRev, entity, id, afterSeq)
}

// OutboxStats summarises the outbox for `life sync status`.
type OutboxStats struct {
	Pending  int `json:"pending"`
	Rejected int `json:"rejected"`
}

// OutboxStats counts pending and rejected rows.
func (db *DB) OutboxStats(ctx context.Context) (OutboxStats, error) {
	var s OutboxStats
	err := db.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(rejected), 0) FROM outbox`).Scan(&s.Pending, &s.Rejected)
	return s, err
}
