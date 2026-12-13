package main

import (
	"archive/tar"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"life/core/blobs"
	"life/core/store"
	"life/core/syncapi"
	"life/server/backup"
	"life/server/config"
	"life/server/live"
)

// newLiveTestServer is newTestServer with backups and live restores, as
// lifed serve runs it.
func newLiveTestServer(t *testing.T) *testServer {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	db, err := store.Open(context.Background(), cfg.DBPath(), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	bs := blobs.New(cfg.BlobDir(), 0)
	lv := live.New(&cfg, db, bs, &backup.Manager{DB: db, Blobs: bs, Cfg: &cfg}, nil)
	t.Cleanup(func() { lv.Close() })
	srv := httptest.NewTLSServer(lv)
	t.Cleanup(srv.Close)
	return &testServer{t: t, db: db, srv: srv}
}

func TestServerBackupsCommands(t *testing.T) {
	s := newLiveTestServer(t)
	admin, phone := s.machine(t), s.machine(t)
	for _, m := range []struct {
		c    *cli
		code string
		name string
	}{{admin, s.adminCode(), "desktop"}, {phone, s.code(), "phone"}} {
		out, errOut, exit := m.c.runIn("", "login", s.srv.URL, "--code", m.code, "--name", m.name, "--print-token", "--no-sync")
		if exit != exitOK {
			t.Fatalf("%s login: %d %q", m.name, exit, errOut)
		}
		m.c.vars["LIFE_TOKEN"] = strings.TrimSpace(out)
	}

	if e := phone.fails(exitError, "server", "backups"); !strings.Contains(e, "not an admin") {
		t.Errorf("not an admin: %q", e)
	}
	if out := admin.ok("server", "backups"); !strings.Contains(out, "No backups in") {
		t.Errorf("empty list: %q", out)
	}
	var info syncapi.BackupInfo
	if err := json.Unmarshal([]byte(admin.ok("server", "backups", "now", "--json")), &info); err != nil || info.Name == "" {
		t.Fatalf("now --json: %v %+v", err, info)
	}
	if out := admin.ok("server", "backups", "list"); !strings.Contains(out, info.Name) {
		t.Errorf("list: %q", out)
	}
	if out := admin.ok("server", "backups", "schedule", "--at", "04:15", "--keep", "5"); !strings.Contains(out, "every day at 04:15") ||
		!strings.Contains(out, "5 days") {
		t.Errorf("schedule: %q", out)
	}
	if e := admin.fails(exitError, "server", "backups", "schedule", "--at", "25:00"); !strings.Contains(e, "25:00") {
		t.Errorf("bad time: %q", e)
	}

	tarFile := filepath.Join(t.TempDir(), "b.tar")
	admin.ok("server", "backups", "download", info.Name, "-o", tarFile)
	f, err := os.Open(tarFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	found := false
	for tr := tar.NewReader(f); ; {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		found = found || h.Name == info.Name+"/lifed.db"
	}
	if !found {
		t.Error("downloaded tar lacks the database")
	}
	admin.fails(exitError, "server", "backups", "download", "20990101T000000Z", "-o", tarFile+"2")

	before, _ := s.db.Epoch(context.Background())
	admin.fails(exitUsage, "server", "backups", "restore", info.Name)
	out := admin.ok("server", "backups", "restore", info.Name, "--yes")
	if !strings.Contains(out, "Restored "+info.Name+", new epoch") || strings.Contains(out, before) {
		t.Errorf("restore: %q", out)
	}
	// The devices are kept: both still work, and sync on the new epoch.
	admin.ok("sync")
	phone.ok("sync")
	if out := admin.ok("server", "backups"); !strings.Contains(out, "Restored "+info.Name) {
		t.Errorf("list after restore: %q", out)
	}
}
