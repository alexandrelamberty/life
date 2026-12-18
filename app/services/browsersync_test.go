package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"life/core/store"
)

func TestBrowserSync(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("writes the registry on Windows")
	}
	e := newEnv(t)
	a, _ := newApp(t, e, nil)
	a.Bookmarks.program = func() string { return "" }
	if _, err := a.Bookmarks.SetUpBrowserSync(nil); !errors.Is(err, ErrNoLifeProgram) {
		t.Errorf("set up without life: %v", err)
	}
	a.Bookmarks.program = func() string { return "/usr/bin/life" }
	marker := filepath.Join(e.dir, ".mozilla", "firefox", "profiles.ini")
	os.MkdirAll(filepath.Dir(marker), 0o755)
	os.WriteFile(marker, []byte("[General]\n"), 0o644)
	st, err := a.Bookmarks.SetUpBrowserSync(nil)
	if err != nil {
		t.Fatal(err)
	}
	if st.Program != "/usr/bin/life" || len(st.Hosts) == 0 || !st.Hosts[0].Installed || len(st.Browsers) != 0 {
		t.Errorf("state %+v", st)
	}
	if _, err := os.Stat(filepath.Join(st.Extension, "chromium", "manifest.json")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(st.Extension, "firefox.zip")); err != nil {
		t.Error(err)
	}

	ctx := context.Background()
	err = a.c.DB.Update(ctx, func(tx *store.Tx) error {
		return tx.PutBrowserTarget(&store.BrowserTarget{ID: "t1", Browser: "firefox", Label: "Firefox 134", Created: "2026-12-18T00:00:00Z"})
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err = a.Bookmarks.SetBrowser("t1", "pause")
	if err != nil || len(st.Browsers) != 1 || !st.Browsers[0].Paused {
		t.Errorf("paused %+v, %v", st, err)
	}
	if _, err := a.Bookmarks.SetBrowser("t1", "explode"); err == nil {
		t.Error("unknown change accepted")
	}
	if st, err = a.Bookmarks.SetBrowser("t1", "forget"); err != nil || len(st.Browsers) != 0 {
		t.Errorf("forgotten %+v, %v", st, err)
	}
}
