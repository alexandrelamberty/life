package dav

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLocalZone(t *testing.T) {
	dir := t.TempDir()
	zoneinfo := filepath.Join(dir, "usr", "share", "zoneinfo", "Europe")
	if err := os.MkdirAll(zoneinfo, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(zoneinfo, "Brussels")
	os.WriteFile(target, []byte("TZif"), 0o644)
	link := filepath.Join(dir, "localtime")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("no symlinks:", err)
	}
	file := filepath.Join(dir, "timezone")
	os.WriteFile(file, []byte("America/New_York\n"), 0o644)
	missing := filepath.Join(dir, "missing")

	for _, tc := range []struct {
		name, configured, env, localtime, timezone, want string
	}{
		{"configured", "Asia/Tokyo", "Europe/Paris", link, file, "Asia/Tokyo"},
		{"bad configured", "Mars/Olympus", "Europe/Paris", link, file, "Europe/Paris"},
		{"env with colon", "", ":Europe/Paris", link, file, "Europe/Paris"},
		{"symlink", "", "", link, file, "Europe/Brussels"},
		{"file", "", "", missing, file, "America/New_York"},
		{"none", "", "", missing, missing, ""},
		{"UTC", "UTC", "", missing, missing, "UTC"},
	} {
		// /etc/localtime is a Unix file: on Windows the link resolves with backslashes.
		if tc.name == "symlink" && runtime.GOOS == "windows" {
			continue
		}
		if got := localZone(tc.configured, tc.env, tc.localtime, tc.timezone); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
