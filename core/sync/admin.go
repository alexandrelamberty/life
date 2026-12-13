package sync

import (
	"context"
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
