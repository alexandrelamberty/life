package services

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"rsc.io/qr"

	"life/core/client"
	"life/core/pairing"
	lsync "life/core/sync"
	"life/core/syncapi"
	"life/server/auth"
)

// ownTokens is a token store of one app, so apps paired with the same
// server keep their own device.
type ownTokens map[string]string

func (m ownTokens) Get(u string) (string, error) {
	if t, ok := m[u]; ok {
		return t, nil
	}
	return "", lsync.ErrNoToken
}
func (m ownTokens) Set(u, t string) error { m[u] = t; return nil }
func (m ownTokens) Delete(u string) error { delete(m, u); return nil }

func (s *server) adminCode(t *testing.T) string {
	t.Helper()
	code, hash := auth.NewPairingCode()
	if err := s.db.AddAdminPairingCode(ctx, hash, auth.PairingTTL); err != nil {
		t.Fatal(err)
	}
	return code
}

func (s *server) ownApp(t *testing.T) *App {
	a, _ := newApp(t, newEnv(t), func(o *Options) { o.Auth = client.Auth{HTTP: s.srv.Client(), Tokens: ownTokens{}} })
	return a
}

// qrFrame is a PNG of the QR code of text, as base64, like a camera frame.
func qrFrame(t *testing.T, text string) string {
	t.Helper()
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		t.Fatal(err)
	}
	c.Scale = 6
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(c.PNG())
}

func TestDevicesPairWithQRCode(t *testing.T) {
	srv := newServer(t)
	desk, phone, plain := srv.ownApp(t), srv.ownApp(t), srv.ownApp(t)
	if d, err := desk.Devices.Self(); d != nil || err != nil {
		t.Fatalf("unpaired Self = %+v, %v", d, err)
	}
	if _, err := desk.Devices.NewPairCode(false); err == nil || !strings.Contains(err.Error(), "not paired") {
		t.Errorf("unpaired NewPairCode: %v", err)
	}
	must[*SyncResult](t)(desk.Settings.Pair(srv.srv.URL, srv.adminCode(t), "desk"))
	must[*SyncResult](t)(plain.Settings.Pair(srv.srv.URL, srv.code(t), "plain"))
	if d := must[*syncapi.Device](t)(desk.Devices.Self()); !d.Admin || d.Name != "desk" {
		t.Errorf("desk Self = %+v", d)
	}
	if _, err := plain.Devices.NewPairCode(false); !errors.Is(err, lsync.ErrNotAdmin) {
		t.Errorf("plain NewPairCode: %v", err)
	}

	pc := must[*PairCode](t)(desk.Devices.NewPairCode(true))
	if !strings.HasPrefix(pc.SVG, "<svg") || !pc.Admin || !strings.Contains(pc.Link, pc.Code) {
		t.Fatalf("pair code %+v", pc)
	}
	// The phone scans the QR code and pairs with its link.
	if _, err := phone.Devices.ScanFrame(qrFrame(t, "https://example.org")); !errors.Is(err, pairing.ErrNotLink) {
		t.Errorf("a QR code that is not a pairing link: %v", err)
	}
	blank := "data:image/png;base64," + base64.StdEncoding.EncodeToString(must[[]byte](t)(base64.StdEncoding.DecodeString(pngBytes64)))
	if got := must[string](t)(phone.Devices.ScanFrame(blank)); got != "" {
		t.Errorf("a frame without a QR code: %q", got)
	}
	link := must[string](t)(phone.Devices.ScanFrame(qrFrame(t, pc.Link)))
	if link != pc.Link {
		t.Fatalf("scanned %q, want %q", link, pc.Link)
	}
	must[*SyncResult](t)(phone.Settings.Pair(link, "", "phone"))
	if d := must[*syncapi.Device](t)(phone.Devices.Self()); !d.Admin || d.Name != "phone" {
		t.Errorf("phone Self = %+v", d)
	}

	ds := must[[]syncapi.Device](t)(desk.Devices.List())
	ids := map[string]string{}
	for _, d := range ds {
		ids[d.Name] = d.ID
	}
	if len(ds) != 3 {
		t.Fatalf("devices %+v", ds)
	}
	if d := must[*syncapi.Device](t)(desk.Devices.SetAdmin(ids["plain"], true)); !d.Admin {
		t.Errorf("SetAdmin: %+v", d)
	}
	if d := must[*syncapi.Device](t)(desk.Devices.Revoke(ids["phone"])); !d.Revoked {
		t.Errorf("Revoke: %+v", d)
	}
	if _, err := desk.Devices.ScanFrame("not base64!"); err == nil {
		t.Error("bad frame accepted")
	}
}

// pngBytes64 is a 1×1 PNG.
const pngBytes64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
