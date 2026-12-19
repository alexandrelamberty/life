package services

import (
	"testing"
	"time"

	"life/core/client"
	"life/core/shares"
)

func TestShareService(t *testing.T) {
	e := newEnv(t)
	loc, _ := time.LoadLocation("Europe/Brussels")
	c := &clock{t: time.Date(2026, 12, 7, 9, 0, 0, 0, loc)}
	app, _ := newApp(t, e, func(o *Options) { o.Now = c.now; o.Secrets = shares.Memory{} })
	disk := t.TempDir()

	if _, err := app.Shares.Save(shares.Share{Name: "disk", URL: "smb://"}, "", false); err == nil {
		t.Error("bad URL saved")
	}
	res := must[*SaveResult](t)(app.Shares.Save(shares.Share{Name: "disk", URL: disk}, "", false))
	if !res.Saved || res.HostKey != nil {
		t.Fatalf("save %+v", res)
	}
	if n := must[int](t)(app.Shares.Test("disk")); n != 0 {
		t.Errorf("test: %d entries", n)
	}
	must[*client.BackupSettings](t)(app.Backup.SetSettings(client.BackupSettings{KeepDays: 7, Share: "disk", SharePath: "laptop"}))
	ls := must[[]ShareView](t)(app.Shares.List())
	if len(ls) != 1 || ls[0].Kind != "local" || !ls[0].Backups || ls[0].NeedsPassword {
		t.Fatalf("list %+v", ls)
	}
	if st := must[*BackupState](t)(app.Backup.State()); len(st.Shares) != 1 || st.Shares[0] != "disk" {
		t.Errorf("state shares %+v", st.Shares)
	}
	// Hidden in Files: listed as such, still the backups' share.
	if err := app.Shares.SetHidden("disk", true); err != nil {
		t.Fatal(err)
	}
	if ls := must[[]ShareView](t)(app.Shares.List()); !ls[0].Hidden || !ls[0].Backups {
		t.Errorf("hidden %+v", ls)
	}

	must[*Item](t)(app.Items.Create(NewItem{Type: "memo", Title: "kept"}))
	info := must[*client.BackupInfo](t)(app.Backup.BackupNow())
	sb := must[*ShareBackups](t)(app.Backup.ShareBackups())
	if sb.Share != "disk" || len(sb.Backups) != 1 || sb.Backups[0].Name != info.Name {
		t.Fatalf("share backups %+v", sb)
	}
	later := must[*Item](t)(app.Items.Create(NewItem{Type: "memo", Title: "after"}))
	// A backup on the share: the user types its name, without the share.
	c.set(c.now().Add(time.Minute))
	if _, err := app.Backup.Restore("disk:"+info.Name, "disk"); err == nil {
		t.Error("restored without the name typed")
	}
	must[*client.RestoreResult](t)(app.Backup.Restore("disk:"+info.Name, info.Name))
	if _, err := app.Items.Get(later.ID); err == nil {
		t.Error("memo after the backup survived")
	}

	if err := app.Shares.Remove("disk"); err == nil {
		t.Error("removed the backups' share")
	}
	must[*client.BackupSettings](t)(app.Backup.SetSettings(client.BackupSettings{KeepDays: 7}))
	if err := app.Shares.Remove("disk"); err != nil {
		t.Fatal(err)
	}
	if ls := must[[]ShareView](t)(app.Shares.List()); len(ls) != 0 {
		t.Errorf("after remove %+v", ls)
	}
}
