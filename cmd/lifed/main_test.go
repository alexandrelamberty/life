package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"life/core/model"
	"life/core/store"
	"life/core/syncapi"
	"life/server/auth"
)

func lifed(t *testing.T, vars map[string]string, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), args, &out, &errb, func(k string) string { return vars[k] })
	return out.String(), errb.String(), code
}

var epochRe = regexp.MustCompile(`epoch ([0-9A-Z]{26})`)

func TestMigrateCreatesAndKeepsEpoch(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "nested", "data")
	vars := map[string]string{"LIFED_DATA_DIR": dataDir, "LIFED_CONFIG": filepath.Join(t.TempDir(), "none.toml")}
	// LIFED_CONFIG points at a missing file: it was asked for, so it must exist.
	if _, errOut, code := lifed(t, vars, "migrate"); code != 1 || !strings.Contains(errOut, "none.toml") {
		t.Fatalf("missing LIFED_CONFIG: code=%d err=%q", code, errOut)
	}

	cfg := filepath.Join(t.TempDir(), "lifed.toml")
	if err := os.WriteFile(cfg, []byte("log_level = \"warn\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	vars["LIFED_CONFIG"] = cfg
	out1, errOut, code := lifed(t, vars, "migrate")
	if code != 0 {
		t.Fatalf("migrate: code=%d err=%s", code, errOut)
	}
	if !strings.Contains(out1, fmt.Sprintf("schema version %d", store.LatestVersion(store.RoleServer))) {
		t.Fatalf("output: %q", out1)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "lifed.db")); err != nil {
		t.Fatal(err)
	}
	out2, _, code := lifed(t, vars, "migrate", "--config", cfg)
	if code != 0 {
		t.Fatal("second migrate failed")
	}
	e1, e2 := epochRe.FindStringSubmatch(out1), epochRe.FindStringSubmatch(out2)
	if e1 == nil || e2 == nil || e1[1] != e2[1] {
		t.Fatalf("epoch changed or missing: %q / %q", out1, out2)
	}
}

func TestMigrateRejectsBadConfig(t *testing.T) {
	_, errOut, code := lifed(t, map[string]string{"LIFED_DATA_DIR": t.TempDir(), "LIFED_LISTEN": "0.0.0.0:5232"},
		"migrate", "--config", filepath.Join(t.TempDir(), "absent.toml"))
	if code != 1 || errOut == "" {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
}

func TestVersionAndUsage(t *testing.T) {
	out, _, code := lifed(t, nil, "version")
	if code != 0 || !strings.HasPrefix(out, "lifed dev") {
		t.Fatalf("version: code=%d out=%q", code, out)
	}
	if _, _, code := lifed(t, nil, "nope"); code != 1 {
		t.Fatalf("unknown command: code=%d", code)
	}
}

// syncBuffer is a bytes.Buffer safe for the server goroutine and the test.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestServeHealthAndShutdown(t *testing.T) {
	vars := map[string]string{"LIFED_DATA_DIR": t.TempDir(), "LIFED_LISTEN": "127.0.0.1:0"}
	ctx, cancel := context.WithCancel(context.Background())
	var out, errb syncBuffer
	done := make(chan int)
	go func() { done <- run(ctx, []string{"serve"}, &out, &errb, func(k string) string { return vars[k] }) }()

	addrRe := regexp.MustCompile(`"addr":"([^"]+)"`)
	var addr string
	deadline := time.Now().Add(5 * time.Second)
	for addr == "" && time.Now().Before(deadline) {
		if m := addrRe.FindStringSubmatch(errb.String()); m != nil {
			addr = m[1]
		}
		time.Sleep(10 * time.Millisecond)
	}
	if addr == "" {
		cancel()
		t.Fatalf("server did not start: %s", errb.String())
	}
	resp, err := http.Get("http://" + addr + syncapi.PathHealth)
	if err != nil {
		t.Fatal(err)
	}
	var h syncapi.Health
	json.NewDecoder(resp.Body).Decode(&h)
	resp.Body.Close()
	if resp.StatusCode != 200 || !model.IsID(h.Epoch) {
		t.Errorf("health: %d %+v", resp.StatusCode, h)
	}
	// /dav is mounted next to /api: it asks for credentials, and the
	// well-known URLs redirect to it.
	req, _ := http.NewRequest("PROPFIND", "http://"+addr+"/dav/", nil)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("PROPFIND /dav/: %v %v", err, resp)
	} else {
		resp.Body.Close()
	}
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if resp, err := noRedirect.Get("http://" + addr + "/.well-known/caldav"); err != nil || resp.StatusCode != http.StatusMovedPermanently {
		t.Errorf("well-known: %v %v", err, resp)
	} else {
		resp.Body.Close()
	}
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("serve exited %d: %s", code, errb.String())
		}
	case <-time.After(15 * time.Second):
		t.Fatal("serve did not shut down")
	}
	if !strings.Contains(errb.String(), `"msg":"request"`) {
		t.Errorf("no request log: %s", errb.String())
	}
}

func TestPairAndDevices(t *testing.T) {
	vars := map[string]string{"LIFED_DATA_DIR": t.TempDir()}
	out, errOut, code := lifed(t, vars, "pair")
	if code != 0 || !regexp.MustCompile(`Pairing code: [0-9A-Z]{5}-[0-9A-Z]{5}`).MatchString(out) {
		t.Fatalf("pair: code=%d out=%q err=%q", code, out, errOut)
	}
	out, _, _ = lifed(t, vars, "devices", "list")
	if !strings.Contains(out, "No devices") {
		t.Errorf("empty list: %q", out)
	}

	db, err := store.Open(context.Background(), filepath.Join(vars["LIFED_DATA_DIR"], "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	var dev *store.Device
	db.ServerUpdate(context.Background(), func(tx *store.Tx) error {
		dev, err = tx.CreateDevice("phone", "h", "app")
		return err
	})
	db.Close()

	out, _, _ = lifed(t, vars, "devices", "list")
	if !strings.Contains(out, dev.ID) || !strings.Contains(out, "phone") || !strings.Contains(out, "active") {
		t.Errorf("list: %q", out)
	}
	if out, _, code := lifed(t, vars, "devices", "revoke", dev.ID[:8]); code != 0 || !strings.Contains(out, "Revoked "+dev.ID) {
		t.Errorf("revoke: %d %q", code, out)
	}
	out, _, _ = lifed(t, vars, "devices", "list", "--json")
	var ds []store.Device
	if err := json.Unmarshal([]byte(out), &ds); err != nil || len(ds) != 1 || !ds[0].Revoked {
		t.Errorf("json: %v %q", err, out)
	}
	if _, errOut, code := lifed(t, vars, "devices", "revoke", "ZZZZ"); code != 1 || !strings.Contains(errOut, "not found") {
		t.Errorf("revoke unknown: %d %q", code, errOut)
	}
}

func TestAdminDevicesCommands(t *testing.T) {
	vars := map[string]string{"LIFED_DATA_DIR": t.TempDir()}
	out, errOut, code := lifed(t, vars, "pair", "--admin")
	if code != 0 || !regexp.MustCompile(`Pairing code \(an admin device\): [0-9A-Z]{5}-[0-9A-Z]{5}`).MatchString(out) {
		t.Fatalf("pair --admin: code=%d out=%q err=%q", code, out, errOut)
	}
	db, err := store.Open(context.Background(), filepath.Join(vars["LIFED_DATA_DIR"], "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	var dev *store.Device
	db.ServerUpdate(context.Background(), func(tx *store.Tx) error {
		dev, err = tx.CreateDevice("phone", "h", "app")
		return err
	})
	db.Close()
	if out, _, code := lifed(t, vars, "devices", "admin", dev.ID[:8]); code != 0 || !strings.Contains(out, dev.ID+" (phone) is an admin") {
		t.Errorf("admin: %d %q", code, out)
	}
	out, _, _ = lifed(t, vars, "devices", "list")
	if !regexp.MustCompile(`phone\s+app\s+\S+\s+never\s+0\s+active\s+yes`).MatchString(out) {
		t.Errorf("list: %q", out)
	}
	out, _, code = lifed(t, vars, "pair", "--qr", "--url", "https://life.example.ts.net/")
	if code != 0 || !strings.Contains(out, "▀") || !strings.Contains(out, "life login 'life://pair?code=") ||
		!strings.Contains(out, "server=https%3A%2F%2Flife.example.ts.net'") {
		t.Errorf("pair --qr: %d %q", code, out)
	}
	if _, errOut, code := lifed(t, vars, "pair", "--qr"); code != 1 || !strings.Contains(errOut, "--qr needs --url") {
		t.Errorf("pair --qr without --url: %d %q", code, errOut)
	}
	if _, errOut, code := lifed(t, vars, "pair", "--qr", "--url", "http://life.example"); code != 1 || !strings.Contains(errOut, "https") {
		t.Errorf("pair --qr --url http: %d %q", code, errOut)
	}
	if out, _, code := lifed(t, vars, "devices", "unadmin", dev.ID); code != 0 || !strings.Contains(out, "no longer an admin") {
		t.Errorf("unadmin: %d %q", code, out)
	}
	out, _, _ = lifed(t, vars, "devices", "list", "--json")
	var ds []store.Device
	if err := json.Unmarshal([]byte(out), &ds); err != nil || len(ds) != 1 || ds[0].Admin {
		t.Errorf("json: %v %q", err, out)
	}
}

func TestAddDav(t *testing.T) {
	vars := map[string]string{"LIFED_DATA_DIR": t.TempDir()}
	out, errOut, code := lifed(t, vars, "devices", "add-dav", "Pixel DAVx5")
	m := regexp.MustCompile(`\n  ([0-9a-z]{6}-[0-9a-z]{6}-[0-9a-z]{6}-[0-9a-z]{6})\n`).FindStringSubmatch(out)
	if code != 0 || m == nil {
		t.Fatalf("add-dav: code=%d out=%q err=%q", code, out, errOut)
	}
	db, err := store.Open(context.Background(), filepath.Join(vars["LIFED_DATA_DIR"], "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	d, err := db.DeviceByToken(context.Background(), auth.HashAppPassword(m[1]), "dav")
	db.Close()
	if err != nil || d.Name != "Pixel DAVx5" {
		t.Fatalf("device: %v %+v", err, d)
	}
	out, _, _ = lifed(t, vars, "devices", "list")
	if !regexp.MustCompile(`Pixel DAVx5\s+dav\s+\S+\s+never\s+-\s+active`).MatchString(out) {
		t.Errorf("list: %q", out)
	}
	if _, _, code := lifed(t, vars, "devices", "add-dav"); code != 1 {
		t.Errorf("add-dav without a name: %d", code)
	}
}

func TestImportRadicale(t *testing.T) {
	vars := map[string]string{"LIFED_DATA_DIR": t.TempDir()}
	src := filepath.Join("..", "..", "testdata", "radicale", "collection-root", "me")
	out, errOut, code := lifed(t, vars, "import", "radicale", src, "--dry-run")
	if code != 0 || !strings.Contains(out, "Dry run") || !strings.Contains(out, "Total: 6 added, 0 updated, 0 unchanged, 3 rejected.") {
		t.Fatalf("dry run: %d %q %q", code, out, errOut)
	}
	out, _, code = lifed(t, vars, "import", "radicale", src)
	if code != 0 || !strings.Contains(out, "REJECTED broken.ics") || !strings.Contains(out, "import-rejects") {
		t.Fatalf("import: %d %q", code, out)
	}
	out, _, code = lifed(t, vars, "import", "radicale", src, "--json")
	var rep struct {
		Collections []struct{ Slug, Action string }
	}
	if code != 0 || json.Unmarshal([]byte(out), &rep) != nil || len(rep.Collections) != 4 {
		t.Fatalf("json: %d %q", code, out)
	}
	if _, errOut, code := lifed(t, vars, "import", "radicale", filepath.Join(t.TempDir(), "absent")); code != 1 || errOut == "" {
		t.Errorf("missing folder: %d %q", code, errOut)
	}
}

func TestBackupsCommands(t *testing.T) {
	data := t.TempDir()
	vars := map[string]string{"LIFED_DATA_DIR": data}
	if out, errOut, code := lifed(t, vars, "backups"); code != 0 || !strings.Contains(out, "No backups in "+filepath.Join(data, "backups")) {
		t.Fatalf("empty: %d %q %q", code, out, errOut)
	}
	out, _, code := lifed(t, vars, "backups", "schedule")
	if code != 0 || !strings.Contains(out, "Schedule:   off") || !strings.Contains(out, "Keep:       14 days") {
		t.Errorf("schedule: %d %q", code, out)
	}
	dir := filepath.Join(t.TempDir(), "nas")
	out, errOut, code := lifed(t, vars, "backups", "schedule", "--at", "03:30", "--keep", "7", "--dir", dir)
	if code != 0 || !strings.Contains(out, "every day at 03:30") || !strings.Contains(out, "Directory:  "+dir) {
		t.Errorf("schedule --at: %d %q %q", code, out, errOut)
	}
	if _, errOut, code := lifed(t, vars, "backups", "schedule", "--at", "3pm"); code != 1 || !strings.Contains(errOut, "HH:MM") {
		t.Errorf("bad time: %d %q", code, errOut)
	}
	if out, errOut, code := lifed(t, vars, "backups", "now"); code != 0 || !strings.Contains(out, "Backed up to "+dir) {
		t.Fatalf("now: %d %q %q", code, out, errOut)
	}
	out, _, _ = lifed(t, vars, "backups", "list", "--json")
	var ls []struct {
		Name  string
		Epoch string
	}
	if err := json.Unmarshal([]byte(out), &ls); err != nil || len(ls) != 1 || ls[0].Epoch == "" {
		t.Errorf("list --json: %v %q", err, out)
	}
	if out, _, _ := lifed(t, vars, "backups", "schedule", "--off"); !strings.Contains(out, "Schedule:   off") {
		t.Errorf("--off: %q", out)
	}
}
