package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"life/core/model"
)

// Attachments (section 13, decision 0032). The row syncs like any object;
// the bytes live in a blob store (core/blobs) and are not this package's
// business. An attachment never changes after it is created, so the only
// writes are a put of a new row and a delete.

const attachmentCols = `id, owner_id, filename, mime, size, sha256, created, rev, deleted`

func scanAttachment(row interface{ Scan(...any) error }) (*model.Attachment, error) {
	var a model.Attachment
	err := row.Scan(&a.ID, &a.OwnerID, &a.Filename, &a.MIME, &a.Size, &a.SHA256, &a.Created, &a.Rev, &a.Deleted)
	return &a, err
}

func getAttachment(ctx context.Context, q querier, where string, args ...any) (*model.Attachment, error) {
	a, err := scanAttachment(q.QueryRowContext(ctx, `SELECT `+attachmentCols+` FROM attachments WHERE `+where, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return a, err
}

func listAttachments(ctx context.Context, q querier, where string, args ...any) ([]*model.Attachment, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+attachmentCols+` FROM attachments WHERE `+where+` ORDER BY created, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*model.Attachment{}
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Attachment returns a live attachment.
func (db *DB) Attachment(ctx context.Context, id string) (*model.Attachment, error) {
	return getAttachment(ctx, db, `id = ? AND deleted = 0`, id)
}

// Attachment returns a live attachment inside the transaction.
func (t *Tx) Attachment(id string) (*model.Attachment, error) {
	return getAttachment(t.ctx, t.q(), `id = ? AND deleted = 0`, id)
}

// AttachmentAny returns an attachment by ID, tombstones included.
func (t *Tx) AttachmentAny(id string) (*model.Attachment, error) {
	return getAttachment(t.ctx, t.q(), `id = ?`, id)
}

// AttachmentAny returns an attachment by ID, tombstones included.
func (db *DB) AttachmentAny(ctx context.Context, id string) (*model.Attachment, error) {
	return getAttachment(ctx, db, `id = ?`, id)
}

// AttachmentsOf lists the live attachments of an item, oldest first.
func (db *DB) AttachmentsOf(ctx context.Context, ownerID string) ([]*model.Attachment, error) {
	return listAttachments(ctx, db, `owner_id = ? AND deleted = 0`, ownerID)
}

// Attachments lists every live attachment, oldest first (export, download
// of all files, `life doctor`).
func (db *DB) Attachments(ctx context.Context) ([]*model.Attachment, error) {
	return listAttachments(ctx, db, `deleted = 0`)
}

// AttachmentsByPrefix lists live attachments whose ID starts with prefix
// (upper-cased), for references typed by hand.
func (db *DB) AttachmentsByPrefix(ctx context.Context, prefix string) ([]*model.Attachment, error) {
	return listAttachments(ctx, db, `deleted = 0 AND substr(id, 1, ?) = upper(?)`, len(prefix), prefix)
}

// OrphanAttachments lists live attachments whose item is deleted or missing
// (`life doctor`). Deleting an item keeps its attachments, because an edit
// can bring the item back (decision 0032).
func (db *DB) OrphanAttachments(ctx context.Context) ([]*model.Attachment, error) {
	return listAttachments(ctx, db, `deleted = 0 AND owner_id NOT IN (SELECT id FROM items WHERE deleted = 0)`)
}

// blobRefs are the digests in use: those of live attachments and, on a
// client, those an unsent put still has to upload. A tombstone does not keep
// its file (decision 0144): a put that revives it uploads the bytes first.
func (db *DB) blobRefs() string {
	q := `SELECT sha256 FROM attachments WHERE deleted = 0`
	if db.role == RoleClient {
		q += ` UNION SELECT json_extract(payload, '$.sha256') FROM outbox WHERE entity = 'attachment' AND op = 'put'`
	}
	return q
}

// BlobRefs returns the digest of every attachment file in use.
func (db *DB) BlobRefs(ctx context.Context) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, db.blobRefs())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out[s] = true
	}
	return out, rows.Err()
}

// WhileBlobUnused runs fn, which removes the file with digest sum, unless
// the file is in use; it reports whether fn ran. No row can be written while
// it runs: the check and fn share one write transaction.
func (db *DB) WhileBlobUnused(ctx context.Context, sum string, fn func() error) (bool, error) {
	ran := false
	err := db.WithTx(ctx, func(tx *sql.Tx) error {
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT ? IN (`+db.blobRefs()+`)`, sum).Scan(&used); err != nil || used {
			return err
		}
		ran = true
		return fn()
	})
	return ran && err == nil, err
}

// AttachmentsWithContent lists the live attachments whose file has digest sum.
func (db *DB) AttachmentsWithContent(ctx context.Context, sum string) ([]*model.Attachment, error) {
	return listAttachments(ctx, db, `sha256 = ? AND deleted = 0`, sum)
}

// ItemsNaming lists the live items whose body or fields contain text: an
// attachment's ID, for the items that link to it or have it as their cover.
func (db *DB) ItemsNaming(ctx context.Context, text string) ([]*model.Item, error) {
	return itemsNaming(ctx, db, text)
}

// ItemsNaming is DB.ItemsNaming inside the transaction.
func (t *Tx) ItemsNaming(text string) ([]*model.Item, error) { return itemsNaming(t.ctx, t.q(), text) }

func itemsNaming(ctx context.Context, q querier, text string) ([]*model.Item, error) {
	rows, err := q.QueryContext(ctx, `SELECT id FROM items WHERE deleted = 0 AND (instr(body, ?1) > 0 OR instr(meta, ?1) > 0) ORDER BY id`, text)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	var out []*model.Item
	for _, id := range ids {
		it, err := getItem(ctx, q, id)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, nil
}

// PutAttachment validates and writes an attachment row, then logs it (an
// outbox row on a client; a changes row and a new rev on the server). On a
// client the row keeps its Rev, the base it was made on (0 for a new one).
// An attachment never changes: putting a live one again with other content
// is refused.
func (t *Tx) PutAttachment(a *model.Attachment) error {
	if err := a.Validate(); err != nil {
		return err
	}
	if cur, err := t.Attachment(a.ID); err == nil {
		if cur.OwnerID != a.OwnerID || cur.Filename != a.Filename || cur.MIME != a.MIME ||
			cur.Size != a.Size || cur.SHA256 != a.SHA256 {
			return &model.ValidationError{Field: "id", Msg: fmt.Sprintf("attachment %s exists and cannot change", a.ID)}
		}
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	a.Deleted = false
	if t.role == RoleServer {
		var err error
		if a.Rev, err = t.logChange(model.EntityAttachment, a.ID, "", model.OpPut); err != nil {
			return err
		}
	}
	if err := t.writeAttachment(a); err != nil {
		return err
	}
	if t.role == RoleServer {
		return nil
	}
	return t.enqueue(model.EntityAttachment, a.ID, model.OpPut, a.Rev, a)
}

func (t *Tx) writeAttachment(a *model.Attachment) error {
	return t.exec(`INSERT INTO attachments(id, owner_id, filename, mime, size, sha256, created, rev, deleted)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET owner_id = excluded.owner_id, filename = excluded.filename,
			mime = excluded.mime, size = excluded.size, sha256 = excluded.sha256, created = excluded.created,
			rev = excluded.rev, deleted = excluded.deleted`,
		a.ID, a.OwnerID, a.Filename, a.MIME, a.Size, a.SHA256, a.Created, a.Rev, a.Deleted)
}

// DeleteAttachment turns a live attachment into a tombstone and logs it.
// Its file is removed apart, by core/attachfiles (decision 0144).
func (t *Tx) DeleteAttachment(id string) error {
	a, err := t.Attachment(id)
	if err != nil {
		return err
	}
	if t.role == RoleServer {
		if a.Rev, err = t.logChange(model.EntityAttachment, id, "", model.OpDelete); err != nil {
			return err
		}
	}
	a.Deleted = true
	if err := t.exec(`UPDATE attachments SET deleted = 1, rev = ? WHERE id = ?`, a.Rev, id); err != nil {
		return err
	}
	if t.role == RoleServer {
		return nil
	}
	return t.enqueue(model.EntityAttachment, id, model.OpDelete, a.Rev, a)
}

// ApplyAttachment writes an attachment received from the server (live or
// tombstone) and stores it as the base. It writes no outbox row.
func (t *Tx) ApplyAttachment(a *model.Attachment) error {
	if err := t.mustBeClient("ApplyAttachment"); err != nil {
		return err
	}
	if err := t.writeAttachment(a); err != nil {
		return fmt.Errorf("store: apply attachment %s: %w", a.ID, err)
	}
	return t.SetBase(model.EntityAttachment, a.ID, a.Rev, a)
}
