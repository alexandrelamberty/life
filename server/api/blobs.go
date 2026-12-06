package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"life/core/blobs"
	"life/core/model"
	"life/core/store"
	"life/core/syncapi"
)

// Attachment bytes (section 8, decision 0032). Files are content-addressed,
// so a PUT is idempotent and a GET can be cached forever. A client uploads
// the bytes before it pushes the attachment row that names them.

// putBlob stores the request body under its SHA-256, which must match the
// path: 204 when stored (or already there), 400 on a mismatch, 413 over the
// limit.
func (s *Server) putBlob(w http.ResponseWriter, r *http.Request) {
	if s.opts.Blobs == nil {
		writeError(w, r, http.StatusNotFound, "this server does not store attachments")
		return
	}
	sum := r.PathValue("sum")
	if !model.IsSHA256(sum) {
		writeError(w, r, http.StatusBadRequest, "not a lower-case hex SHA-256: "+sum)
		return
	}
	if r.ContentLength > s.opts.Blobs.Limit() {
		writeError(w, r, http.StatusRequestEntityTooLarge, fmt.Sprintf("larger than %d bytes", s.opts.Blobs.Limit()))
		return
	}
	if ok, err := s.opts.Blobs.Has(sum); err != nil {
		s.internal(w, r, err)
		return
	} else if ok {
		// Already here: refresh its age so the cleanup of unused files
		// waits for the row this client is about to push.
		if err := s.opts.Blobs.Touch(sum, time.Now()); err != nil {
			s.internal(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	in, err := body(r)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "bad gzip body")
		return
	}
	_, _, err = s.opts.Blobs.Put(in, sum)
	var mm *blobs.MismatchError
	switch {
	case errors.As(err, &mm):
		writeError(w, r, http.StatusBadRequest, err.Error())
	case errors.Is(err, blobs.ErrTooLarge):
		writeError(w, r, http.StatusRequestEntityTooLarge, err.Error())
	case err != nil:
		s.internal(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// getBlob serves a stored file (HEAD too, and ranges).
func (s *Server) getBlob(w http.ResponseWriter, r *http.Request) {
	if s.opts.Blobs == nil {
		writeError(w, r, http.StatusNotFound, "this server does not store attachments")
		return
	}
	sum := r.PathValue("sum")
	if !model.IsSHA256(sum) {
		writeError(w, r, http.StatusBadRequest, "not a lower-case hex SHA-256: "+sum)
		return
	}
	f, err := s.opts.Blobs.Open(sum)
	if errors.Is(err, blobs.ErrNotFound) {
		writeError(w, r, http.StatusNotFound, "no such blob")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("ETag", `"`+sum+`"`)
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(w, r, "", time.Time{}, f)
}

func (s *Server) applyAttachment(tx *store.Tx, op syncapi.PushOp) (syncapi.PushResult, error) {
	res := syncapi.PushResult{OpID: op.OpID}
	reject := func(code string, err error) (syncapi.PushResult, error) {
		res.Status, res.Code, res.Error = syncapi.Rejected, code, err.Error()
		return res, nil
	}
	var a model.Attachment
	if err := json.Unmarshal(op.Object, &a); err != nil {
		return reject(syncapi.CodeInvalid, fmt.Errorf("attachment: %w", err))
	}
	if a.ID != op.ID {
		return reject(syncapi.CodeInvalid, fmt.Errorf("object id %q does not match op id %q", a.ID, op.ID))
	}
	cur, err := tx.AttachmentAny(op.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return res, err
	}
	exists := cur != nil
	var rev int64
	var deleted bool
	if exists {
		rev, deleted = cur.Rev, cur.Deleted
	}
	res, ok, err := check(op, exists, deleted, rev, func() (json.RawMessage, error) { return json.Marshal(cur) })
	if err != nil || !ok {
		return res, err
	}
	if op.Op == model.OpDelete {
		if err := tx.DeleteAttachment(op.ID); err != nil {
			return res, err
		}
		after, err := tx.AttachmentAny(op.ID)
		if err != nil {
			return res, err
		}
		res.Status, res.Rev = syncapi.Applied, after.Rev
		return res, nil
	}
	if err := a.Validate(); err != nil {
		return reject(syncapi.CodeInvalid, err)
	}
	if a.Size > s.opts.Blobs.Limit() {
		return reject(syncapi.CodeInvalid, fmt.Errorf("size: larger than %d bytes", s.opts.Blobs.Limit()))
	}
	// The bytes must be here, and be as long as the row says.
	fi, err := os.Stat(s.opts.Blobs.Path(a.SHA256))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return reject(syncapi.CodeBlob, fmt.Errorf("no bytes uploaded for %s", a.SHA256))
	case err != nil:
		return res, err
	case fi.Size() != a.Size:
		return reject(syncapi.CodeInvalid, fmt.Errorf("size %d does not match the uploaded %d bytes", a.Size, fi.Size()))
	}
	if err := tx.PutAttachment(&a); err != nil {
		var ve *model.ValidationError
		if errors.As(err, &ve) {
			return reject(syncapi.CodeInvalid, err)
		}
		return res, err
	}
	res.Status, res.Rev = syncapi.Applied, a.Rev
	return res, nil
}
