package services

import (
	"context"
	"os"

	"life/core/client"
	"life/core/store"
	"life/internal/buildinfo"
)

// About is Settings → About: what was built, where it runs and what this
// device holds.
type About struct {
	Version  string `json:"version"`
	Revision string `json:"revision"` // the commit, 7 characters; "" = unknown
	Modified bool   `json:"modified"` // built with uncommitted changes
	Built    string `json:"built"`    // the commit's time, RFC 3339
	Go       string `json:"go"`
	Wails    string `json:"wails"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Platform string `json:"platform"` // desktop or android

	DeviceName string `json:"device_name"`
	DeviceID   string `json:"device_id"`
	Server     string `json:"server"` // "" = not paired

	Database   string `json:"database"`
	DBBytes    int64  `json:"db_bytes"`
	Schema     int    `json:"schema"` // migrations applied
	ConfigFile string `json:"config_file"`
	Blobs      string `json:"blobs"` // attachment files

	Items           int   `json:"items"`
	Events          int   `json:"events"`
	Tasks           int   `json:"tasks"`
	Journal         int   `json:"journal"`
	Contacts        int   `json:"contacts"`
	Collections     int   `json:"collections"`
	Attachments     int   `json:"attachments"`
	AttachmentBytes int64 `json:"attachment_bytes"`
	Pending         int   `json:"pending"` // changes waiting to be sent
}

// About returns the build, this device and counts of its data.
func (s *SettingsService) About() (*About, error) {
	ctx := context.Background()
	in := buildinfo.Read()
	cfg := s.a.c.Config()
	out := &About{Version: in.Version, Revision: in.Revision, Modified: in.Modified, Built: in.Time, Go: in.Go,
		Wails: in.Module("github.com/wailsapp/wails/v3"), OS: in.OS, Arch: in.Arch, Platform: s.a.opts.Platform.Name,
		Database: cfg.DBPath, ConfigFile: cfg.File, Blobs: client.BlobDir(cfg.DBPath)}
	db := s.a.c.DB
	for k, p := range map[string]*string{store.StateServerURL: &out.Server, store.StateDeviceID: &out.DeviceID,
		store.StateDeviceName: &out.DeviceName} {
		v, err := db.SyncState(ctx, k)
		if err != nil {
			return nil, err
		}
		*p = v
	}
	if st, err := os.Stat(cfg.DBPath); err == nil {
		out.DBBytes = st.Size()
	}
	err := db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM items WHERE deleted = 0),
		(SELECT count(*) FROM dav_objects WHERE deleted = 0 AND component = 'VEVENT'),
		(SELECT count(*) FROM dav_objects WHERE deleted = 0 AND component = 'VTODO'),
		(SELECT count(*) FROM dav_objects WHERE deleted = 0 AND component = 'VJOURNAL'),
		(SELECT count(*) FROM dav_objects WHERE deleted = 0 AND component = 'VCARD'),
		(SELECT count(*) FROM collections WHERE deleted = 0),
		(SELECT count(*) FROM attachments WHERE deleted = 0),
		(SELECT coalesce(sum(size), 0) FROM attachments WHERE deleted = 0),
		(SELECT count(*) FROM outbox)`).Scan(&out.Items, &out.Events, &out.Tasks, &out.Journal, &out.Contacts,
		&out.Collections, &out.Attachments, &out.AttachmentBytes, &out.Pending)
	if err != nil {
		return nil, err
	}
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&out.Schema); err != nil {
		return nil, err
	}
	return out, nil
}
