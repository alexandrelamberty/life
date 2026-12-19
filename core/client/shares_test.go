package client

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/webdav"

	"life/core/backups"
	"life/core/shares"
)

// davServer is a WebDAV server for user me, password secret, with a life
// folder.
func davServer(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	os.Mkdir(dir+"/life", 0o700)
	h := &webdav.Handler{FileSystem: webdav.Dir(dir), LockSystem: webdav.NewMemLS()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "me" || p != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(plainWriter{w}, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/life"
}

func TestShares(t *testing.T) {
	c := open(t, t.TempDir())
	sec := shares.Memory{}
	c.Secrets = sec
	disk := t.TempDir()
	os.WriteFile(disk+"/hello.txt", []byte("hi"), 0o600)

	if _, err := c.SaveShare(ctx, shares.Share{Name: "Bad Name", URL: disk}, "", false); !errors.Is(err, shares.ErrInvalid) {
		t.Errorf("bad name: %v", err)
	}
	ents, err := c.SaveShare(ctx, shares.Share{Name: "disk", URL: disk}, "", false)
	if err != nil || len(ents) != 1 || ents[0].Name != "hello.txt" {
		t.Fatalf("save: %+v %v", ents, err)
	}
	if _, err := c.SaveShare(ctx, shares.Share{Name: "disk", URL: disk}, "", false); err == nil {
		t.Error("a second share by one name")
	}

	url := davServer(t)
	if _, err := c.SaveShare(ctx, shares.Share{Name: "nas", URL: url, User: "me"}, "wrong", false); err == nil {
		t.Error("wrong password saved")
	}
	if _, err := c.Share(ctx, "nas"); !errors.Is(err, ErrNoShare) {
		t.Errorf("a failed share kept: %v", err)
	}
	if _, err := c.SaveShare(ctx, shares.Share{Name: "nas", URL: url, User: "me"}, "secret", false); err != nil {
		t.Fatal(err)
	}
	if sec["nas"] != "secret" {
		t.Errorf("password not kept: %v", sec)
	}
	// Saving again without a password keeps the one kept.
	if _, err := c.SaveShare(ctx, shares.Share{Name: "nas", URL: url, User: "me"}, "", true); err != nil {
		t.Errorf("replace keeping the password: %v", err)
	}
	all, err := c.Shares(ctx)
	if err != nil || len(all) != 2 || all[0].Name != "disk" || all[1].Name != "nas" || all[1].User != "me" || all[1].Hidden {
		t.Fatalf("shares %+v %v", all, err)
	}
	// Hidden in Files: set apart, kept when the share is saved again.
	if err := c.SetShareHidden(ctx, "nas", true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SaveShare(ctx, shares.Share{Name: "nas", URL: url, User: "me"}, "", true); err != nil {
		t.Fatal(err)
	}
	if sh, err := c.Share(ctx, "nas"); err != nil || !sh.Hidden || sh.User != "me" {
		t.Errorf("hidden after saving again: %+v %v", sh, err)
	}
	if err := c.SetShareHidden(ctx, "nas", false); err != nil {
		t.Fatal(err)
	}
	if sh, _ := c.Share(ctx, "nas"); sh.Hidden {
		t.Errorf("still hidden: %+v", sh)
	}
	if err := c.SetShareHidden(ctx, "nobody", true); !errors.Is(err, ErrNoShare) {
		t.Errorf("unknown share: %v", err)
	}
	f, err := c.OpenShare(ctx, "nas")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()

	// The backups go to the share too; the share keeps its own copy.
	now := time.Date(2026, 12, 13, 21, 0, 0, 0, time.UTC)
	if _, err := c.SetBackupSettings(ctx, BackupSettings{KeepDays: 7, Share: "nobody"}); !errors.Is(err, backups.ErrSettings) {
		t.Errorf("unknown share: %v", err)
	}
	s, err := c.SetBackupSettings(ctx, BackupSettings{KeepDays: 7, Share: "nas", SharePath: "laptop/"})
	if err != nil || s.Share != "nas" || s.SharePath != "laptop" {
		t.Fatalf("settings %+v %v", s, err)
	}
	kept := memo(t, c, "On the share")
	if _, err := c.Items.Attach(ctx, kept, "a.txt", strings.NewReader("attached"), false); err != nil {
		t.Fatal(err)
	}
	info, err := c.Backup(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	remote, err := c.ShareBackups(ctx)
	if err != nil || len(remote) != 1 || remote[0].Name != info.Name {
		t.Fatalf("share backups %+v %v", remote, err)
	}
	if err := c.RemoveShare(ctx, "nas"); err == nil {
		t.Error("removed the backups' share")
	}

	// A copy that fails is reported, and the backup is kept here.
	sec["nas"] = "wrong"
	if info, err := c.Backup(ctx, now.Add(time.Minute)); info == nil || err == nil || !strings.Contains(err.Error(), "copy to share nas") {
		t.Errorf("failed copy: %+v %v", info, err)
	}
	sec["nas"] = "secret"

	// Another device restores the backup from the share.
	d := open(t, t.TempDir())
	d.Secrets = shares.Memory{}
	if _, err := d.SaveShare(ctx, shares.Share{Name: "nas", URL: url, User: "me"}, "secret", false); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SetBackupSettings(ctx, BackupSettings{KeepDays: 7, Share: "nas", SharePath: "laptop"}); err != nil {
		t.Fatal(err)
	}
	res, err := d.Restore(ctx, "nas:"+info.Name, false, now.Add(time.Hour))
	if err != nil || res.Name != info.Name || res.Files != 1 {
		t.Fatalf("restore from the share: %+v %v", res, err)
	}
	if _, err := d.Items.Get(ctx, kept); err != nil {
		t.Errorf("memo of the backup: %v", err)
	}
	if local, _ := d.Backups(ctx); len(local) != 1 {
		t.Errorf("the pulled backup is not in the folder: %+v", local)
	}
	// d keeps its own shares, not the backup's (c's disk).
	if ls, _ := d.Shares(ctx); len(ls) != 1 || ls[0].Name != "nas" {
		t.Errorf("shares after restore: %+v", ls)
	}

	// Without a share for the backups it can be removed.
	if _, err := c.SetBackupSettings(ctx, BackupSettings{KeepDays: 7}); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveShare(ctx, "nas"); err != nil {
		t.Fatal(err)
	}
	if _, ok := sec["nas"]; ok {
		t.Error("password kept")
	}
	if err := c.RemoveShare(ctx, "nas"); !errors.Is(err, ErrNoShare) {
		t.Errorf("removed twice: %v", err)
	}
}

// plainWriter hides the response's ReadFrom, so the test server writes a
// file with Write rather than sendfile: on Windows Go's sendfile races with
// the connection's background read (the race detector stops the test).
type plainWriter struct{ http.ResponseWriter }
