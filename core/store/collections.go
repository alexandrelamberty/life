package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"life/core/model"
)

const collectionCols = `id, kind, slug, display_name, coalesce(description, ''), coalesce(color, ''),
	coalesce(components, ''), props, created, updated, rev, deleted`

func scanCollection(row interface{ Scan(...any) error }) (*model.Collection, error) {
	var c model.Collection
	var comps, props string
	if err := row.Scan(&c.ID, &c.Kind, &c.Slug, &c.DisplayName, &c.Description, &c.Color,
		&comps, &props, &c.Created, &c.Updated, &c.Rev, &c.Deleted); err != nil {
		return nil, err
	}
	if comps != "" {
		if err := json.Unmarshal([]byte(comps), &c.Components); err != nil {
			return nil, fmt.Errorf("store: collection %s components: %w", c.ID, err)
		}
	}
	if err := json.Unmarshal([]byte(props), &c.Props); err != nil {
		return nil, fmt.Errorf("store: collection %s props: %w", c.ID, err)
	}
	if len(c.Props) == 0 {
		c.Props = nil
	}
	return &c, nil
}

func getCollection(ctx context.Context, q querier, where string, args ...any) (*model.Collection, error) {
	c, err := scanCollection(q.QueryRowContext(ctx, `SELECT `+collectionCols+` FROM collections WHERE `+where, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// Collection returns a live collection by ID.
func (db *DB) Collection(ctx context.Context, id string) (*model.Collection, error) {
	return getCollection(ctx, db, `id = ? AND deleted = 0`, id)
}

// CollectionBySlug returns a live collection by kind and slug.
func (db *DB) CollectionBySlug(ctx context.Context, kind model.CollectionKind, slug string) (*model.Collection, error) {
	return getCollection(ctx, db, `kind = ? AND slug = ? AND deleted = 0`, kind, slug)
}

// Collections lists live collections of a kind ("" = all), ordered by kind
// and slug.
func (db *DB) Collections(ctx context.Context, kind model.CollectionKind) ([]*model.Collection, error) {
	return listCollections(ctx, db, kind, false)
}

func listCollections(ctx context.Context, q querier, kind model.CollectionKind, withDeleted bool) ([]*model.Collection, error) {
	query := `SELECT ` + collectionCols + ` FROM collections WHERE (? = '' OR kind = ?)`
	if !withDeleted {
		query += ` AND deleted = 0`
	}
	rows, err := q.QueryContext(ctx, query+` ORDER BY kind, slug`, kind, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Collection
	for rows.Next() {
		c, err := scanCollection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Collection returns a live collection by ID inside the transaction.
func (t *Tx) Collection(id string) (*model.Collection, error) {
	return getCollection(t.ctx, t.q(), `id = ? AND deleted = 0`, id)
}

// CollectionBySlug returns a live collection inside the transaction.
func (t *Tx) CollectionBySlug(kind model.CollectionKind, slug string) (*model.Collection, error) {
	return getCollection(t.ctx, t.q(), `kind = ? AND slug = ? AND deleted = 0`, kind, slug)
}

// PutCollection inserts or replaces a collection and queues it for sync. A
// live collection of the same kind with the same slug and another ID is
// ErrSlugTaken. A deleted one is replaced: its tombstone row is reused by
// giving c that row's ID, so a slug can be used again after `rm`.
func (t *Tx) PutCollection(c *model.Collection) error {
	if err := c.Validate(); err != nil {
		return err
	}
	var otherID string
	var otherDeleted bool
	err := t.tx.QueryRowContext(t.ctx, `SELECT id, deleted FROM collections WHERE kind = ? AND slug = ? AND id != ?`,
		c.Kind, c.Slug, c.ID).Scan(&otherID, &otherDeleted)
	switch {
	case err == nil && !otherDeleted:
		return fmt.Errorf("%w: %s %q", ErrSlugTaken, c.Kind, c.Slug)
	case err == nil:
		c.ID = otherID
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	var comps any
	if c.Kind == model.KindCalendar {
		s, err := jsonText(c.Components)
		if err != nil {
			return err
		}
		comps = s
	}
	props := "{}"
	if len(c.Props) > 0 {
		if props, err = jsonText(c.Props); err != nil {
			return err
		}
	}
	_, err = t.tx.ExecContext(t.ctx, `INSERT INTO collections(id, kind, slug, display_name, description, color,
			components, props, created, updated, rev, deleted)
		VALUES (?, ?, ?, ?, nullif(?, ''), nullif(?, ''), ?, ?, ?, ?, ?, 0)
		ON CONFLICT(id) DO UPDATE SET kind = excluded.kind, slug = excluded.slug, display_name = excluded.display_name,
			description = excluded.description, color = excluded.color, components = excluded.components,
			props = excluded.props, updated = excluded.updated, rev = excluded.rev, deleted = 0`,
		c.ID, c.Kind, c.Slug, c.DisplayName, c.Description, c.Color, comps, props, c.Created, c.Updated, c.Rev)
	if err != nil {
		return err
	}
	return t.enqueue(model.EntityCollection, c.ID, model.OpPut, c.Rev, c)
}

// DeleteCollection soft-deletes a collection. A notebook that still holds
// live items is ErrNotEmpty.
func (t *Tx) DeleteCollection(id string, at model.Timestamp) error {
	c, err := t.Collection(id)
	if err != nil {
		return err
	}
	var n int
	if err := t.tx.QueryRowContext(t.ctx, `SELECT count(*) FROM items WHERE collection_id = ? AND deleted = 0`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%w: %s %q holds %d items", ErrNotEmpty, c.Kind, c.Slug, n)
	}
	if _, err := t.tx.ExecContext(t.ctx, `UPDATE collections SET deleted = 1, updated = ? WHERE id = ?`, at, id); err != nil {
		return err
	}
	c.Deleted, c.Updated = true, at
	return t.enqueue(model.EntityCollection, id, model.OpDelete, c.Rev, c)
}
