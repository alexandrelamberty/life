package extension

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"life/core/browsersync"
)

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir, "chromium"); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	b, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err := json.Unmarshal(b, &m); err != nil || m["key"] == nil || m["background"].(map[string]any)["service_worker"] != "background.js" {
		t.Errorf("chromium manifest %s", b)
	}
	for _, f := range []string{"background.js", "sync.js", "popup.html", "popup.js", "icons/128.png"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "sync.test.js")); err == nil {
		t.Error("tests written")
	}
	if err := Write(dir, "safari"); err == nil {
		t.Error("unknown browser")
	}
}

func TestZip(t *testing.T) {
	var buf bytes.Buffer
	if err := Zip(&buf, "firefox"); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range z.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	if strings.Join(names, " ") != "background.js icons/128.png icons/16.png icons/32.png icons/48.png manifest.json popup.html popup.js sync.js" {
		t.Errorf("zip %v", names)
	}
}

// The manifests, the host and the extension's code agree on the IDs and the
// host's name.
func TestIDsAgree(t *testing.T) {
	ff, _ := files.ReadFile("manifest.firefox.json")
	if !strings.Contains(string(ff), `"id": "`+browsersync.FirefoxID+`"`) {
		t.Error("Firefox ID differs")
	}
	js, _ := files.ReadFile("src/sync.js")
	if !strings.Contains(string(js), `'`+browsersync.HostName+`'`) {
		t.Error("host name differs")
	}
	cr, _ := files.ReadFile("manifest.chromium.json")
	var m struct{ Key string }
	json.Unmarshal(cr, &m)
	if id := chromiumID(t, m.Key); id != browsersync.ChromiumID {
		t.Errorf("key gives ID %s, want %s", id, browsersync.ChromiumID)
	}
	if Version() != "0.10.0" {
		t.Errorf("version %q", Version())
	}
}
