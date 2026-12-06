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

// PutCollection inserts or replaces a collection and logs it. A live
// collection of the same kind with the same slug and another ID is
// ErrSlugTaken.
//
// A deleted one holding the slug: when c is a new notebook on a client, the
// tombstone row is reused by giving c that row's ID, so a slug can be used
// again after `rm` (decision 0012). Otherwise (on the server, where the ID
// comes from the client, or for an existing collection) the ID must not
// change, so the tombstone gives up its slug instead (decision 0015).
func (t *Tx) PutCollection(c *model.Collection) error {
	if err := c.Validate(); err != nil {
		return err
	}
	other, err := t.slugHolder(c)
	if err != nil {
		return err
	}
	if other != nil {
		switch {
		case !other.Deleted:
			return fmt.Errorf("%w: %s %q", ErrSlugTaken, c.Kind, c.Slug)
		case t.role == RoleClient && !t.collectionExists(c.ID):
			c.ID, c.Rev = other.ID, other.Rev // the revival is a change on top of the tombstone
		default:
			if err := t.releaseSlug(other); err != nil {
				return err
			}
		}
	}
	c.Deleted = false
	if t.role == RoleServer {
		if c.Rev, err = t.logChange(model.EntityCollection, c.ID, c.ID, model.OpPut); err != nil {
			return err
		}
	}
	if err := t.writeCollection(c); err != nil {
		return err
	}
	if t.role == RoleServer {
		return nil
	}
	return t.enqueue(model.EntityCollection, c.ID, model.OpPut, c.Rev, c)
}

// slugHolder returns the other collection (live or deleted) that holds c's
// kind and slug, or nil.
func (t *Tx) slugHolder(c *model.Collection) (*model.Collection, error) {
	o, err := getCollection(t.ctx, t.q(), `kind = ? AND slug = ? AND id != ?`, c.Kind, c.Slug, c.ID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return o, err
}

// releaseSlug moves a collection to the placeholder slug "<slug>~<id>", which
// no client creates, so another collection can take its slug. It writes no
// log row: it is used for tombstones, and on clients for rows whose own
// remote change follows in the same pull.
func (t *Tx) releaseSlug(c *model.Collection) error {
	return t.exec(`UPDATE collections SET slug = ? WHERE id = ?`, c.Slug+"~"+c.ID, c.ID)
}

// writeCollection upserts the row as given, tombstones included.
func (t *Tx) writeCollection(c *model.Collection) error {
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
		var err error
		if props, err = jsonText(c.Props); err != nil {
			return err
		}
	}
	return t.exec(`INSERT INTO collections(id, kind, slug, display_name, description, color,
			components, props, created, updated, rev, deleted)
		VALUES (?, ?, ?, ?, nullif(?, ''), nullif(?, ''), ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET kind = excluded.kind, slug = excluded.slug, display_name = excluded.display_name,
			description = excluded.description, color = excluded.color, components = excluded.components,
			props = excluded.props, created = excluded.created, updated = excluded.updated, rev = excluded.rev,
			deleted = excluded.deleted`,
		c.ID, c.Kind, c.Slug, c.DisplayName, c.Description, c.Color, comps, props, c.Created, c.Updated, c.Rev, c.Deleted)
}

// DeleteCollection soft-deletes a collection. A notebook that still holds
// live items is ErrNotEmpty, and so is, on a client, a calendar or address
// book that still holds resources. On the server, a calendar's or address book's
// resources become tombstones first.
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
	if t.role == RoleClient && c.Kind != model.KindNotebook {
		// Clients delete a calendar or address book only when it is empty
		// (decision 0025); a DAV DELETE on the server takes the resources
		// with it.
		if n, err = t.LiveDavIn(id); err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("%w: %s %q holds %d objects", ErrNotEmpty, c.Kind, c.Slug, n)
		}
	}
	c.Deleted, c.Updated = true, at
	if t.role == RoleServer && c.Kind != model.KindNotebook {
		// A calendar or address book takes its resources with it (DAV DELETE
		// on a collection).
		if err := t.deleteDavIn(id); err != nil {
			return err
		}
	}
	if t.role == RoleServer {
		if c.Rev, err = t.logChange(model.EntityCollection, id, id, model.OpDelete); err != nil {
			return err
		}
	}
	if err := t.exec(`UPDATE collections SET deleted = 1, updated = ?, rev = ? WHERE id = ?`, at, c.Rev, id); err != nil {
		return err
	}
	if t.role == RoleServer {
		return nil
	}
	return t.enqueue(model.EntityCollection, id, model.OpDelete, c.Rev, c)
}

// CollectionAny returns a collection by ID, tombstones included.
func (t *Tx) CollectionAny(id string) (*model.Collection, error) {
	return getCollection(t.ctx, t.q(), `id = ?`, id)
}

func (t *Tx) collectionExists(id string) bool {
	_, err := t.CollectionAny(id)
	return err == nil
}
