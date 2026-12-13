package services

import (
	"archive/tar"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"life/core/blobs"
	"life/core/store"
	lsync "life/core/sync"
	"life/core/syncapi"
	"life/server/backup"
	"life/server/config"
	"life/server/live"
)

// newLiveServer is newServer as lifed serve runs it: with backups and
// restores.
func newLiveServer(t *testing.T) *server {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	db, err := store.Open(ctx, cfg.DBPath(), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	bs := blobs.New(cfg.BlobDir(), 0)
	lv := live.New(&cfg, db, bs, &backup.Manager{DB: db, Blobs: bs, Cfg: &cfg}, nil)
	t.Cleanup(func() { lv.Close() })
	srv := httptest.NewTLSServer(lv)
	t.Cleanup(srv.Close)
	return &server{db: db, srv: srv}
}

func TestServerBackups(t *testing.T) {
	srv := newLiveServer(t)
	desk, plain := srv.ownApp(t), srv.ownApp(t)
	if _, err := desk.Server.Backups(); err == nil || !strings.Contains(err.Error(), "not paired") {
		t.Errorf("unpaired: %v", err)
	}
	must[*SyncResult](t)(desk.Settings.Pair(srv.srv.URL, srv.adminCode(t), "desk"))
	must[*SyncResult](t)(plain.Settings.Pair(srv.srv.URL, srv.code(t), "plain"))
	if _, err := plain.Server.Backups(); !errors.Is(err, lsync.ErrNotAdmin) {
		t.Errorf("not an admin: %v", err)
	}

	b := must[*ServerBackups](t)(desk.Server.Backups())
	if len(b.Backups) != 0 || b.Restore != nil || b.Swapping || b.Settings.KeepDays == 0 {
		t.Errorf("empty: %+v", b)
	}
	set := b.Settings
	set.At = "02:45"
	if got := must[*syncapi.BackupSettings](t)(desk.Server.SetSettings(set)); got.At != "02:45" {
		t.Errorf("settings: %+v", got)
	}
	set.Dir = "relative"
	if _, err := desk.Server.SetSettings(set); err == nil {
		t.Error("relative folder accepted")
	}
	info := must[*syncapi.BackupInfo](t)(desk.Server.BackupNow())

	dest := filepath.Join(t.TempDir(), "b.tar")
	if err := desk.Server.SaveBackup(info.Name, dest); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(dest)
	h, err := tar.NewReader(f).Next()
	f.Close()
	if err != nil || !strings.HasPrefix(h.Name, info.Name+"/") {
		t.Errorf("tar: %v %v", h, err)
	}
	if err := desk.Server.SaveBackup("20990101T000000Z", dest+"2"); err == nil {
		t.Error("unknown backup saved")
	}
	if _, err := os.Stat(dest + "2.partial"); !errors.Is(err, os.ErrNotExist) {
		t.Error("partial download left")
	}

	if _, err := desk.Server.Restore(info.Name, "wrong"); err == nil {
		t.Error("restore without the typed name")
	}
	started := must[*ServerBackups](t)(desk.Server.Restore(info.Name, info.Name))
	if started.Restore == nil || started.Restore.Name != info.Name {
		t.Fatalf("restore: %+v", started.Restore)
	}
	var st *syncapi.RestoreStatus
	for deadline := time.Now().Add(20 * time.Second); st == nil && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		b := must[*ServerBackups](t)(desk.Server.Backups())
		if !b.Swapping && b.Restore.State != syncapi.RestoreRunning {
			st = b.Restore
		}
	}
	if st == nil || st.State != syncapi.RestoreDone {
		t.Fatalf("restore status %+v", st)
	}
	// The app syncs on the new epoch, still paired.
	if r := must[*SyncResult](t)(desk.Sync.SyncNow(false)); r == nil {
		t.Error("no sync result")
	}
}
