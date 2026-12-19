package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"golang.org/x/net/webdav"

	lsync "life/core/sync"
)

func TestShares(t *testing.T) {
	lsync.MockKeyring()
	c := newCLI(t)
	if out := c.ok("shares"); !strings.Contains(out, "No shares") {
		t.Errorf("empty: %q", out)
	}
	dav := t.TempDir()
	os.Mkdir(dav+"/life", 0o700)
	h := &webdav.Handler{FileSystem: webdav.Dir(dav), LockSystem: webdav.NewMemLS()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "me" || p != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(plainWriter{w}, r)
	}))
	defer srv.Close()

	c.fails(exitUsage, "shares", "add", "nas", srv.URL+"/life", "--user", "me") // no terminal, no password
	c.fails(exitInvalid, "shares", "add", "Nas", srv.URL+"/life")
	c.fails(exitInvalid, "shares", "add", "nas", "ftp://nas/x")
	if _, errOut, code := c.runIn("wrong\n", "shares", "add", "nas", srv.URL+"/life", "--user", "me", "--password-stdin"); code != exitError ||
		!strings.Contains(errOut, "password") {
		t.Errorf("wrong password: %d %q", code, errOut)
	}
	out, errOut, code := c.runIn("secret\n", "shares", "add", "nas", srv.URL+"/life", "--user", "me", "--password-stdin")
	if code != exitOK || !strings.Contains(out, "Added share nas (webdav): it answers, 0 entries") {
		t.Fatalf("add: %d %q %q", code, out, errOut)
	}
	disk := t.TempDir()
	c.ok("shares", "add", "disk", disk)
	if out := c.ok("shares", "list"); !strings.Contains(out, "disk") || !strings.Contains(out, "webdav") || !strings.Contains(out, "me") {
		t.Errorf("list: %q", out)
	}
	if out := c.ok("shares", "test", "nas"); !strings.Contains(out, "Share nas answers") {
		t.Errorf("test: %q", out)
	}
	c.fails(exitNotFound, "shares", "test", "nobody")

	// The backups are copied to the share; another home restores from it.
	c.ok("memo", "add", "On the NAS")
	if out := c.ok("backups", "schedule", "--share", "nas:laptop"); !strings.Contains(out, "Copy to:    share nas, folder laptop") {
		t.Errorf("schedule: %q", out)
	}
	c.fails(exitInvalid, "backups", "schedule", "--share", "nobody")
	if out := c.ok("backups", "now"); !strings.Contains(out, "Copied to share nas.") {
		t.Errorf("now: %q", out)
	}
	out = c.ok("backups", "--share")
	if !strings.Contains(out, "In share nas, folder laptop.") || !strings.Contains(out, "life restore nas:") {
		t.Errorf("list --share: %q", out)
	}
	name := strings.Fields(out)[6]
	if out := c.ok("shares", "ls", "nas:laptop"); !strings.Contains(out, name+"/") {
		t.Errorf("ls: %q", out)
	}
	c.fails(exitError, "shares", "rm", "nas") // the backups go there

	// Hidden in the app's Files; the backups and the CLI still use it.
	if out := c.ok("shares", "hide", "nas"); !strings.Contains(out, "Share nas is hidden in Files.") {
		t.Errorf("hide: %q", out)
	}
	if out := c.ok("shares", "list"); !strings.Contains(out, "FILES") || !strings.Contains(out, "hidden") {
		t.Errorf("list hidden: %q", out)
	}
	if out := c.ok("shares", "ls", "nas:laptop"); !strings.Contains(out, name+"/") {
		t.Errorf("ls hidden: %q", out)
	}
	c.fails(exitNotFound, "shares", "hide", "nobody")
	if out := c.ok("shares", "show", "nas"); !strings.Contains(out, "Share nas is shown in Files.") {
		t.Errorf("show: %q", out)
	}
	if out := c.ok("shares", "list"); strings.Contains(out, "hidden") {
		t.Errorf("list shown: %q", out)
	}

	d := newCLI(t)
	d.runIn("secret\n", "shares", "add", "nas", srv.URL+"/life", "--user", "me", "--password-stdin")
	d.ok("backups", "schedule", "--share", "nas:laptop")
	if out := d.ok("restore", "nas:"+name, "--yes"); !strings.Contains(out, "Restored nas:"+name) {
		t.Errorf("restore from the share: %q", out)
	}
	if out := d.ok("memo", "list"); !strings.Contains(out, "On the NAS") {
		t.Errorf("memos after restore: %q", out)
	}

	c.ok("backups", "schedule", "--no-share")
	if out := c.ok("shares", "rm", "nas"); !strings.Contains(out, "Removed share nas") {
		t.Errorf("rm: %q", out)
	}
	c.fails(exitNotFound, "shares", "rm", "nas")
}

// plainWriter hides the response's ReadFrom, so the test server writes a
// file with Write rather than sendfile: on Windows Go's sendfile races with
// the connection's background read (the race detector stops the test).
type plainWriter struct{ http.ResponseWriter }
