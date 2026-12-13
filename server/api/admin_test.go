package api

import (
	"testing"
	"time"

	"life/core/store"
	"life/core/syncapi"
	"life/server/auth"
)

func TestPairAdminCode(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		name  string
		admin bool
	}{{"phone", false}, {"desktop", true}} {
		code, hash := auth.NewPairingCode()
		add := e.db.AddPairingCode
		if tc.admin {
			add = e.db.AddAdminPairingCode
		}
		if err := add(ctx, hash, auth.PairingTTL); err != nil {
			t.Fatal(err)
		}
		var resp syncapi.PairResponse
		if c := e.do("POST", syncapi.PathPair, syncapi.PairRequest{Code: code, Name: tc.name}, &resp, "Authorization", ""); c != 200 {
			t.Fatalf("%s: pair HTTP %d", tc.name, c)
		}
		if resp.Admin != tc.admin {
			t.Errorf("%s: response admin = %v", tc.name, resp.Admin)
		}
		e.token = resp.Token
		var self syncapi.Device
		if c := e.do("GET", syncapi.PathSelf, nil, &self); c != 200 || self.ID != resp.DeviceID || self.Admin != tc.admin || !self.Self {
			t.Errorf("%s: self HTTP %d %+v", tc.name, c, self)
		}
	}
}

func TestAdminDevices(t *testing.T) {
	e := newEnv(t) // e.dev, "laptop": not an admin
	adminTok, admin := e.addDevice("desktop")
	if _, err := e.db.SetDeviceAdmin(ctx, admin.ID, true); err != nil {
		t.Fatal(err)
	}
	_, phone := e.addDevice("phone")
	var dav *store.Device
	e.db.ServerUpdate(ctx, func(tx *store.Tx) error {
		var err error
		dav, err = tx.CreateDevice("thunderbird", "pw", "dav")
		return err
	})
	plainTok := e.token
	devices := syncapi.PathAdminDevices
	adminPath := func(id string) string { return devices + "/" + id + "/admin" }
	revokePath := func(id string) string { return devices + "/" + id + "/revoke" }

	for _, tc := range []struct {
		name   string
		token  string
		method string
		path   string
		in     any
		want   int
	}{
		{"not admin: list", plainTok, "GET", devices, nil, 403},
		{"not admin: revoke", plainTok, "POST", revokePath(phone.ID), nil, 403},
		{"not admin: set admin", plainTok, "PUT", adminPath(e.dev.ID), syncapi.SetAdmin{Admin: true}, 403},
		{"no token", "", "GET", devices, nil, 401},
		{"admin: list", adminTok, "GET", devices, nil, 200},
		{"admin: revoke itself", adminTok, "POST", revokePath(admin.ID), nil, 409},
		{"admin: demote itself", adminTok, "PUT", adminPath(admin.ID), syncapi.SetAdmin{Admin: false}, 409},
		{"admin: unknown device", adminTok, "POST", revokePath("01AAAAAAAAAAAAAAAAAAAAAAAA"), nil, 404},
		{"admin: prefix is not an ID", adminTok, "POST", revokePath(phone.ID[:8]), nil, 404},
		{"admin: DAV password as admin", adminTok, "PUT", adminPath(dav.ID), syncapi.SetAdmin{Admin: true}, 422},
		{"admin: promote laptop", adminTok, "PUT", adminPath(e.dev.ID), syncapi.SetAdmin{Admin: true}, 200},
		{"admin: revoke phone", adminTok, "POST", revokePath(phone.ID), nil, 200},
	} {
		e.token = tc.token
		hdr := []string{}
		if tc.token == "" {
			hdr = []string{"Authorization", ""}
		}
		if c := e.do(tc.method, tc.path, tc.in, nil, hdr...); c != tc.want {
			t.Errorf("%s: HTTP %d, want %d", tc.name, c, tc.want)
		}
	}

	e.token = adminTok
	var list []syncapi.Device
	if c := e.do("GET", devices, nil, &list); c != 200 {
		t.Fatalf("list: HTTP %d", c)
	}
	got := map[string]syncapi.Device{}
	for _, d := range list {
		got[d.Name] = d
	}
	if len(list) != 4 || !got["laptop"].Admin || !got["phone"].Revoked || !got["desktop"].Self || got["laptop"].Self {
		t.Errorf("devices after the changes: %+v", list)
	}
	// The promoted laptop now reaches the admin API.
	e.token = plainTok
	if c := e.do("GET", devices, nil, nil); c != 200 {
		t.Errorf("promoted device: HTTP %d", c)
	}
}

func TestAdminPairCodes(t *testing.T) {
	e := newEnv(t)
	adminTok, admin := e.addDevice("desktop")
	if _, err := e.db.SetDeviceAdmin(ctx, admin.ID, true); err != nil {
		t.Fatal(err)
	}
	if c := e.do("POST", syncapi.PathPairCodes, syncapi.PairCodeRequest{}, nil); c != 403 {
		t.Errorf("not admin: HTTP %d", c)
	}
	e.token = adminTok
	for _, tc := range []struct {
		name  string
		admin bool
	}{{"phone", false}, {"tablet", true}} {
		var pc syncapi.PairCodeResponse
		if c := e.do("POST", syncapi.PathPairCodes, syncapi.PairCodeRequest{Admin: tc.admin}, &pc); c != 200 || pc.Code == "" || pc.Admin != tc.admin {
			t.Fatalf("%s: code HTTP %d %+v", tc.name, c, pc)
		}
		if pc.Expires.Before(time.Now().Add(auth.PairingTTL - time.Minute)) {
			t.Errorf("%s: expires %v", tc.name, pc.Expires)
		}
		var resp syncapi.PairResponse
		if c := e.do("POST", syncapi.PathPair, syncapi.PairRequest{Code: pc.Code, Name: tc.name}, &resp, "Authorization", ""); c != 200 || resp.Admin != tc.admin {
			t.Errorf("%s: pair HTTP %d admin %v", tc.name, c, resp.Admin)
		}
	}
	// No body: a plain code.
	var pc syncapi.PairCodeResponse
	if c := e.do("POST", syncapi.PathPairCodes, nil, &pc); c != 200 || pc.Admin {
		t.Errorf("no body: HTTP %d %+v", c, pc)
	}
}
