package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"life/core/syncapi"
	"life/server/auth"
)

// adminCode makes a pairing code for an admin device, as `lifed pair --admin` does.
func (s *testServer) adminCode() string {
	code, hash := auth.NewPairingCode()
	if err := s.db.AddAdminPairingCode(context.Background(), hash, auth.PairingTTL); err != nil {
		s.t.Fatal(err)
	}
	return code
}

func TestDevicesCommands(t *testing.T) {
	s := newTestServer(t)
	admin, phone, newcomer := s.machine(t), s.machine(t), s.machine(t)
	// The machines share one mock keyring and one server URL: each keeps
	// its own token in LIFE_TOKEN.
	login := func(c *cli, code, name, want string) {
		t.Helper()
		out, errOut, exit := c.runIn("", "login", s.srv.URL, "--code", code, "--name", name, "--print-token", "--no-sync")
		if exit != exitOK || !strings.Contains(errOut, want) {
			t.Fatalf("%s login: exit %d %q", name, exit, errOut)
		}
		c.vars["LIFE_TOKEN"] = strings.TrimSpace(out)
	}
	login(admin, s.adminCode(), "desktop", ", an admin)")
	login(phone, s.code(), "phone", ")")

	// Not logged in, and not an admin.
	if e := newcomer.fails(exitError, "devices"); !strings.Contains(e, "not logged in") {
		t.Errorf("not logged in: %q", e)
	}
	if e := phone.fails(exitError, "devices"); !strings.Contains(e, "not an admin") {
		t.Errorf("not an admin: %q", e)
	}

	var ds []syncapi.Device
	if err := json.Unmarshal([]byte(admin.ok("devices", "--json")), &ds); err != nil || len(ds) != 2 {
		t.Fatalf("devices --json: %v %d", err, len(ds))
	}
	var phoneID string
	for _, d := range ds {
		if d.Name == "phone" {
			phoneID = d.ID
		}
	}
	if out := admin.ok("devices", "list"); !strings.Contains(out, "desktop (this device)") || !strings.Contains(out, phoneID) {
		t.Errorf("list: %q", out)
	}
	if out := admin.ok("devices", "admin", strings.ToLower(phoneID[:20])); !strings.Contains(out, phoneID+" (phone) is an admin.") {
		t.Errorf("admin: %q", out)
	}
	// The phone is an admin now; it cannot revoke itself.
	if e := phone.fails(exitError, "devices", "revoke", phoneID); !strings.Contains(e, "cannot revoke itself") {
		t.Errorf("revoke itself: %q", e)
	}
	if out := admin.ok("devices", "revoke", phoneID); !strings.Contains(out, "Revoked "+phoneID) {
		t.Errorf("revoke: %q", out)
	}
	admin.fails(exitNotFound, "devices", "revoke", "ZZZZ")
}

func TestDevicesPairAndLoginWithLink(t *testing.T) {
	s := newTestServer(t)
	admin, phone, plain := s.machine(t), s.machine(t), s.machine(t)
	out, errOut, exit := admin.runIn("", "login", s.srv.URL, "--code", s.adminCode(), "--name", "desktop", "--print-token", "--no-sync")
	if exit != exitOK {
		t.Fatalf("admin login: %d %q", exit, errOut)
	}
	admin.vars["LIFE_TOKEN"] = strings.TrimSpace(out)

	var pc struct {
		Code, Link string
		Admin      bool
	}
	if err := json.Unmarshal([]byte(admin.ok("devices", "pair", "--json")), &pc); err != nil || pc.Admin {
		t.Fatalf("devices pair --json: %v %+v", err, pc)
	}
	if !strings.HasPrefix(pc.Link, "life://pair?") || !strings.Contains(pc.Link, pc.Code) {
		t.Fatalf("link %q", pc.Link)
	}
	if out := admin.ok("devices", "pair", "--qr", "--admin"); !strings.Contains(out, "▀") || !strings.Contains(out, "(an admin device)") ||
		!strings.Contains(out, "life login 'life://pair?") {
		t.Errorf("devices pair --qr: %q", out)
	}

	// The link alone pairs a device; a different --code is refused.
	plain.fails(exitUsage, "login", pc.Link, "--code", "AAAAA-BBBBB")
	plain.fails(exitUsage, "login", "life://pair?server=http://example.org&code=X")
	_, errOut, exit = phone.runIn("", "login", pc.Link, "--name", "phone", "--no-sync")
	if exit != exitOK || !strings.Contains(errOut, `Paired with `+s.srv.URL+` as "phone"`) {
		t.Errorf("login with link: %d %q", exit, errOut)
	}
}
