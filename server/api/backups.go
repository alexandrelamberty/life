package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"

	"life/core/syncapi"
	"life/server/backup"
)

// BackupAdmin makes and restores the server's backups for the admin API
// (decision 0073). Its errors: backup.ErrSettings (422), backup.ErrBusy
// (409), os.ErrNotExist for a backup that is not there (404).
type BackupAdmin interface {
	Backups(ctx context.Context) (syncapi.Backups, error)
	Run(ctx context.Context) (*syncapi.BackupInfo, error)
	SetSettings(ctx context.Context, s syncapi.BackupSettings) (syncapi.BackupSettings, error)
	WriteTar(ctx context.Context, name string, w io.Writer) error
	// StartRestore restores the backup name in the background.
	StartRestore(ctx context.Context, name string) error
}

func (s *Server) backupsRoutes() {
	p := syncapi.PathAdminBackups
	s.mux.Handle("GET "+p, s.protocol(s.admin(s.listBackups)))
	s.mux.Handle("POST "+p, s.protocol(s.admin(s.backupNow)))
	s.mux.Handle("PUT "+p+"/settings", s.protocol(s.admin(s.setBackupSettings)))
	s.mux.Handle("GET "+p+"/{name}/download", s.protocol(s.admin(s.downloadBackup)))
	s.mux.Handle("POST "+p+"/{name}/restore", s.protocol(s.admin(s.restoreBackup)))
}

// backups answers 404 when the server has no backups (tests, or a handler
// built without them).
func (s *Server) backups(w http.ResponseWriter, r *http.Request) BackupAdmin {
	if s.opts.Backups == nil {
		writeError(w, r, http.StatusNotFound, "this server makes no backups")
	}
	return s.opts.Backups
}

func (s *Server) backupError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, backup.ErrSettings):
		writeError(w, r, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, backup.ErrBusy):
		writeError(w, r, http.StatusConflict, err.Error())
	case errors.Is(err, os.ErrNotExist):
		writeError(w, r, http.StatusNotFound, "no backup "+r.PathValue("name"))
	default:
		s.internal(w, r, err)
	}
}

func (s *Server) listBackups(w http.ResponseWriter, r *http.Request) {
	b := s.backups(w, r)
	if b == nil {
		return
	}
	out, err := b.Backups(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

func (s *Server) backupNow(w http.ResponseWriter, r *http.Request) {
	b := s.backups(w, r)
	if b == nil {
		return
	}
	info, err := b.Run(r.Context())
	if err != nil {
		s.log.Error("backup failed", "by", device(r.Context()).ID, "err", err)
		writeError(w, r, http.StatusInternalServerError, "backup failed: "+err.Error())
		return
	}
	s.log.Info("backup made", "by", device(r.Context()).ID, "name", info.Name)
	writeJSON(w, r, http.StatusOK, info)
}

func (s *Server) setBackupSettings(w http.ResponseWriter, r *http.Request) {
	b := s.backups(w, r)
	if b == nil {
		return
	}
	var req syncapi.BackupSettings
	if !decode(w, r, &req) {
		return
	}
	out, err := b.SetSettings(r.Context(), req)
	if err != nil {
		s.backupError(w, r, err)
		return
	}
	s.log.Info("backup settings changed", "by", device(r.Context()).ID, "dir", out.Dir, "at", out.At, "keep_days", out.KeepDays)
	writeJSON(w, r, http.StatusOK, out)
}

func (s *Server) downloadBackup(w http.ResponseWriter, r *http.Request) {
	b := s.backups(w, r)
	if b == nil {
		return
	}
	name := r.PathValue("name")
	// Look it up before the first byte, so a wrong name is a 404.
	all, err := b.Backups(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	found := false
	for _, i := range all.Backups {
		found = found || i.Name == name
	}
	if !found {
		s.backupError(w, r, os.ErrNotExist)
		return
	}
	w.Header().Set("Content-Type", "application/x-tar")
	w.Header().Set("Content-Disposition", `attachment; filename="lifed-backup-`+name+`.tar"`)
	if err := b.WriteTar(r.Context(), name, w); err != nil {
		// The status is sent: the client sees a short tar.
		s.log.Error("backup download", "name", name, "err", err)
	}
}

func (s *Server) restoreBackup(w http.ResponseWriter, r *http.Request) {
	b := s.backups(w, r)
	if b == nil {
		return
	}
	name := r.PathValue("name")
	var req syncapi.RestoreRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Confirm != name {
		writeError(w, r, http.StatusBadRequest, "confirm must repeat the backup's name")
		return
	}
	if err := b.StartRestore(r.Context(), name); err != nil {
		s.backupError(w, r, err)
		return
	}
	s.log.Warn("restore started", "by", device(r.Context()).ID, "backup", name)
	out, err := b.Backups(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusAccepted, out)
}

// decode reads a small JSON body into v, answering 400 when it can not.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	in, err := body(r)
	if err == nil {
		err = json.NewDecoder(io.LimitReader(in, 8192)).Decode(v)
	}
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "bad request body: "+err.Error())
		return false
	}
	return true
}
