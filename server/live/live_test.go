package live

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"life/core/blobs"
	"life/core/model"
	"life/core/store"
	"life/core/syncapi"
	"life/server/auth"
	"life/server/backup"
	"life/server/config"
)

var ctx = context.Background()

type env struct {
	t     *testing.T
	lv    *Server
	srv   *httptest.Server
	admin string // token of an admin device
	plain string // token of a device that is not
}

func newEnv(t *testing.T) *env {
	t.Helper()
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	db, err := store.Open(ctx, cfg.DBPath(), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	bs := blobs.New(cfg.BlobDir(), 0)
	bm := &backup.Manager{DB: db, Blobs: bs, Cfg: &cfg}
	e := &env{t: t, lv: New(&cfg, db, bs, bm, nil)}
	t.Cleanup(func() { e.lv.Close() })
	e.srv = httptest.NewServer(e.lv)
	t.Cleanup(e.srv.Close)
	var admin *store.Device
	e.admin, admin = e.device("desktop")
	if _, err := db.SetDeviceAdmin(ctx, admin.ID, true); err != nil {
		t.Fatal(err)
	}
	e.plain, _ = e.device("phone")
	return e
}

func (e *env) device(name string) (string, *store.Device) {
	e.t.Helper()
	tok, hash := auth.NewToken()
	var d *store.Device
	if err := e.lv.Do(func(db *store.DB) error {
		return db.ServerUpdate(ctx, func(tx *store.Tx) error {
			var err error
			d, err = tx.CreateDevice(name, hash, "app")
			return err
		})
	}); err != nil {
		e.t.Fatal(err)
	}
	return tok, d
}

func (e *env) do(token, method, path string, in, out any) int {
	e.t.Helper()
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, body)
	req.Header.Set(syncapi.ProtocolHeader, "1")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil && resp.StatusCode < 300 {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			e.t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return resp.StatusCode
}

func (e *env) note(title string) string {
	e.t.Helper()
	nb := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: model.NewID(), DisplayName: title,
		Created: model.Now(), Updated: model.Now()}
	m, _ := model.NewMeta(model.TypeNote)
	it := &model.Item{ID: model.NewID(), Type: model.TypeNote, Title: title, CollectionID: nb.ID, Tags: []string{},
		Links: []model.Ref{}, Meta: m, Extra: map[string]any{}, SchemaVer: model.SchemaVersion, Created: model.Now(), Updated: model.Now()}
	if err := e.lv.Do(func(db *store.DB) error {
		return db.ServerUpdate(ctx, func(tx *store.Tx) error {
			if err := tx.PutCollection(nb); err != nil {
				return err
			}
			return tx.PutItem(it)
		})
	}); err != nil {
		e.t.Fatal(err)
	}
	return it.ID
}

func (e *env) has(id string) bool {
	err := e.lv.Do(func(db *store.DB) error { _, err := db.Item(ctx, id); return err })
	return err == nil
}

func TestRestoreWhileServing(t *testing.T) {
	e := newEnv(t)
	kept := e.note("Before")
	var info syncapi.BackupInfo
	if c := e.do(e.admin, "POST", syncapi.PathAdminBackups, nil, &info); c != 200 {
		t.Fatalf("back up now: HTTP %d", c)
	}
	var health syncapi.Health
	e.do("", "GET", syncapi.PathHealth, nil, &health)
	gone := e.note("After")
	tablet, _ := e.device("tablet") // paired after the backup

	restorePath := syncapi.PathAdminBackups + "/" + info.Name + "/restore"
	for _, tc := range []struct {
		name  string
		token string
		path  string
		in    any
		want  int
	}{
		{"not admin", e.plain, restorePath, syncapi.RestoreRequest{Confirm: info.Name}, 403},
		{"no confirmation", e.admin, restorePath, syncapi.RestoreRequest{}, 400},
		{"wrong confirmation", e.admin, restorePath, syncapi.RestoreRequest{Confirm: "20990101T000000Z"}, 400},
		{"unknown backup", e.admin, syncapi.PathAdminBackups + "/20990101T000000Z/restore",
			syncapi.RestoreRequest{Confirm: "20990101T000000Z"}, 404},
	} {
		if c := e.do(tc.token, "POST", tc.path, tc.in, nil); c != tc.want {
			t.Errorf("%s: HTTP %d, want %d", tc.name, c, tc.want)
		}
	}

	// A client keeps asking while the restore runs: 200 or 503, nothing else.
	var stop atomic.Bool
	var wg sync.WaitGroup
	codes := map[int]int{}
	var mu sync.Mutex
	wg.Add(1)
	go func() {
		defer wg.Done()
		for !stop.Load() {
			c := e.do(tablet, "GET", syncapi.PathSelf, nil, nil)
			mu.Lock()
			codes[c]++
			mu.Unlock()
		}
	}()
	var started syncapi.Backups
	if c := e.do(e.admin, "POST", restorePath, syncapi.RestoreRequest{Confirm: info.Name}, &started); c != 202 {
		t.Fatalf("restore: HTTP %d", c)
	}
	if started.Restore == nil || started.Restore.Name != info.Name {
		t.Errorf("restore answer %+v", started.Restore)
	}
	var st *syncapi.RestoreStatus
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		var b syncapi.Backups
		if c := e.do(e.admin, "GET", syncapi.PathAdminBackups, nil, &b); c == 200 && b.Restore.State != syncapi.RestoreRunning {
			st = b.Restore
			break
		} else if c != 200 && c != 503 {
			t.Fatalf("status: HTTP %d", c)
		}
	}
	stop.Store(true)
	wg.Wait()
	if st == nil || st.State != syncapi.RestoreDone || st.Epoch == health.Epoch {
		t.Fatalf("restore status %+v", st)
	}
	for c, n := range codes {
		if c != 200 && c != 503 {
			t.Errorf("client got HTTP %d %d times", c, n)
		}
	}

	if !e.has(kept) || e.has(gone) {
		t.Errorf("after the restore: note from the backup %v, note made after it %v", e.has(kept), e.has(gone))
	}
	var self syncapi.Device
	if c := e.do(tablet, "GET", syncapi.PathSelf, nil, &self); c != 200 {
		t.Errorf("device paired after the backup: HTTP %d", c)
	}
	e.do("", "GET", syncapi.PathHealth, nil, &health)
	if health.Epoch != st.Epoch {
		t.Errorf("health epoch %s, restore says %s", health.Epoch, st.Epoch)
	}
}

func TestBackupsAPI(t *testing.T) {
	e := newEnv(t)
	e.note("One")
	settings := syncapi.PathAdminBackups + "/settings"
	var b syncapi.Backups
	if c := e.do(e.plain, "GET", syncapi.PathAdminBackups, nil, nil); c != 403 {
		t.Errorf("not admin: HTTP %d", c)
	}
	if c := e.do(e.admin, "GET", syncapi.PathAdminBackups, nil, &b); c != 200 || len(b.Backups) != 0 || b.Restore != nil {
		t.Errorf("list: HTTP %d %+v", c, b)
	}
	dir := filepath.Join(t.TempDir(), "backups")
	for _, tc := range []struct {
		name string
		in   syncapi.BackupSettings
		want int
	}{
		{"relative dir", syncapi.BackupSettings{Dir: "backups", At: "03:00", KeepDays: 7}, 422},
		{"bad time", syncapi.BackupSettings{Dir: dir, At: "25:00", KeepDays: 7}, 422},
		{"good", syncapi.BackupSettings{Dir: dir, At: "03:30", KeepDays: 7}, 200},
	} {
		if c := e.do(e.admin, "PUT", settings, tc.in, nil); c != tc.want {
			t.Errorf("%s: HTTP %d, want %d", tc.name, c, tc.want)
		}
	}
	var info syncapi.BackupInfo
	if c := e.do(e.admin, "POST", syncapi.PathAdminBackups, nil, &info); c != 200 {
		t.Fatalf("back up now: HTTP %d", c)
	}
	if _, err := os.Stat(filepath.Join(dir, info.Name, "lifed.db")); err != nil {
		t.Errorf("backup not in the chosen folder: %v", err)
	}
	e.do(e.admin, "GET", syncapi.PathAdminBackups, nil, &b)
	if b.Settings.At != "03:30" || len(b.Backups) != 1 || b.Backups[0].Name != info.Name {
		t.Errorf("list after: %+v", b)
	}

	req, _ := http.NewRequest("GET", e.srv.URL+syncapi.PathAdminBackups+"/"+info.Name+"/download", nil)
	req.Header.Set(syncapi.ProtocolHeader, "1")
	req.Header.Set("Authorization", "Bearer "+e.admin)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/x-tar" {
		t.Fatalf("download: HTTP %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	tr := tar.NewReader(resp.Body)
	found := false
	for {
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
		t.Error("download lacks the database")
	}
	if c := e.do(e.admin, "GET", syncapi.PathAdminBackups+"/20990101T000000Z/download", nil, nil); c != 404 {
		t.Errorf("unknown download: HTTP %d", c)
	}
}
