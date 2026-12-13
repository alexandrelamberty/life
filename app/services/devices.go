package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg" // camera frames
	_ "image/png"
	"strings"

	"life/core/client"
	"life/core/model"
	"life/core/pairing"
	"life/core/syncapi"
)

// DeviceService is Settings → Devices (decisions 0070, 0071): the server's
// devices and pairing another device with a QR code, for an admin device;
// and reading a pairing QR code from the camera, for a device to pair.
type DeviceService struct{ a *App }

// PairCode is a one-time code with its link and QR code, to show once.
type PairCode struct {
	Code    string          `json:"code"`
	Link    string          `json:"link"` // life://pair?server=…&code=…
	SVG     string          `json:"svg"`  // the QR code of Link
	Expires model.Timestamp `json:"expires"`
	Admin   bool            `json:"admin"`
}

func (s *DeviceService) session(ctx context.Context) (*client.Session, error) {
	ss, err := s.a.c.Session(ctx, s.a.auth)
	if errors.Is(err, client.ErrNotLoggedIn) {
		return nil, errors.New("this device is not paired with a server")
	}
	return ss, err
}

// Self is this device as the server knows it (admin or not); nil when the
// device is not paired.
func (s *DeviceService) Self() (*syncapi.Device, error) {
	ctx := context.Background()
	ss, err := s.a.c.Session(ctx, s.a.auth)
	if errors.Is(err, client.ErrNotLoggedIn) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ss.Transport.Self(ctx)
}

// List lists the server's devices and DAV app passwords.
func (s *DeviceService) List() ([]syncapi.Device, error) {
	ctx := context.Background()
	ss, err := s.session(ctx)
	if err != nil {
		return nil, err
	}
	return ss.Transport.Devices(ctx)
}

// Revoke revokes another device.
func (s *DeviceService) Revoke(id string) (*syncapi.Device, error) {
	ctx := context.Background()
	ss, err := s.session(ctx)
	if err != nil {
		return nil, err
	}
	return ss.Transport.RevokeDevice(ctx, id)
}

// SetAdmin gives another device the admin right or takes it away.
func (s *DeviceService) SetAdmin(id string, admin bool) (*syncapi.Device, error) {
	ctx := context.Background()
	ss, err := s.session(ctx)
	if err != nil {
		return nil, err
	}
	return ss.Transport.SetDeviceAdmin(ctx, id, admin)
}

// NewPairCode makes a pairing code for another device, with the QR code of
// its link (decision 0071).
func (s *DeviceService) NewPairCode(admin bool) (*PairCode, error) {
	ctx := context.Background()
	ss, err := s.session(ctx)
	if err != nil {
		return nil, err
	}
	pc, err := ss.Transport.NewPairCode(ctx, admin)
	if err != nil {
		return nil, err
	}
	link := pairing.Link{Server: ss.URL, Code: pc.Code}.String()
	svg, err := pairing.SVG(link)
	if err != nil {
		return nil, err
	}
	return &PairCode{Code: pc.Code, Link: link, SVG: svg, Expires: pc.Expires, Admin: pc.Admin}, nil
}

// ScanFrame reads a pairing link from one camera frame (a JPEG or PNG, as
// base64 or a data: URL). It returns "" when the frame holds no QR code, so
// the scanner calls it again with the next frame; a QR code that is not a
// pairing link is an error.
func (s *DeviceService) ScanFrame(frame string) (string, error) {
	if i := strings.Index(frame, ","); strings.HasPrefix(frame, "data:") && i > 0 {
		frame = frame[i+1:]
	}
	b, err := base64.StdEncoding.DecodeString(frame)
	if err != nil {
		return "", err
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	text, err := pairing.Decode(img)
	if errors.Is(err, pairing.ErrNoCode) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if _, err := pairing.Parse(text); err != nil {
		return "", err
	}
	return text, nil
}
