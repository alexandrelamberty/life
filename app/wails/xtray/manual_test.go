package xtray

import (
	"os"
	"testing"
	"time"
)

// TestManual docks the app's icon in the real tray for XTRAY_SECONDS
// seconds (default 10) and logs the clicks; XTRAY_ICON names another PNG.
// Run it by hand on an X11 desktop:
//
//	XTRAY_MANUAL=1 go test -run Manual -v ./xtray
func TestManual(t *testing.T) {
	if os.Getenv("XTRAY_MANUAL") == "" {
		t.Skip("set XTRAY_MANUAL=1 to dock an icon in the real tray")
	}
	path := "../build/trayicon.png"
	if p := os.Getenv("XTRAY_ICON"); p != "" {
		path = p
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	icon, err := DecodeIcon(b)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := Start(icon, "Life (test)", func(c Click) { t.Logf("click %+v", c) })
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	d := 10 * time.Second
	if s, err := time.ParseDuration(os.Getenv("XTRAY_SECONDS") + "s"); err == nil {
		d = s
	}
	time.Sleep(d)
	t.Logf("icon size %d", tr.size)
}
