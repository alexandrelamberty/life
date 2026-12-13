package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"

	"life/core/collections"
	"life/core/config"
	"life/core/dav"
	"life/core/model"
	"life/core/store"
	lsync "life/core/sync"
	"life/core/syncapi"
)

var ctx = context.Background()

// open opens a client on a database in dir with an empty environment.
func open(t *testing.T, dir string) *Client {
	t.Helper()
	env := map[string]string{"HOME": dir, "XDG_CONFIG_HOME": filepath.Join(dir, "config"),
		"XDG_DATA_HOME": filepath.Join(dir, "data"), "XDG_STATE_HOME": filepath.Join(dir, "state"),
		"APPDATA": dir, "LOCALAPPDATA": dir}
	cfg, err := config.Load(config.Options{Getenv: func(k string) string { return env[k] }, GOOS: runtime.GOOS})
	if err != nil {
		t.Fatal(err)
	}
	c, err := Open(ctx, cfg, Options{Program: "test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestOpenCreatesDatabaseAndServices(t *testing.T) {
	dir := t.TempDir()
	c := open(t, dir)
	if want := filepath.Join(dir, "data", "life", "life.db"); c.Cfg.DBPath != want {
		t.Errorf("db %s, want %s", c.Cfg.DBPath, want)
	}
	if c.Items.DefaultNotebook != "inbox" || c.Flow.Program != "test" || c.Flow.Device == "" {
		t.Errorf("services not wired: %+v", c.Flow)
	}
	it, _ := c.Items.NewItem(model.TypeMemo)
	it.Title = "x"
	if err := c.Items.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	if n, err := c.OutboxSeq(ctx); err != nil || n == 0 {
		t.Errorf("outbox seq %d %v", n, err)
	}
	if c.LockPath() != c.Cfg.DBPath+".lock" {
		t.Error(c.LockPath())
	}
}

func TestServerURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://life.example/":    "https://life.example",
		"https://life.example:443": "https://life.example:443",
		"http://life.example":      "",
		"life.example":             "",
		"":                         "",
	} {
		got, err := ServerURL(raw)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("%q: %q %v", raw, got, err)
		}
	}
}

// pairServer answers POST /api/v1/pair like lifed for one code.
func pairServer(t *testing.T, code, epoch string) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req syncapi.PairRequest
		if r.URL.Path != syncapi.PathPair || json.NewDecoder(r.Body).Decode(&req) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if req.Code != code {
			http.Error(w, `{"error":"invalid pairing code"}`, http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(syncapi.PairResponse{DeviceID: "DEV-" + req.Name, Token: "tok-" + req.Name, Epoch: epoch})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestLoginLogout(t *testing.T) {
	lsync.MockKeyring()
	srv := pairServer(t, "GOOD", "E1")
	c := open(t, t.TempDir())
	auth := Auth{HTTP: srv.Client()}

	if _, err := c.Session(ctx, auth); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("session before login: %v", err)
	}
	var pe *PairError
	if _, err := c.Login(ctx, Login{ServerURL: srv.URL, Code: "BAD", Name: "desk", KeepToken: true}, auth); !errors.As(err, &pe) {
		t.Fatalf("bad code: %v", err)
	}
	// A stale epoch and cursor from an earlier server are cleared.
	c.DB.SetSyncState(ctx, store.StateEpoch, "OLD")
	c.DB.SetSyncState(ctx, store.StateCursor, "42")
	if err := c.SetLocalOnly(ctx, true); err != nil {
		t.Fatal(err)
	}
	resp, err := c.Login(ctx, Login{ServerURL: srv.URL, Code: "GOOD", Name: "desk", KeepToken: true}, auth)
	if err != nil || resp.DeviceID != "DEV-desk" {
		t.Fatalf("login: %+v %v", resp, err)
	}
	if cur, _ := c.DB.SyncState(ctx, store.StateCursor); cur != "" {
		t.Errorf("cursor kept: %q", cur)
	}
	s, err := c.Session(ctx, auth)
	if err != nil || s.URL != srv.URL || s.DeviceID != "DEV-desk" || s.DeviceName != "desk" || s.Transport.Token != "tok-desk" {
		t.Fatalf("session %+v %v", s, err)
	}
	if c.Flow.DeviceID != "DEV-desk" {
		t.Error("flow device not updated")
	}
	// Pairing ends "This device only"; a paired device cannot take it up.
	if on, _ := c.LocalOnly(ctx); on {
		t.Error("local-only kept after pairing")
	}
	if err := c.SetLocalOnly(ctx, true); err == nil {
		t.Error("local-only accepted on a paired device")
	}
	// $LIFE_TOKEN wins over the keyring.
	if s, _ := c.Session(ctx, Auth{Token: "env-token"}); s.Transport.Token != "env-token" {
		t.Error("Auth.Token ignored")
	}
	var pee *PairedElsewhereError
	if _, err := c.Login(ctx, Login{ServerURL: "https://other.example", Code: "GOOD"}, auth); !errors.As(err, &pee) || pee.URL != srv.URL {
		t.Fatalf("second server: %v", err)
	}

	server, _, err := c.Logout(ctx, auth)
	if err != nil || server != srv.URL {
		t.Fatalf("logout %q %v", server, err)
	}
	if _, err := c.Session(ctx, auth); !errors.Is(err, ErrNotLoggedIn) {
		t.Errorf("session after logout: %v", err)
	}
	if _, err := (lsync.Keyring{}).Get(srv.URL); err == nil {
		t.Error("token kept in the keyring")
	}
	if server, _, err := c.Logout(ctx, auth); server != "" || err != nil {
		t.Errorf("second logout %q %v", server, err)
	}
}

func TestLoginWithoutKeepingToken(t *testing.T) {
	lsync.MockKeyring()
	srv := pairServer(t, "GOOD", "E1")
	c := open(t, t.TempDir())
	resp, err := c.Login(ctx, Login{ServerURL: srv.URL, Code: "GOOD", Name: "box"}, Auth{HTTP: srv.Client()})
	if err != nil || resp.Token != "tok-box" {
		t.Fatalf("%+v %v", resp, err)
	}
	if _, err := (lsync.Keyring{}).Get(srv.URL); err == nil {
		t.Error("token stored")
	}
}

func TestSyncLock(t *testing.T) {
	c := open(t, t.TempDir())
	l, err := lsync.TryLock(c.LockPath()) // another process syncing
	if err != nil {
		t.Fatal(err)
	}
	defer l.Unlock()
	s := &Session{Transport: &lsync.HTTP{BaseURL: "https://unused.invalid"}}
	if _, err := c.Sync(ctx, s, false); !errors.Is(err, lsync.ErrLocked) {
		t.Fatalf("err = %v, want ErrLocked", err)
	}
}

func TestStatusAndConflicts(t *testing.T) {
	c := open(t, t.TempDir())
	st, err := c.Status(ctx)
	if err != nil || st.Server != "" || st.Pending != 0 || st.Rejected == nil {
		t.Fatalf("%+v %v", st, err)
	}
	it, _ := c.Items.NewItem(model.TypeNote)
	it.Title = "Shopping"
	if err := c.Items.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := c.DB.Update(ctx, func(tx *store.Tx) error {
		id, err = tx.AddConflict(model.EntityItem, it.ID, map[string]any{"fields": []map[string]any{{"field": "title"}}}, "DEV")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	cp, _ := c.Items.NewItem(model.TypeNote)
	cp.Title, cp.Tags = "Shopping (conflict)", []string{"conflict"}
	if err := c.Items.Save(ctx, cp, ""); err != nil {
		t.Fatal(err)
	}

	st, _ = c.Status(ctx)
	if st.Pending != 3 || st.OpenConflicts != 1 { // the inbox notebook and two items

		t.Errorf("status %+v", st)
	}
	cs, err := c.Conflicts(ctx, false)
	if err != nil || len(cs) != 2 || cs[0].Kind != ConflictField || cs[0].Title != "Shopping" ||
		len(cs[0].Fields) != 1 || cs[1].Kind != ConflictCopy || cs[1].ObjectID != cp.ID {
		t.Fatalf("conflicts %+v %v", cs, err)
	}
	got, err := c.FindConflict(ctx, id[:8])
	if err != nil || got.ID != id {
		t.Fatalf("find %+v %v", got, err)
	}
	if _, err := c.FindConflict(ctx, cp.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a conflict copy is not a field conflict: %v", err)
	}
	if err := c.DB.ResolveConflict(ctx, id); err != nil {
		t.Fatal(err)
	}
	if cs, _ := c.Conflicts(ctx, false); len(cs) != 1 {
		t.Errorf("resolved conflict listed: %+v", cs)
	}
	if cs, _ := c.Conflicts(ctx, true); len(cs) != 2 {
		t.Errorf("all: %+v", cs)
	}
}

func TestFindConflictAmbiguous(t *testing.T) {
	c := open(t, t.TempDir())
	it, _ := c.Items.NewItem(model.TypeNote)
	it.Title = "x"
	c.Items.Save(ctx, it, "")
	for range 2 {
		c.DB.Update(ctx, func(tx *store.Tx) error {
			_, err := tx.AddConflict(model.EntityItem, it.ID, map[string]any{}, "DEV")
			return err
		})
	}
	var ae *AmbiguousConflictError
	if _, err := c.FindConflict(ctx, ""); !errors.As(err, &ae) || ae.N != 2 {
		t.Fatalf("err = %v", err)
	}
}

func TestOpenZone(t *testing.T) {
	system := dav.LocalZone("")
	cases := []struct {
		name, configured, device string
		want                     string
		fixed                    bool
	}{
		{"config wins", "Europe/Brussels", "Asia/Tokyo", "Europe/Brussels", true},
		{"device when no config", "", "Asia/Tokyo", "Asia/Tokyo", false},
		{"unknown device: the system's", "", "Nowhere/At_All", system, false},
		{"neither: the system's", "", "", system, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l, fixed := openZone(c.configured, c.device)
			if l.Name() != c.want || fixed != c.fixed {
				t.Fatalf("openZone(%q, %q) = %q, %v; want %q, %v", c.configured, c.device, l.Name(), fixed, c.want, c.fixed)
			}
		})
	}
}

func TestSetZone(t *testing.T) {
	dir := t.TempDir()
	env := map[string]string{"HOME": dir}
	cfg, err := config.Load(config.Options{Getenv: func(k string) string { return env[k] }, GOOS: runtime.GOOS, Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	c, err := Open(ctx, cfg, Options{Program: "test", Zone: "Europe/Brussels"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if got := filepath.ToSlash(cfg.DBPath); got != filepath.ToSlash(filepath.Join(dir, "data", "life.db")) {
		t.Fatalf("database at %s, want it under the root", got)
	}
	if c.Location().String() != "Europe/Brussels" || c.Dav.ZoneName() != "Europe/Brussels" {
		t.Fatalf("zone = %s, want the device's", c.Location())
	}
	if changed, err := c.SetZone("Europe/Brussels"); changed || err != nil {
		t.Fatalf("same zone: changed=%v err=%v", changed, err)
	}
	if _, err := c.SetZone("Nowhere/At_All"); err == nil || c.Dav.ZoneName() != "Europe/Brussels" {
		t.Fatalf("unknown zone: err=%v, zone %s", err, c.Dav.ZoneName())
	}
	if changed, err := c.SetZone("Asia/Tokyo"); !changed || err != nil {
		t.Fatalf("new zone: changed=%v err=%v", changed, err)
	}
	if c.Location().String() != "Asia/Tokyo" || c.Dav.Options().Zone != "Asia/Tokyo" {
		t.Fatalf("services still in %s", c.Dav.Location())
	}

	// A zone named in config.toml stays.
	fixed := &Client{}
	fixed.Local, fixed.zoneFixed = openZone("Europe/Brussels", "")
	if changed, _ := fixed.SetZone("Asia/Tokyo"); changed || fixed.Location().String() != "Europe/Brussels" {
		t.Fatal("SetZone overrode the zone from config.toml")
	}
}

// Reconfigure applies a changed config.toml while the client runs.
func TestReconfigure(t *testing.T) {
	dir := t.TempDir()
	env := map[string]string{"HOME": dir}
	load := func() *config.Loaded {
		t.Helper()
		cfg, err := config.Load(config.Options{Getenv: func(k string) string { return env[k] }, GOOS: runtime.GOOS, Root: dir})
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	cfg := load()
	c, err := Open(ctx, cfg, Options{Program: "test", Zone: "Europe/Brussels"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if err := config.SetKeys(cfg.File, []config.Change{{Key: "timezone", Value: "Asia/Tokyo"},
		{Key: "editor", Value: "kak"}, {Key: "sync.attachments", Value: "all"},
		{Key: "defaults.calendar", Value: "work"}}); err != nil {
		t.Fatal(err)
	}
	if changed := c.Reconfigure(load()); !changed {
		t.Error("zone change not reported")
	}
	if c.Dav.ZoneName() != "Asia/Tokyo" || c.Flow.Editor != "kak" ||
		c.Config().Config.Sync.Attachments != "all" || !c.Engine(&Session{}).DownloadAll {
		t.Fatalf("not applied: zone %s, editor %q", c.Dav.ZoneName(), c.Flow.Editor)
	}
	d, err := c.Collections.Default(ctx, collections.Event)
	if err != nil || d.ConfigSlug != "work" {
		t.Fatalf("calendar default %+v, %v", d, err)
	}
	if c.Cfg != cfg {
		t.Error("Cfg changed: it keeps the paths the client opened with")
	}

	// The zone from the file stays; once removed, the device's comes back.
	if changed, _ := c.SetZone("America/New_York"); changed {
		t.Fatal("SetZone overrode the zone from config.toml")
	}
	if err := config.SetKeys(cfg.File, []config.Change{{Key: "timezone", Value: nil}}); err != nil {
		t.Fatal(err)
	}
	c.Reconfigure(load())
	if c.Dav.ZoneName() != "America/New_York" {
		t.Fatalf("zone %s, want the device's latest", c.Dav.ZoneName())
	}
}
