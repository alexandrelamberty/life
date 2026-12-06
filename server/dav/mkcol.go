package dav

import (
	"net/http"
	"strings"

	"life/core/model"
	"life/core/store"
)

// mkcol creates a calendar (MKCALENDAR, or extended MKCOL with a calendar
// resourcetype) or an address book (extended MKCOL, RFC 5689). A plain
// MKCOL creates a collection of its home's kind.
func (h *Handler) mkcol(w http.ResponseWriter, r *http.Request, res *resource, calendar bool) {
	if res.kind != kCollection {
		http.Error(w, "collections are created in /dav/calendars/me/ or /dav/addressbooks/me/", http.StatusForbidden)
		return
	}
	if res.coll != nil {
		w.Header().Set("Allow", allow(res))
		http.Error(w, "the collection already exists", http.StatusMethodNotAllowed)
		return
	}
	if calendar && res.ckind != model.KindCalendar {
		http.Error(w, "MKCALENDAR is for /dav/calendars/me/", http.StatusForbidden)
		return
	}
	root, err := parseXML(http.MaxBytesReader(w, r.Body, maxXMLBody))
	if err != nil {
		http.Error(w, "bad body: "+err.Error(), http.StatusBadRequest)
		return
	}
	wantRoot := "mkcol"
	wantNS := nsDAV
	if calendar {
		wantRoot, wantNS = "mkcalendar", nsCalDAV
	}
	if root != nil && (root.Name.Space != wantNS || root.Name.Local != wantRoot) {
		http.Error(w, "unexpected body element "+root.Name.Local, http.StatusBadRequest)
		return
	}
	var ups []propUpdate
	if root != nil {
		ups = propUpdates(root)
	}
	if !calendar && !resourceTypeFits(ups, res.ckind) {
		precondition(w, http.StatusForbidden, n(nsDAV, "valid-resourcetype"), "")
		return
	}
	now := model.Now()
	c := &model.Collection{ID: model.NewID(), Kind: res.ckind, Slug: res.slug, DisplayName: res.slug, Created: now, Updated: now}
	if c.Kind == model.KindCalendar {
		c.Components = []model.Component{model.CompEvent, model.CompTodo, model.CompJournal}
	}
	status, ok := applyProps(c, ups, true)
	if !ok {
		var bad []string
		for p, s := range status {
			if s == http.StatusForbidden {
				bad = append(bad, key(p))
			}
		}
		http.Error(w, "cannot set: "+strings.Join(bad, ", "), http.StatusForbidden)
		return
	}
	if len(c.Props) == 0 {
		c.Props = nil
	}
	err = h.db.ServerUpdate(r.Context(), func(tx *store.Tx) error { return tx.PutCollection(c) })
	if err != nil {
		var ve *model.ValidationError
		if asValidation(err, &ve) {
			http.Error(w, ve.Error(), http.StatusForbidden)
			return
		}
		h.internal(w, r, err)
		return
	}
	w.Header().Set("Location", res.path)
	w.Header().Set("Content-Length", "0")
	w.WriteHeader(http.StatusCreated)
}

// resourceTypeFits checks an extended MKCOL's resourcetype against the home
// it is made in. No resourcetype is fine.
func resourceTypeFits(ups []propUpdate, k model.CollectionKind) bool {
	for _, u := range ups {
		if u.prop.Name != pResourceType || u.remove {
			continue
		}
		if k == model.KindCalendar {
			return u.prop.child(nsCalDAV, "calendar") != nil
		}
		return u.prop.child(nsCardDAV, "addressbook") != nil
	}
	return true
}
