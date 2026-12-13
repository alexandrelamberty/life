package services

import (
	"errors"
	"os"
	"testing"
	"time"

	"life/core/client"
)

func TestBackupService(t *testing.T) {
	e := newEnv(t)
	loc, _ := time.LoadLocation("Europe/Brussels")
	c := &clock{t: time.Date(2026, 12, 7, 9, 0, 0, 0, loc)}
	app, rec := newApp(t, e, func(o *Options) { o.Now = c.now })

	st := must[*BackupState](t)(app.Backup.State())
	if !st.CanRestore || st.LocalOnly || len(st.Backups) != 0 || st.Settings.At != "" || st.Settings.Dir != st.Settings.DefaultDir {
		t.Fatalf("state %+v", st)
	}
	if _, err := app.Backup.SetSettings(client.BackupSettings{At: "25:00", KeepDays: 3}); err == nil {
		t.Error("a bad time accepted")
	}
	set := must[*client.BackupSettings](t)(app.Backup.SetSettings(client.BackupSettings{At: "08:00", KeepDays: 3}))
	if set.At != "08:00" || set.KeepDays != 3 {
		t.Fatalf("settings %+v", set)
	}

	// 08:00 has passed: the loop's check makes today's backup, once.
	memo := must[*Item](t)(app.Items.Create(NewItem{Type: "memo", Title: "kept"}))
	first := must[*client.BackupInfo](t)(app.BackupIfDue(ctx))
	if first == nil {
		t.Fatal("no scheduled backup")
	}
	c.set(c.now().Add(time.Minute))
	if again := must[*client.BackupInfo](t)(app.BackupIfDue(ctx)); again != nil {
		t.Errorf("a second backup the same day: %+v", again)
	}
	c.set(c.now().Add(time.Minute))
	must[*client.BackupInfo](t)(app.Backup.BackupNow())
	if st := must[*BackupState](t)(app.Backup.State()); len(st.Backups) != 2 || st.Settings.Last == "" {
		t.Fatalf("backups %+v", st)
	}

	// The restore wants the name typed; then a later memo is gone and the
	// screens refresh.
	later := must[*Item](t)(app.Items.Create(NewItem{Type: "memo", Title: "after the backup"}))
	if _, err := app.Backup.Restore(first.Name, "yes"); err == nil {
		t.Fatal("restore without the name typed")
	}
	before := rec.count(EventDataChanged)
	c.set(c.now().Add(time.Minute))
	res := must[*client.RestoreResult](t)(app.Backup.Restore(first.Name, first.Name))
	if _, err := os.Stat(res.Kept); err != nil {
		t.Errorf("replaced database not kept: %v", err)
	}
	if _, err := app.Items.Get(later.ID); err == nil {
		t.Error("memo written after the backup survived the restore")
	}
	if _, err := app.Items.Get(memo.ID); err != nil {
		t.Errorf("memo of the backup: %v", err)
	}
	if rec.count(EventDataChanged) == before {
		t.Error("no data:changed after the restore")
	}
	// The settings are this device's, not the backup's.
	if st := must[*BackupState](t)(app.Backup.State()); st.Settings.KeepDays != 3 || len(st.Backups) != 2 {
		t.Errorf("after restore %+v", st)
	}
}

func TestLocalOnly(t *testing.T) {
	e := newEnv(t)
	app, _ := newApp(t, e, nil)
	if st := must[*SyncStatus](t)(app.Sync.Status()); st.State != StateNotPaired {
		t.Fatalf("state %q", st.State)
	}
	if err := app.Settings.SetLocalOnly(true); err != nil {
		t.Fatal(err)
	}
	if st := must[*SyncStatus](t)(app.Sync.Status()); st.State != StateLocal {
		t.Errorf("state %q", st.State)
	}
	if s := must[*Settings](t)(app.Settings.Get()); !s.LocalOnly {
		t.Error("settings: not local-only")
	}
	if res, err := app.Sync.SyncNow(false); err == nil || res.State != StateLocal {
		t.Errorf("sync now: %+v %v", res, err)
	}

	// Pairing ends it; a paired device neither takes it up nor restores.
	srv := newServer(t)
	paired, _ := newApp(t, e, srv.withServer)
	must[*SyncResult](t)(paired.Settings.Pair(srv.srv.URL, srv.code(t), "desk"))
	if s := must[*Settings](t)(paired.Settings.Get()); s.LocalOnly {
		t.Error("local-only after pairing")
	}
	if err := paired.Settings.SetLocalOnly(true); err == nil {
		t.Error("local-only on a paired device")
	}
	if st := must[*BackupState](t)(paired.Backup.State()); st.CanRestore {
		t.Error("a paired device may restore")
	}
	info := must[*client.BackupInfo](t)(paired.Backup.BackupNow())
	if _, err := paired.Backup.Restore(info.Name, info.Name); !errors.Is(err, client.ErrPairedRestore) {
		t.Errorf("restore on a paired device: %v", err)
	}
}
