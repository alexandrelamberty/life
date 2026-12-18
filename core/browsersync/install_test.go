package browsersync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"life/core/bookmarks"
)

func TestIsHostCall(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{[]string{"chrome-extension://" + ChromiumID + "/"}, true},
		{[]string{"chrome-extension://abc/", "--parent-window=0"}, true},
		{[]string{"/home/u/.mozilla/native-messaging-hosts/org.lifesuite.bookmarks.json", FirefoxID}, true},
		{[]string{"bookmark", "list"}, false},
		{nil, false},
	} {
		if got := IsHostCall(c.args); got != c.want {
			t.Errorf("IsHostCall(%q) = %v", c.args, got)
		}
	}
}

func TestHostPlacesWindows(t *testing.T) {
	env := bookmarks.Env{OS: "windows", AppData: `C:\U\AppData\Roaming`, LocalAppData: `C:\U\AppData\Local`}
	ps := HostPlaces(env)
	if len(ps) != 6 || ps[0].Browser != "firefox" || ps[0].Key != `Software\Mozilla\NativeMessagingHosts\org.lifesuite.bookmarks` ||
		ps[1].Key != `Software\Google\Chrome\NativeMessagingHosts\org.lifesuite.bookmarks` || ps[0].Manifest == ps[1].Manifest ||
		ps[1].Manifest != ps[2].Manifest {
		t.Errorf("places %+v", ps)
	}
	if HostPlaces(bookmarks.Env{OS: "darwin"}) != nil {
		t.Error("macOS places")
	}
}

func TestInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("writes the registry on Windows")
	}
	home := t.TempDir()
	env := bookmarks.Env{OS: "linux", Home: home}
	for _, d := range [][]string{{".mozilla", "firefox", "profiles.ini"}, {".config", "BraveSoftware", "Brave-Browser", "Local State"}} {
		f := filepath.Join(append([]string{home}, d...)...)
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte("{}"), 0o644)
	}
	exe := "/usr/bin/life"

	if _, err := Install(env, "life", nil); err == nil {
		t.Error("relative program accepted")
	}
	got, err := Install(env, exe, nil)
	if err != nil || len(got) != 2 || got[0].Browser != "firefox" || got[1].Browser != "brave" {
		t.Fatalf("installed %+v, %v", got, err)
	}
	var m hostManifest
	b, _ := os.ReadFile(filepath.Join(home, ".mozilla", "native-messaging-hosts", "org.lifesuite.bookmarks.json"))
	if json.Unmarshal(b, &m) != nil || m.Path != exe || m.AllowedExtensions[0] != FirefoxID || m.AllowedOrigins != nil {
		t.Errorf("firefox manifest %s", b)
	}
	b, _ = os.ReadFile(filepath.Join(home, ".config", "BraveSoftware", "Brave-Browser", "NativeMessagingHosts", "org.lifesuite.bookmarks.json"))
	m = hostManifest{}
	if json.Unmarshal(b, &m) != nil || m.AllowedOrigins[0] != "chrome-extension://"+ChromiumID+"/" || m.Type != "stdio" {
		t.Errorf("brave manifest %s", b)
	}
	// A browser named is registered even when its folder is not there yet.
	if got, err := Install(env, exe, []string{"vivaldi"}); err != nil || len(got) != 1 || got[0].Present {
		t.Errorf("vivaldi %+v, %v", got, err)
	}
	if _, err := Install(env, exe, []string{"safari"}); err == nil {
		t.Error("unknown browser accepted")
	}
	installed := map[string]bool{}
	for _, s := range HostStates(env) {
		if s.Installed && s.Program == exe {
			installed[s.Browser] = true
		}
	}
	if len(installed) != 3 || !installed["firefox"] || !installed["brave"] || !installed["vivaldi"] {
		t.Errorf("states %v", installed)
	}
	if err := Uninstall(env, []string{"vivaldi"}); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(env, nil); err != nil {
		t.Fatal(err)
	}
	for _, s := range HostStates(env) {
		if s.Installed {
			t.Errorf("%s still installed", s.Browser)
		}
	}
	// With no browser present, nothing is guessed.
	if _, err := Install(bookmarks.Env{OS: "linux", Home: t.TempDir()}, exe, nil); err == nil {
		t.Error("installed with no browser")
	}
}
