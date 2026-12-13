package sync

import (
	"context"
	"io"
	"net/http"
	"net/url"

	"life/core/syncapi"
)

// The admin API (decision 0070). The server answers 403 to a device that is
// not an admin: ErrNotAdmin.

// Self returns this device as the server knows it.
func (h *HTTP) Self(ctx context.Context) (*syncapi.Device, error) {
	var out syncapi.Device
	return &out, h.getJSON(ctx, http.MethodGet, syncapi.PathSelf, nil, &out, true)
}

// Devices lists the server's devices and DAV app passwords.
func (h *HTTP) Devices(ctx context.Context) ([]syncapi.Device, error) {
	var out []syncapi.Device
	return out, h.getJSON(ctx, http.MethodGet, syncapi.PathAdminDevices, nil, &out, true)
}

// RevokeDevice revokes another device by its full ID.
func (h *HTTP) RevokeDevice(ctx context.Context, id string) (*syncapi.Device, error) {
	var out syncapi.Device
	return &out, h.getJSON(ctx, http.MethodPost, syncapi.PathAdminDevices+"/"+url.PathEscape(id)+"/revoke", nil, &out, true)
}

// NewPairCode makes a one-time pairing code (decision 0071); admin: the
// device it pairs becomes an admin.
func (h *HTTP) NewPairCode(ctx context.Context, admin bool) (*syncapi.PairCodeResponse, error) {
	var out syncapi.PairCodeResponse
	return &out, h.getJSON(ctx, http.MethodPost, syncapi.PathPairCodes, syncapi.PairCodeRequest{Admin: admin}, &out, true)
}

// SetDeviceAdmin gives another device the admin right or takes it away.
func (h *HTTP) SetDeviceAdmin(ctx context.Context, id string, admin bool) (*syncapi.Device, error) {
	var out syncapi.Device
	return &out, h.getJSON(ctx, http.MethodPut, syncapi.PathAdminDevices+"/"+url.PathEscape(id)+"/admin",
		syncapi.SetAdmin{Admin: admin}, &out, true)
}

// The server's backups (decision 0073). While a restore swaps the database
// in, the server answers 503: an *HTTPError.

// Backups returns the server's backup settings, its backups and the last
// restore.
func (h *HTTP) Backups(ctx context.Context) (*syncapi.Backups, error) {
	var out syncapi.Backups
	return &out, h.getJSON(ctx, http.MethodGet, syncapi.PathAdminBackups, nil, &out, true)
}

// BackupNow makes a backup on the server and returns it.
func (h *HTTP) BackupNow(ctx context.Context) (*syncapi.BackupInfo, error) {
	var out syncapi.BackupInfo
	return &out, h.getJSON(ctx, http.MethodPost, syncapi.PathAdminBackups, nil, &out, true)
}

// SetBackupSettings changes the folder, the daily time and the days kept.
func (h *HTTP) SetBackupSettings(ctx context.Context, s syncapi.BackupSettings) (*syncapi.BackupSettings, error) {
	var out syncapi.BackupSettings
	return &out, h.getJSON(ctx, http.MethodPut, syncapi.PathAdminBackups+"/settings", s, &out, true)
}

// DownloadBackup returns the backup name as a tar; the caller closes it.
func (h *HTTP) DownloadBackup(ctx context.Context, name string) (io.ReadCloser, error) {
	resp, err := h.request(ctx, http.MethodGet, syncapi.PathAdminBackups+"/"+url.PathEscape(name)+"/download", nil, true)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// RestoreBackup starts restoring the backup name on the server; Backups
// then tells how it goes.
func (h *HTTP) RestoreBackup(ctx context.Context, name string) (*syncapi.Backups, error) {
	var out syncapi.Backups
	return &out, h.getJSON(ctx, http.MethodPost, syncapi.PathAdminBackups+"/"+url.PathEscape(name)+"/restore",
		syncapi.RestoreRequest{Confirm: name}, &out, true)
}
