package items

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"life/core/attachfiles"
	"life/core/blobs"
	"life/core/model"
	"life/core/render"
	"life/core/store"
)

// Attachments (section 13, decision 0032): files attached to items. The
// bytes go into the client's blob store first, then the row is written with
// its outbox row; a sync uploads the bytes before it pushes the row.

// ErrNoBlobStore: the service was set up without a place for files.
var ErrNoBlobStore = errors.New("attachments: no file store configured")

// AmbiguousAttachmentError: an ID prefix matches several attachments.
type AmbiguousAttachmentError struct {
	Ref     string
	Matches []*model.Attachment
}

func (e *AmbiguousAttachmentError) Error() string {
	return fmt.Sprintf("%q matches %d attachments", e.Ref, len(e.Matches))
}

// TooLargeError: a file is over the attachment size limit.
type TooLargeError struct {
	Name  string
	Limit int64
}

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("%s: larger than %d MB, the attachment limit", e.Name, e.Limit>>20)
}

// ErrFileRemoved: another program deleted the last attachment with this same
// content between storing the file and writing its row.
var ErrFileRemoved = errors.New("the file was removed while it was being attached; attach it again")

// putAttachment writes the row of a file just stored. The file is checked
// again inside the transaction: removing files happens in one too
// (core/attachfiles), so the row never names a file that is gone.
func (s *Service) putAttachment(tx *store.Tx, a *model.Attachment) error {
	if ok, err := s.Blobs.Has(a.SHA256); err != nil {
		return err
	} else if !ok {
		return ErrFileRemoved
	}
	return tx.PutAttachment(a)
}

// dropFile removes the file of a deleted attachment, unless something else
// needs it (decision 0144). The delete itself is done by then: a file that
// cannot be removed now (open in another program on Windows) is left to the
// daily sweep of the sync.
func (s *Service) dropFile(ctx context.Context, a *model.Attachment) {
	_ = attachfiles.Files{DB: s.DB, Blobs: s.Blobs, OpenDir: s.OpenDir}.Drop(ctx, a)
}

// Attach stores the bytes read from r as a new attachment of the live item
// itemID, named name. With insert, a reference to it (![name](attachment:<id>)
// for images, [name](attachment:<id>) otherwise) is added at the end of the
// item's body, in the same transaction. An image attached to a gallery
// always gets a photo line in its list (AppendPhoto, decision 0132).
func (s *Service) Attach(ctx context.Context, itemID, name string, r io.Reader, insert bool) (*model.Attachment, error) {
	if s.Blobs == nil {
		return nil, ErrNoBlobStore
	}
	name = filepath.Base(strings.TrimSpace(name))
	if err := model.ValidateFilename(name); err != nil {
		return nil, err
	}
	owner, err := s.DB.Item(ctx, itemID)
	if err != nil {
		return nil, err
	}
	head := &headBuffer{max: 512}
	sum, size, err := s.Blobs.Put(io.TeeReader(r, head), "")
	if errors.Is(err, blobs.ErrTooLarge) {
		return nil, &TooLargeError{Name: name, Limit: s.Blobs.Limit()}
	}
	if err != nil {
		return nil, err
	}
	a := &model.Attachment{ID: model.NewID(), OwnerID: itemID, Filename: name, MIME: DetectMIME(name, head.Bytes()),
		Size: size, SHA256: sum, Created: s.now()}
	// A photo added to a gallery joins its photo list (decision 0132).
	photo := owner.Type == model.TypeGallery && IsPhoto(a)
	err = s.DB.Update(ctx, func(tx *store.Tx) error {
		if err := s.putAttachment(tx, a); err != nil {
			return err
		}
		if !insert && !photo {
			return nil
		}
		it, err := tx.Item(itemID)
		if err != nil {
			return err
		}
		if photo {
			it.Body = AppendPhoto(it.Body, a)
		} else {
			it.Body = AppendReference(it.Body, a)
		}
		return s.save(tx, it, "")
	})
	if err != nil {
		return nil, err
	}
	return a, nil
}

// ReplaceAttachment stores the bytes read from r as a new attachment of the
// item that owns attachment oldID, named name, and in the same transaction
// puts its ID in place of oldID wherever an item names it (the body, a
// cover picture; decision 0144) and deletes the old attachment: attachments
// never change (their files are addressed by content), so an edited sketch
// (decision 0059) is a new one in the old one's place. The old file goes
// once nothing else needs it. An edit buffer of the item still holds oldID; it is merged
// on save as any change made meanwhile is.
func (s *Service) ReplaceAttachment(ctx context.Context, oldID, name string, r io.Reader) (*model.Attachment, error) {
	if s.Blobs == nil {
		return nil, ErrNoBlobStore
	}
	name = filepath.Base(strings.TrimSpace(name))
	if err := model.ValidateFilename(name); err != nil {
		return nil, err
	}
	old, err := s.DB.Attachment(ctx, oldID)
	if err != nil {
		return nil, err
	}
	head := &headBuffer{max: 512}
	sum, size, err := s.Blobs.Put(io.TeeReader(r, head), "")
	if errors.Is(err, blobs.ErrTooLarge) {
		return nil, &TooLargeError{Name: name, Limit: s.Blobs.Limit()}
	}
	if err != nil {
		return nil, err
	}
	a := &model.Attachment{ID: model.NewID(), OwnerID: old.OwnerID, Filename: name, MIME: DetectMIME(name, head.Bytes()),
		Size: size, SHA256: sum, Created: s.now()}
	err = s.DB.Update(ctx, func(tx *store.Tx) error {
		if err := s.putAttachment(tx, a); err != nil {
			return err
		}
		if _, err := tx.Item(old.OwnerID); err != nil {
			return err
		}
		if err := s.renameRefs(tx, old.ID, a.ID); err != nil {
			return err
		}
		return tx.DeleteAttachment(old.ID)
	})
	if err != nil {
		return nil, err
	}
	s.dropFile(ctx, old)
	return a, nil
}

// renameRefs puts attachment to in place of from in every item that names
// it, in its body or as its cover picture.
func (s *Service) renameRefs(tx *store.Tx, from, to string) error {
	its, err := tx.ItemsNaming(from)
	if err != nil {
		return err
	}
	for _, it := range its {
		body := strings.ReplaceAll(it.Body, from, to)
		changed := body != it.Body
		it.Body = body
		if w, ok := it.Meta.(model.WebMeta); ok && w.Web().Cover == from {
			w.Web().Cover, changed = to, true
		}
		if !changed {
			continue
		}
		if err := s.save(tx, it, ""); err != nil {
			return err
		}
	}
	return nil
}

// Referenced reports for each attachment whether a live item links to it or
// has it as its cover picture. A reference in code is text and does not
// count, as when rendering.
func (s *Service) Referenced(ctx context.Context, list []*model.Attachment) (map[string]bool, error) {
	out := make(map[string]bool, len(list))
	r := render.New()
	refs := map[string][]string{} // by item
	for _, a := range list {
		its, err := s.DB.ItemsNaming(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		for _, it := range its {
			if w, ok := it.Meta.(model.WebMeta); ok && w.Web().Cover == a.ID {
				out[a.ID] = true
				break
			}
			if _, ok := refs[it.ID]; !ok {
				refs[it.ID] = r.AttachmentRefs(it.Body)
			}
			if slices.Contains(refs[it.ID], a.ID) {
				out[a.ID] = true
				break
			}
		}
	}
	return out, nil
}

// AttachFile attaches the file at path, under its base name.
func (s *Service) AttachFile(ctx context.Context, itemID, path string, insert bool) (*model.Attachment, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.IsDir() {
		return nil, fmt.Errorf("%s is a directory", path)
	}
	if s.Blobs != nil && fi.Size() > s.Blobs.Limit() {
		return nil, &TooLargeError{Name: filepath.Base(path), Limit: s.Blobs.Limit()}
	}
	return s.Attach(ctx, itemID, filepath.Base(path), f, insert)
}

// Attachments lists the live attachments of an item, oldest first.
func (s *Service) Attachments(ctx context.Context, itemID string) ([]*model.Attachment, error) {
	return s.DB.AttachmentsOf(ctx, itemID)
}

// ResolveAttachment finds a live attachment by full ID or by a unique ID
// prefix of 4 or more characters.
func (s *Service) ResolveAttachment(ctx context.Context, ref string) (*model.Attachment, error) {
	ref = strings.TrimSpace(ref)
	if up := strings.ToUpper(ref); model.IsID(up) {
		return s.DB.Attachment(ctx, up)
	}
	if len(ref) < 4 || !isIDPrefix(ref) {
		return nil, fmt.Errorf("%q: want an attachment ID or a prefix of 4 or more characters: %w", ref, ErrNotFound)
	}
	ms, err := s.DB.AttachmentsByPrefix(ctx, ref)
	if err != nil {
		return nil, err
	}
	switch len(ms) {
	case 0:
		return nil, fmt.Errorf("no attachment matches %q: %w", ref, ErrNotFound)
	case 1:
		return ms[0], nil
	}
	return nil, &AmbiguousAttachmentError{Ref: ref, Matches: ms}
}

// RemoveAttachment deletes an attachment and its file, unless another
// attachment has the same content (decision 0144). With unref, its
// references are taken out of its item's body, and its item's cover picture
// is cleared when it was that, in the same transaction (decision 0134);
// otherwise they stay and render as missing, as references in other items'
// bodies always do.
func (s *Service) RemoveAttachment(ctx context.Context, id string, unref bool) error {
	var gone *model.Attachment
	err := s.DB.Update(ctx, func(tx *store.Tx) error {
		a, err := tx.Attachment(id)
		if err != nil {
			return err
		}
		gone = a
		if unref {
			it, err := tx.Item(a.OwnerID)
			if err != nil && !errors.Is(err, store.ErrNotFound) { // a deleted item has no text to change
				return err
			}
			if err == nil {
				body := render.New().RemoveAttachmentRefs(it.Body, id)
				changed := body != it.Body
				it.Body = body
				if w, ok := it.Meta.(model.WebMeta); ok && w.Web().Cover == id {
					w.Web().Cover, changed = "", true
				}
				if changed {
					if err := s.save(tx, it, ""); err != nil {
						return err
					}
				}
			}
		}
		return tx.DeleteAttachment(id)
	})
	if err != nil {
		return err
	}
	s.dropFile(ctx, gone)
	return nil
}

// Reference is the Markdown that shows an attachment in a body: an image
// for images, a shortcode for a file the app has a viewer for (audio,
// video, PDF, spreadsheet, text, document; decisions 0037, 0057), else a
// link. A shortcode must stand on a line of its own.
func Reference(a *model.Attachment) string {
	label := escapeLabel(a.Filename)
	link := "(" + render.AttachmentScheme + a.ID + ")"
	if strings.HasPrefix(a.MIME, "image/") && render.KindOfFile(a.MIME, a.Filename) == "image" { // SVG renders (decision 0058)
		return "![" + label + "]" + link
	}
	if render.KindOfFile(a.MIME, a.Filename) != render.KindFile {
		return "{{< attachment " + a.ID + " >}}"
	}
	return "[" + label + "]" + link
}

// AppendReference adds a reference to a at the end of body, as its own
// paragraph.
func AppendReference(body string, a *model.Attachment) string {
	body = strings.TrimRight(body, "\n")
	if body == "" {
		return Reference(a)
	}
	return body + "\n\n" + Reference(a)
}

// escapeLabel escapes what would end or break a Markdown link text.
func escapeLabel(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`, "`", "\\`", `*`, `\*`, `_`, `\_`, `<`, `\<`)
	return r.Replace(s)
}

// mimeByExt is a fixed table, so the result does not depend on the
// machine's mime.types.
var mimeByExt = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".svg": "image/svg+xml", ".heic": "image/heic", ".avif": "image/avif", ".bmp": "image/bmp",
	".pdf": "application/pdf", ".txt": "text/plain; charset=utf-8", ".md": "text/markdown; charset=utf-8",
	".csv": "text/csv; charset=utf-8", ".json": "application/json", ".zip": "application/zip",
	".html": "text/html; charset=utf-8", ".htm": "text/html; charset=utf-8",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".ogg": "audio/ogg", ".mp4": "video/mp4", ".webm": "video/webm",
	".oga": "audio/ogg", ".opus": "audio/ogg", ".weba": "audio/webm", // a recording made in the app (decision 0087)
	".wav": "audio/wav", ".flac": "audio/flac", ".aac": "audio/aac",
	".ogv": "video/ogg", ".m4v": "video/mp4", ".mov": "video/quicktime", ".stl": "model/stl",
	".odt": "application/vnd.oasis.opendocument.text", ".ods": "application/vnd.oasis.opendocument.spreadsheet",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".xls":  "application/vnd.ms-excel",
}

// DetectMIME names a file's media type from its extension, else from its
// first bytes.
func DetectMIME(name string, head []byte) string {
	if t, ok := mimeByExt[strings.ToLower(filepath.Ext(name))]; ok {
		return t
	}
	return http.DetectContentType(head)
}

// headBuffer keeps the first max bytes written to it.
type headBuffer struct {
	bytes.Buffer
	max int
}

func (h *headBuffer) Write(p []byte) (int, error) {
	if room := h.max - h.Len(); room > 0 {
		h.Buffer.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}
