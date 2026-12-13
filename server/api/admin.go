package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"life/core/model"
	"life/core/store"
	"life/core/syncapi"
	"life/server/auth"
)

// The admin API (decision 0070): for devices marked admin only. A device can
// not revoke itself or take its own admin right away here: that is done from
// another admin device or with `lifed devices`.

// admin is authed that also wants an admin device: 403 for the others.
func (s *Server) admin(next http.HandlerFunc) http.Handler {
	return s.authed(func(w http.ResponseWriter, r *http.Request) {
		if !device(r.Context()).Admin {
			writeError(w, r, http.StatusForbidden, "this device is not an admin; on the server: lifed devices admin <device-id>")
			return
		}
		next(w, r)
	})
}

func wireDevice(d *store.Device, self string) syncapi.Device {
	return syncapi.Device{ID: d.ID, Name: d.Name, Scope: d.Scope, Created: d.Created, LastSeen: d.LastSeen,
		LastCursor: d.LastCursor, Revoked: d.Revoked, Admin: d.Admin, Self: d.ID == self}
}

func (s *Server) self(w http.ResponseWriter, r *http.Request) {
	d := device(r.Context())
	writeJSON(w, r, http.StatusOK, wireDevice(d, d.ID))
}

func (s *Server) listDevices(w http.ResponseWriter, r *http.Request) {
	ds, err := s.db.Devices(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	self := device(r.Context()).ID
	out := make([]syncapi.Device, 0, len(ds))
	for _, d := range ds {
		out = append(out, wireDevice(d, self))
	}
	writeJSON(w, r, http.StatusOK, out)
}

func (s *Server) revokeDevice(w http.ResponseWriter, r *http.Request) {
	s.changeDevice(w, r, "revoke", func(id string) (*store.Device, error) { return s.db.RevokeDevice(r.Context(), id) })
}

func (s *Server) setDeviceAdmin(w http.ResponseWriter, r *http.Request) {
	in, err := body(r)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	var req syncapi.SetAdmin
	if err := json.NewDecoder(io.LimitReader(in, 4096)).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "bad request body: "+err.Error())
		return
	}
	s.changeDevice(w, r, "change the admin right of", func(id string) (*store.Device, error) {
		return s.db.SetDeviceAdmin(r.Context(), id, req.Admin)
	})
}

// changeDevice applies a change to the device {id} (a full ID: no prefixes
// over the API), refusing it for the device asking.
func (s *Server) changeDevice(w http.ResponseWriter, r *http.Request, verb string, change func(id string) (*store.Device, error)) {
	id := r.PathValue("id")
	me := device(r.Context())
	if id == me.ID {
		writeError(w, r, http.StatusConflict, "a device cannot "+verb+" itself; use another admin device or lifed devices")
		return
	}
	if len(id) != 26 {
		writeError(w, r, http.StatusNotFound, "unknown device "+id)
		return
	}
	d, err := change(id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, r, http.StatusNotFound, "unknown device "+id)
		return
	case errors.Is(err, store.ErrDavAdmin):
		writeError(w, r, http.StatusUnprocessableEntity, err.Error())
		return
	case err != nil:
		s.internal(w, r, err)
		return
	}
	s.log.Info("device changed", "device", d.ID, "by", me.ID, "change", verb, "revoked", d.Revoked, "admin", d.Admin)
	writeJSON(w, r, http.StatusOK, wireDevice(d, me.ID))
}

// pairCode makes a one-time pairing code, as `lifed pair [--admin]` does;
// the app shows it with its QR code (decision 0071).
func (s *Server) pairCode(w http.ResponseWriter, r *http.Request) {
	var req syncapi.PairCodeRequest
	if r.ContentLength != 0 {
		in, err := body(r)
		if err != nil {
			writeError(w, r, http.StatusBadRequest, err.Error())
			return
		}
		if err := json.NewDecoder(io.LimitReader(in, 4096)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, r, http.StatusBadRequest, "bad request body: "+err.Error())
			return
		}
	}
	code, hash := auth.NewPairingCode()
	add := s.db.AddPairingCode
	if req.Admin {
		add = s.db.AddAdminPairingCode
	}
	if err := add(r.Context(), hash, auth.PairingTTL); err != nil {
		s.internal(w, r, err)
		return
	}
	s.log.Info("pairing code made", "by", device(r.Context()).ID, "admin", req.Admin)
	writeJSON(w, r, http.StatusOK, syncapi.PairCodeResponse{Code: code, Admin: req.Admin,
		Expires: model.Timestamp{Time: time.Now().Add(auth.PairingTTL)}})
}
