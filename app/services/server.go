package services

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"

	lsync "life/core/sync"
	"life/core/syncapi"
)

// ServerService is Settings → Server (decision 0073): the server's backups
// for an admin device: list, back up now, schedule, download and restore.
type ServerService struct{ a *App }

// ServerBackups is the server's backups, their settings and the last
// restore. Swapping: the server is swapping a restored database in and
// answers nothing else for a moment; ask again.
type ServerBackups struct {
	Settings syncapi.BackupSettings `json:"settings"`
	Backups  []syncapi.BackupInfo   `json:"backups"`
	Restore  *syncapi.RestoreStatus `json:"restore"`
	Swapping bool                   `json:"swapping"`
}

func (s *ServerService) transport(ctx context.Context) (*lsync.HTTP, error) {
	ss, err := (&DeviceService{a: s.a}).session(ctx)
	if err != nil {
		return nil, err
	}
	return ss.Transport, nil
}

func wireBackups(b *syncapi.Backups) *ServerBackups {
	out := &ServerBackups{Settings: b.Settings, Backups: b.Backups, Restore: b.Restore}
	if out.Backups == nil {
		out.Backups = []syncapi.BackupInfo{}
	}
	return out
}

// Backups returns the server's backups; while a restore swaps the database
// in, Swapping and nothing else.
func (s *ServerService) Backups() (*ServerBackups, error) {
	ctx := context.Background()
	h, err := s.transport(ctx)
	if err != nil {
		return nil, err
	}
	b, err := h.Backups(ctx)
	var he *lsync.HTTPError
	if errors.As(err, &he) && he.Status == http.StatusServiceUnavailable {
		return &ServerBackups{Backups: []syncapi.BackupInfo{}, Swapping: true}, nil
	}
	if err != nil {
		return nil, err
	}
	return wireBackups(b), nil
}

// BackupNow makes a backup on the server.
func (s *ServerService) BackupNow() (*syncapi.BackupInfo, error) {
	ctx := context.Background()
	h, err := s.transport(ctx)
	if err != nil {
		return nil, err
	}
	return h.BackupNow(ctx)
}

// SetSettings changes the backup folder (a path on the server), the daily
// time (HH:MM; "" = off) and the days kept.
func (s *ServerService) SetSettings(set syncapi.BackupSettings) (*syncapi.BackupSettings, error) {
	ctx := context.Background()
	h, err := s.transport(ctx)
	if err != nil {
		return nil, err
	}
	return h.SetBackupSettings(ctx, set)
}

// Restore starts restoring the backup name; confirm must repeat it (the
// name the user typed). Backups then tells how it goes.
func (s *ServerService) Restore(name, confirm string) (*ServerBackups, error) {
	if confirm != name {
		return nil, errors.New("type the backup's name to restore it")
	}
	ctx := context.Background()
	h, err := s.transport(ctx)
	if err != nil {
		return nil, err
	}
	b, err := h.RestoreBackup(ctx, name)
	if err != nil {
		return nil, err
	}
	return wireBackups(b), nil
}

// SaveBackup downloads the backup name as a tar to dest (from a save
// dialog).
func (s *ServerService) SaveBackup(name, dest string) error {
	ctx := context.Background()
	h, err := s.transport(ctx)
	if err != nil {
		return err
	}
	body, err := h.DownloadBackup(ctx, name)
	if err != nil {
		return err
	}
	defer body.Close()
	tmp := dest + ".partial"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, dest)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
