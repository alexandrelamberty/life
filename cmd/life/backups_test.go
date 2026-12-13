package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"life/core/syncapi"
)

func TestBackupsAndRestore(t *testing.T) {
	c := newCLI(t)
	if out := c.ok("backups"); !strings.Contains(out, "No backups in") {
		t.Errorf("empty: %q", out)
	}
	c.ok("memo", "add", "Before")
	if _, errOut, code := c.runIn("", "backups", "now", "--due"); code != exitOK || !strings.Contains(errOut, "No backup due") {
		t.Errorf("--due without a schedule: %d %q", code, errOut)
	}
	if out := c.ok("backups", "schedule", "--at", "00:00", "--keep", "5"); !strings.Contains(out, "every day at 00:00") || !strings.Contains(out, "5 days") {
		t.Errorf("schedule: %q", out)
	}
	var info syncapi.BackupInfo
	if err := json.Unmarshal([]byte(c.ok("backups", "now", "--due", "--json")), &info); err != nil || info.Name == "" || !info.Schedule {
		t.Fatalf("now --due --json: %v %+v", err, info)
	}
	if _, errOut, _ := c.runIn("", "backups", "now", "--due"); !strings.Contains(errOut, "No backup due") {
		t.Errorf("--due twice: %q", errOut)
	}
	if out := c.ok("backups", "list"); !strings.Contains(out, info.Name) {
		t.Errorf("list: %q", out)
	}
	c.fails(exitInvalid, "backups", "schedule", "--dir", "relative/path")
	c.fails(exitUsage, "backups", "schedule", "--at", "04:00", "--off")

	c.ok("memo", "add", "After")
	c.fails(exitUsage, "restore", info.Name)
	out := c.ok("restore", info.Name, "--yes")
	if !strings.Contains(out, "Restored "+info.Name) || !strings.Contains(out, "life.db.before-restore-") {
		t.Errorf("restore: %q", out)
	}
	if list := c.ok("memo", "list"); !strings.Contains(list, "Before") || strings.Contains(list, "After") {
		t.Errorf("memos after restore: %q", list)
	}
	if out := c.ok("backups", "schedule"); !strings.Contains(out, "00:00") {
		t.Errorf("schedule not kept: %q", out)
	}
	c.fails(exitError, "restore", "20990101T000000Z", "--yes")
	c.fails(exitError, "restore", filepath.Join(t.TempDir(), "missing.db"), "--yes")
}

func TestRestoreRefusedWhenPairedCLI(t *testing.T) {
	s := newTestServer(t)
	c := s.machine(t)
	c.ok("backups", "now")
	s.login(c, "laptop")
	name := strings.Fields(c.ok("backups", "list"))[6] // the first row's name
	if e := c.fails(exitError, "restore", name, "--yes"); !strings.Contains(e, "paired with a server") {
		t.Errorf("paired: %q", e)
	}
}
