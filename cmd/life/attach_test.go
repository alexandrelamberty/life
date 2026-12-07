package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAttachCommands(t *testing.T) {
	c := newCLI(t)
	note := id(c.ok("note", "new", "Trip", "--no-edit"))
	dir := t.TempDir()
	png := filepath.Join(dir, "map.png")
	os.WriteFile(png, []byte("\x89PNG map"), 0o600)
	txt := filepath.Join(dir, "notes.txt")
	os.WriteFile(txt, []byte("plain notes"), 0o600)

	out := c.ok("note", "attach", note, png)
	if !strings.HasPrefix(out, "![map.png](attachment:") {
		t.Fatalf("attach output %q", out)
	}
	attID := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(out), "![map.png](attachment:"), ")")
	if body := c.ok("note", "show", note, "--raw"); strings.Contains(body, "attachment:") {
		t.Fatalf("body changed without --insert: %q", body)
	}
	var added []attachmentJSON
	json.Unmarshal([]byte(c.ok("note", "attach", note, txt, "--insert", "--json")), &added)
	if len(added) != 1 || added[0].MIME != "text/plain; charset=utf-8" || !added[0].Local {
		t.Fatalf("attach --json: %+v", added)
	}
	if body := c.ok("note", "show", note, "--raw"); !strings.Contains(body, "{{< attachment "+added[0].ID+" >}}") {
		t.Fatalf("--insert body: %q", body)
	}

	var list []attachmentJSON
	json.Unmarshal([]byte(c.ok("note", "attachments", note, "--json")), &list)
	if len(list) != 2 || list[0].ID != attID || list[0].Filename != "map.png" || !list[0].Local {
		t.Fatalf("attachments: %+v", list)
	}
	if table := c.ok("note", "attachments", note); !strings.Contains(table, "map.png") || !strings.Contains(table, "HERE") {
		t.Fatalf("table:\n%s", table)
	}

	// get: into a directory, to stdout, no silent overwrite.
	saveDir := t.TempDir()
	c.ok("attachment", "get", attID[:12], "-o", saveDir)
	if b, _ := os.ReadFile(filepath.Join(saveDir, "map.png")); string(b) != "\x89PNG map" {
		t.Fatalf("saved %q", b)
	}
	if got := c.ok("attachment", "get", attID, "-o", "-"); got != "\x89PNG map" {
		t.Fatalf("stdout %q", got)
	}
	c.fails(exitUsage, "attachment", "get", attID, "-o", saveDir)
	c.ok("attachment", "get", attID, "-o", saveDir, "--force")

	c.ok("attachment", "open", attID)
	if len(c.opened) != 1 || filepath.Base(c.opened[0]) != "map.png" {
		t.Fatalf("opened %v", c.opened)
	}
	if b, _ := os.ReadFile(c.opened[0]); string(b) != "\x89PNG map" {
		t.Fatalf("opened file holds %q", b)
	}

	c.fails(exitNotFound, "attachment", "get", "ZZZZZZZZ")
	c.fails(exitUsage, "note", "attach", note, filepath.Join(dir, "missing.png"))
	big := filepath.Join(dir, "big.bin")
	f, _ := os.Create(big)
	f.Truncate(51 << 20) // sparse: cheap to make
	f.Close()
	c.fails(exitInvalid, "note", "attach", note, big)

	c.fails(exitUsage, "attachment", "rm", attID)
	c.ok("attachment", "rm", attID, "--yes")
	json.Unmarshal([]byte(c.ok("note", "attachments", note, "--json")), &list)
	if len(list) != 1 {
		t.Fatalf("after rm: %+v", list)
	}

	// Deleting the item keeps its attachment; doctor points it out.
	c.ok("note", "rm", note, "--yes")
	if out := c.ok("doctor"); !strings.Contains(out, "1 belong to deleted items") {
		t.Fatalf("doctor:\n%s", out)
	}
}

func TestAttachmentDownloadedOnGet(t *testing.T) {
	s := newTestServer(t)
	a, b := s.machine(t), s.machine(t)
	s.login(a, "laptop")
	s.login(b, "desktop")
	note := id(a.ok("note", "new", "Trip", "--no-edit"))
	p := filepath.Join(t.TempDir(), "map.png")
	os.WriteFile(p, []byte("PNG map"), 0o600)
	a.ok("note", "attach", note, p) // the automatic sync uploads it
	b.ok("sync")

	var list []attachmentJSON
	json.Unmarshal([]byte(b.ok("note", "attachments", note, "--json")), &list)
	if len(list) != 1 || list[0].Local {
		t.Fatalf("on b before get: %+v", list)
	}
	if got := b.ok("attachment", "get", list[0].ID, "-o", "-"); got != "PNG map" {
		t.Fatalf("downloaded %q", got)
	}
	json.Unmarshal([]byte(b.ok("note", "attachments", note, "--json")), &list)
	if !list[0].Local {
		t.Fatal("not kept after download")
	}
}

func TestAttachmentNotHereAndNotPaired(t *testing.T) {
	c := newCLI(t)
	note := id(c.ok("note", "new", "Trip", "--no-edit"))
	p := filepath.Join(t.TempDir(), "map.png")
	os.WriteFile(p, []byte("PNG map"), 0o600)
	attID := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(c.ok("note", "attach", note, p)), "![map.png](attachment:"), ")")
	blobsDir := filepath.Join(c.home, ".local", "share", "life", "blobs")
	if err := os.RemoveAll(blobsDir); err != nil {
		t.Fatal(err)
	}
	if errOut := c.fails(exitError, "attachment", "get", attID, "-o", "-"); !strings.Contains(errOut, "not paired") {
		t.Fatalf("stderr %q", errOut)
	}
}

// life sync reports the files it sent and, with sync.attachments = "all",
// the files it fetched.
func TestSyncReportsAttachmentFiles(t *testing.T) {
	s := newTestServer(t)
	a, b := s.machine(t), s.machine(t)
	dir := filepath.Join(b.vars["XDG_CONFIG_HOME"], "life")
	os.MkdirAll(dir, 0o700)
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[sync]\nattachments = \"all\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.login(a, "laptop")
	s.login(b, "desktop")
	note := id(a.ok("note", "new", "Trip", "--no-edit"))
	p := filepath.Join(t.TempDir(), "map.png")
	os.WriteFile(p, []byte("PNG map"), 0o600)
	a.ok("note", "attach", note, p, "--no-sync")
	if out := a.ok("sync"); !strings.Contains(out, "1 attachment files uploaded") {
		t.Fatalf("a sync: %q", out)
	}
	if out := b.ok("sync"); !strings.Contains(out, "1 attachment files downloaded") {
		t.Fatalf("b sync: %q", out)
	}
	var list []attachmentJSON
	json.Unmarshal([]byte(b.ok("note", "attachments", note, "--json")), &list)
	if len(list) != 1 || !list[0].Local {
		t.Fatalf("on b: %+v", list)
	}
}

func TestDoctorFindsReferencesToDeletedAttachments(t *testing.T) {
	c := newCLI(t)
	note := id(c.ok("note", "new", "Talk", "--no-edit"))
	mp3 := filepath.Join(t.TempDir(), "talk.mp3")
	os.WriteFile(mp3, []byte("ID3 talk"), 0o600)
	var added []attachmentJSON
	json.Unmarshal([]byte(c.ok("note", "attach", note, mp3, "--insert", "--json")), &added)
	if len(added) != 1 {
		t.Fatalf("attach: %+v", added)
	}
	if out := c.ok("doctor"); !strings.Contains(out, "every attachment the items name exists") {
		t.Fatalf("doctor before rm:\n%s", out)
	}

	// The shortcode stays in the body when its attachment is deleted.
	c.ok("attachment", "rm", added[0].ID, "--yes")
	out := c.ok("doctor")
	if !strings.Contains(out, `1 item names attachments that no longer exist: note `+shortID(note)+` "Talk" (`+shortID(added[0].ID)+`)`) {
		t.Fatalf("doctor after rm:\n%s", out)
	}
}
