package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"life/core/backups"
	"life/core/model"
	"life/core/store"
)

func memo(t *testing.T, c *Client, title string) string {
	t.Helper()
	it, _ := c.Items.NewItem(model.TypeMemo)
	it.Title = title
	if err := c.Items.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	return it.ID
}

func TestBackupAndRestore(t *testing.T) {
	dir := t.TempDir()
	c := open(t, dir)
	other := open(t, dir) // the app on the same database
	now := time.Date(2026, 12, 13, 21, 0, 0, 0, time.UTC)

	s, err := c.BackupSettings(ctx)
	if err != nil || s.Dir != c.DefaultBackupDir() || s.KeepDays != backups.DefaultKeepDays || s.At != "" {
		t.Fatalf("defaults %+v %v", s, err)
	}
	for _, bad := range []BackupSettings{{Dir: "rel", KeepDays: 1}, {Dir: c.Blobs.Dir(), KeepDays: 1}, {At: "25:00", KeepDays: 1}} {
		if _, err := c.SetBackupSettings(ctx, bad); !errors.Is(err, backups.ErrSettings) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	s.At, s.KeepDays = "03:00", 7
	if s, err = c.SetBackupSettings(ctx, s); err != nil || s.At != "03:00" {
		t.Fatalf("set %+v %v", s, err)
	}

	kept := memo(t, c, "Kept")
	att, err := c.Items.Attach(ctx, kept, "a.txt", strings.NewReader("hello"), false)
	if err != nil {
		t.Fatal(err)
	}
	info, err := c.Backup(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if info.Blobs != 1 || info.Device == "" {
		t.Errorf("info %+v", info)
	}
	if all, _ := c.Backups(ctx); len(all) != 1 {
		t.Errorf("backups %v", all)
	}

	// After the backup: another memo, other settings, the file lost.
	gone := memo(t, c, "Gone")
	s.KeepDays = 30
	c.SetBackupSettings(ctx, s)
	c.DB.SetSettings(ctx, map[string]string{SettingLocalOnly: "1"})
	os.Remove(c.Blobs.Path(att.SHA256))

	res, err := c.Restore(ctx, info.Name, false, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if res.Name != info.Name || res.Files != 1 || !strings.Contains(res.Kept, "life.db.before-restore-20261213T220000Z") {
		t.Errorf("result %+v", res)
	}
	for name, cl := range map[string]*Client{"restoring": c, "other": other} {
		if _, err := cl.DB.Item(ctx, kept); err != nil {
			t.Errorf("%s: memo from the backup: %v", name, err)
		}
		if _, err := cl.DB.Item(ctx, gone); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s: memo made after the backup: %v", name, err)
		}
	}
	if s, _ := c.BackupSettings(ctx); s.KeepDays != 30 || s.Last != info.Name {
		t.Errorf("settings not kept: %+v", s)
	}
	if v, _ := c.DB.Setting(ctx, SettingLocalOnly); v != "1" {
		t.Error("This device only not kept")
	}
	if ok, _ := c.Blobs.Has(att.SHA256); !ok {
		t.Error("attachment file not copied back")
	}
	if _, err := os.Stat(res.Kept); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(c.Cfg.DBPath + ".restoring"); !errors.Is(err, os.ErrNotExist) {
		t.Error("staged copy left")
	}
	// Writes after the restore, by both.
	memo(t, other, "After")
	memo(t, c, "After too")
	fresh := open(t, dir)
	if rs, err := fresh.DB.CheckSQLite(ctx); err != nil || !rs[0].OK {
		t.Errorf("check: %+v %v", rs, err)
	}
	// The replaced database can be restored back, as a file.
	if _, err := c.Restore(ctx, res.Kept, false, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DB.Item(ctx, gone); err != nil {
		t.Errorf("memo from the kept database: %v", err)
	}
	if _, err := c.Restore(ctx, "20990101T000000Z", false, now); err == nil {
		t.Error("unknown backup restored")
	}
}

func TestRestoreRefusedWhenPaired(t *testing.T) {
	c := open(t, t.TempDir())
	info, err := c.Backup(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c.DB.SetSyncState(ctx, store.StateServerURL, "https://lifed.example")
	if _, err := c.Restore(ctx, info.Name, false, time.Now()); !errors.Is(err, ErrPairedRestore) {
		t.Errorf("paired: %v", err)
	}
}

func TestRestoreKeepsPairingOfThisDevice(t *testing.T) {
	dir := t.TempDir()
	c := open(t, dir)
	// The backup comes from a device paired with a server.
	c.DB.Update(ctx, func(tx *store.Tx) error {
		tx.SetSyncState(store.StateServerURL, "https://lifed.example")
		tx.SetSyncState(store.StateDeviceID, "01AAAAAAAAAAAAAAAAAAAAAAAA")
		tx.SetSyncState(store.StateEpoch, "E1")
		return tx.SetSyncState(store.StateCursor, "42")
	})
	info, err := c.Backup(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c.DB.Update(ctx, func(tx *store.Tx) error {
		tx.SetSyncState(store.StateServerURL, "")
		return tx.SetSyncState(store.StateDeviceID, "")
	})
	if _, err := c.Restore(ctx, info.Name, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{store.StateServerURL: "", store.StateDeviceID: "", store.StateEpoch: "E1", store.StateCursor: "42"} {
		if v, _ := c.DB.SyncState(ctx, k); v != want {
			t.Errorf("%s = %q, want %q", k, v, want)
		}
	}
}

func TestBackupIfDue(t *testing.T) {
	c := open(t, t.TempDir())
	day := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	if info, err := c.BackupIfDue(ctx, day.Add(9*time.Hour)); info != nil || err != nil {
		t.Errorf("no schedule: %v %v", info, err)
	}
	s, _ := c.BackupSettings(ctx)
	s.At = "03:00"
	c.SetBackupSettings(ctx, s)
	if info, _ := c.BackupIfDue(ctx, day.Add(2*time.Hour)); info != nil {
		t.Error("before the time")
	}
	info, err := c.BackupIfDue(ctx, day.Add(3*time.Hour))
	if err != nil || info == nil || !info.Schedule {
		t.Fatalf("due: %v %v", info, err)
	}
	if again, _ := c.BackupIfDue(ctx, day.Add(5*time.Hour)); again != nil {
		t.Error("twice a day")
	}
	// A failure is kept as the last error.
	s, _ = c.BackupSettings(ctx)
	blocker := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocker, nil, 0o600)
	c.DB.SetSettings(ctx, map[string]string{SettingBackupDir: filepath.Join(blocker, "sub")})
	if _, err := c.BackupIfDue(ctx, day.Add(27*time.Hour)); err == nil {
		t.Error("backup into a file succeeded")
	}
	if s, _ := c.BackupSettings(ctx); s.LastError == "" {
		t.Error("no last error")
	}
}
