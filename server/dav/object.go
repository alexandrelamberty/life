package dav

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"life/core/ical"
	"life/core/model"
	"life/core/store"
)

func asValidation(err error, ve **model.ValidationError) bool { return errors.As(err, ve) }

// etagList parses an If-Match or If-None-Match header: "*" or a list of
// entity tags. Weak tags compare like strong ones here: an ETag is a hash
// of the stored bytes.
func etagList(h string) (star bool, tags []string) {
	for _, t := range strings.Split(h, ",") {
		t = strings.TrimSpace(t)
		switch {
		case t == "":
		case t == "*":
			star = true
		default:
			tags = append(tags, strings.TrimPrefix(t, "W/"))
		}
	}
	return star, tags
}

// preconditionsOK applies If-Match and If-None-Match to the current object
// (nil when there is none).
func preconditionsOK(r *http.Request, cur *model.DavObject) bool {
	if h := r.Header.Get("If-Match"); h != "" {
		star, tags := etagList(h)
		if cur == nil {
			return false
		}
		if !star && !contains(tags, cur.ETag) {
			return false
		}
	}
	if h := r.Header.Get("If-None-Match"); h != "" {
		star, tags := etagList(h)
		if cur != nil && (star || contains(tags, cur.ETag)) {
			return false
		}
	}
	return true
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request, res *resource) {
	if res.kind != kObject {
		if res.exists() {
			w.Header().Set("Allow", allow(res))
			http.Error(w, "use PROPFIND on collections", http.StatusMethodNotAllowed)
			return
		}
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	o := res.obj
	if o == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("ETag", o.ETag)
	w.Header().Set("Last-Modified", o.Updated.UTC().Format(http.TimeFormat))
	if _, tags := etagList(r.Header.Get("If-None-Match")); contains(tags, o.ETag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", contentType(o))
	w.Header().Set("Content-Length", strconv.Itoa(len(o.Raw)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		io.WriteString(w, o.Raw)
	}
}

func (h *Handler) put(w http.ResponseWriter, r *http.Request, res *resource) {
	if res.kind != kObject {
		w.Header().Set("Allow", allow(res))
		http.Error(w, "PUT is for resources inside a calendar or address book", http.StatusMethodNotAllowed)
		return
	}
	if !res.parentOK {
		http.Error(w, "no such calendar or address book", http.StatusConflict)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, h.opts.MaxObjectBytes+1))
	if err != nil {
		http.Error(w, "reading body: "+err.Error(), http.StatusBadRequest)
		return
	}
	if int64(len(body)) > h.opts.MaxObjectBytes {
		cond := pCalMaxSize
		if res.ckind == model.KindAddressbook {
			cond = pCardMaxSize
		}
		precondition(w, http.StatusRequestEntityTooLarge, cond, "")
		return
	}
	created, failed := false, false
	var o *model.DavObject
	err = h.db.ServerUpdate(r.Context(), func(tx *store.Tx) error {
		cur, err := tx.DavObject(res.coll.ID, res.href)
		if errors.Is(err, store.ErrNotFound) {
			cur = nil
		} else if err != nil {
			return err
		}
		if !preconditionsOK(r, cur) {
			failed = true
			return nil
		}
		created = cur == nil
		o = &model.DavObject{CollectionID: res.coll.ID, Href: res.href, Raw: string(body)}
		return tx.PutDavObject(o)
	})
	if failed {
		http.Error(w, "precondition failed", http.StatusPreconditionFailed)
		return
	}
	if err != nil {
		h.writeError(w, r, res, err)
		return
	}
	w.Header().Set("ETag", o.ETag)
	w.Header().Set("Content-Length", "0")
	if created {
		w.WriteHeader(http.StatusCreated)
	} else {
		w.WriteHeader(http.StatusNoContent)
	}
}

// writeError maps a refused write onto its CalDAV or CardDAV precondition
// (section 7, write rules).
func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, res *resource, err error) {
	cal := res.ckind == model.KindCalendar
	pick := func(calLocal, cardLocal string) name {
		if cal {
			return n(nsCalDAV, calLocal)
		}
		return n(nsCardDAV, cardLocal)
	}
	var ie *ical.Error
	var uc *store.UIDConflictError
	var ve *model.ValidationError
	switch {
	case errors.As(err, &ie):
		cond := pick("valid-calendar-data", "valid-address-data")
		if ie.Code == ical.CodeUID || ie.Code == ical.CodeComponent {
			cond = pick("valid-calendar-object-resource", "valid-address-data")
		}
		h.log.Info("dav write refused", "path", r.URL.Path, "err", err)
		precondition(w, http.StatusForbidden, cond, escape(ie.Msg))
	case errors.As(err, &uc):
		precondition(w, http.StatusForbidden, pick("no-uid-conflict", "no-uid-conflict"), href(objPath(res.ckind, res.slug, uc.Href)))
	case errors.Is(err, store.ErrComponentNotAllowed):
		precondition(w, http.StatusForbidden, pick("supported-calendar-component", "supported-address-data"), "")
	case errors.As(err, &ve):
		http.Error(w, ve.Error(), http.StatusBadRequest)
	default:
		h.internal(w, r, err)
	}
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request, res *resource) {
	switch {
	case !res.exists():
		http.Error(w, "not found", http.StatusNotFound)
		return
	case res.kind == kObject:
		failed := false
		err := h.db.ServerUpdate(r.Context(), func(tx *store.Tx) error {
			cur, err := tx.DavObject(res.coll.ID, res.href)
			if err != nil {
				return err
			}
			if !preconditionsOK(r, cur) {
				failed = true
				return nil
			}
			return tx.DeleteDavObject(res.coll.ID, res.href)
		})
		switch {
		case failed:
			http.Error(w, "precondition failed", http.StatusPreconditionFailed)
			return
		case errors.Is(err, store.ErrNotFound):
			http.Error(w, "not found", http.StatusNotFound)
			return
		case err != nil:
			h.internal(w, r, err)
			return
		}
	case res.kind == kCollection:
		err := h.db.ServerUpdate(r.Context(), func(tx *store.Tx) error {
			return tx.DeleteCollection(res.coll.ID, model.Now())
		})
		if err != nil {
			h.internal(w, r, err)
			return
		}
	default:
		http.Error(w, "cannot delete this resource", http.StatusForbidden)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// move renames or moves a resource to another collection of the same kind.
func (h *Handler) move(w http.ResponseWriter, r *http.Request, res *resource) {
	if res.kind != kObject {
		http.Error(w, "only calendar objects and contacts can be moved", http.StatusForbidden)
		return
	}
	if res.obj == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	dst, err := url.Parse(r.Header.Get("Destination"))
	if err != nil || dst.Path == "" {
		http.Error(w, "bad Destination header", http.StatusBadRequest)
		return
	}
	if dst.Host != "" && dst.Host != r.Host {
		http.Error(w, "Destination is on another server", http.StatusBadGateway)
		return
	}
	to, err := h.resolve(r.Context(), dst.Path)
	if err != nil {
		h.internal(w, r, err)
		return
	}
	if to.kind != kObject || to.ckind != res.ckind {
		http.Error(w, "Destination must be a resource in a collection of the same kind", http.StatusForbidden)
		return
	}
	if !to.parentOK {
		http.Error(w, "no such destination collection", http.StatusConflict)
		return
	}
	if to.path == res.path {
		http.Error(w, "source and destination are the same", http.StatusForbidden)
		return
	}
	overwrite := !strings.EqualFold(strings.TrimSpace(r.Header.Get("Overwrite")), "F")
	if to.obj != nil && !overwrite {
		http.Error(w, "destination exists", http.StatusPreconditionFailed)
		return
	}
	failed := false
	var o *model.DavObject
	err = h.db.ServerUpdate(r.Context(), func(tx *store.Tx) error {
		cur, err := tx.DavObject(res.coll.ID, res.href)
		if err != nil {
			return err
		}
		if !preconditionsOK(r, cur) {
			failed = true
			return nil
		}
		if err := tx.DeleteDavObject(res.coll.ID, res.href); err != nil {
			return err
		}
		o = &model.DavObject{CollectionID: to.coll.ID, Href: to.href, Raw: cur.Raw}
		return tx.PutDavObject(o)
	})
	switch {
	case failed:
		http.Error(w, "precondition failed", http.StatusPreconditionFailed)
		return
	case errors.Is(err, store.ErrNotFound):
		http.Error(w, "not found", http.StatusNotFound)
		return
	case err != nil:
		h.writeError(w, r, to, err)
		return
	}
	w.Header().Set("ETag", o.ETag)
	if to.obj == nil {
		w.Header().Set("Location", to.path)
		w.WriteHeader(http.StatusCreated)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
