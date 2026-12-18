package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"life/core/browsersync"
)

// A browser starts life with its own arguments; life answers as the
// extension's host, and the sync commands show and steer the result
// (decision 0115).
func TestBookmarkSyncHost(t *testing.T) {
	c := newCLI(t)
	c.ok("bookmark", "add", "https://go.dev/", "--title", "Go")

	var in bytes.Buffer
	browsersync.WriteMessage(&in, browsersync.Request{Type: "sync", Target: "t-123456789", Browser: "brave", Label: "Brave 1.80",
		Roots: []string{"toolbar", "other", "mobile"},
		Nodes: []browsersync.Node{{ID: "7", Title: "LWN", URL: "https://lwn.net/", Path: []string{"toolbar", "News"}}}})
	out, errOut, code := c.runIn(in.String(), "chrome-extension://"+browsersync.ChromiumID+"/")
	if code != exitOK {
		t.Fatalf("host: exit %d: %s", code, errOut)
	}
	r := bytes.NewReader([]byte(out))
	var rep browsersync.Reply
	if err := browsersync.ReadMessage(r, &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Type != "ops" || len(rep.Ops) != 1 || rep.Ops[0].Kind != browsersync.BrowserCreate || rep.Ops[0].URL != "https://go.dev/" {
		t.Fatalf("reply %+v", rep)
	}
	if err := browsersync.ReadMessage(r, &rep); err != io.EOF {
		t.Errorf("more output: %v", err)
	}
	if !strings.Contains(c.ok("bookmark", "list", "--collection", "bookmarks"), "LWN") {
		t.Error("the browser's bookmark is not an item")
	}

	var st struct {
		Browsers []browsersync.Target
	}
	if err := json.Unmarshal([]byte(c.ok("bookmark", "sync", "status", "--json")), &st); err != nil {
		t.Fatal(err)
	}
	if len(st.Browsers) != 1 || st.Browsers[0].Label != "Brave 1.80" || st.Browsers[0].Pairs != 1 {
		t.Errorf("status %+v", st.Browsers)
	}
	if out := c.ok("bookmark", "sync", "pause", "brave"); !strings.Contains(out, "paused") {
		t.Errorf("pause: %s", out)
	}
	if out := c.ok("bookmark", "sync", "status"); !strings.Contains(out, "paused") || !strings.Contains(out, "t-123456") {
		t.Errorf("status:\n%s", out)
	}
	c.ok("bookmark", "sync", "resume", "t-12")
	c.ok("bookmark", "sync", "allow", "brave")
	c.fails(exitNotFound, "bookmark", "sync", "pause", "firefox")
	c.ok("bookmark", "sync", "forget", "brave")
	if out := c.ok("bookmark", "sync", "status"); !strings.Contains(out, "No browser has synced yet") {
		t.Errorf("status after forget:\n%s", out)
	}
}

func TestBookmarkSyncInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("writes the registry on Windows")
	}
	c := newCLI(t)
	c.fails(exitUsage, "bookmark", "sync", "install") // no browser here
	writeFile(t, filepath.Join(c.home, ".mozilla", "firefox", "profiles.ini"), "[General]\n")
	out := c.ok("bookmark", "sync", "install", "--program", "/opt/life/life")
	if !strings.Contains(out, "Registered /opt/life/life with Firefox.") || !strings.Contains(out, "firefox.zip") {
		t.Errorf("install:\n%s", out)
	}
	b, err := os.ReadFile(filepath.Join(c.home, ".mozilla", "native-messaging-hosts", browsersync.HostName+".json"))
	if err != nil || !strings.Contains(string(b), `"/opt/life/life"`) {
		t.Errorf("manifest %s, %v", b, err)
	}
	var st struct {
		Hosts []browsersync.HostState
	}
	json.Unmarshal([]byte(c.ok("bookmark", "sync", "status", "--json")), &st)
	if len(st.Hosts) == 0 || !st.Hosts[0].Installed || st.Hosts[0].Browser != "firefox" {
		t.Errorf("hosts %+v", st.Hosts)
	}
	dir := filepath.Join(t.TempDir(), "ext")
	c.ok("bookmark", "sync", "extension", dir)
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err != nil {
		t.Error(err)
	}
	c.ok("bookmark", "sync", "uninstall")
	if _, err := os.Stat(filepath.Join(c.home, ".mozilla", "native-messaging-hosts", browsersync.HostName+".json")); err == nil {
		t.Error("manifest left")
	}
}
