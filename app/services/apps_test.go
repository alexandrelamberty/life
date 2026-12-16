package services

import (
	"errors"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// appsEnv is an app whose AppsService sees only the .desktop files and
// programs the test gives it.
func appsEnv(t *testing.T, files map[string]string, programs ...string) (*App, *env, *[]*exec.Cmd) {
	t.Helper()
	e := newEnv(t)
	e.vars["XDG_DATA_DIRS"] = filepath.Join(e.dir, "system")
	e.vars["LANG"] = "fr_BE.UTF-8"
	dir := filepath.Join(e.dir, "data", "applications")
	for name, body := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := newApp(t, e, func(o *Options) { o.Platform.Apps = true; o.Platform.Name = "desktop" })
	var started []*exec.Cmd
	a.Apps.getenv = func(k string) string { return e.vars[k] }
	a.Apps.lookPath = func(p string) (string, error) {
		if slices.Contains(programs, filepath.Base(p)) {
			return "/usr/bin/" + filepath.Base(p), nil
		}
		return "", exec.ErrNotFound
	}
	a.Apps.start = func(c *exec.Cmd) error { started = append(started, c); return nil }
	return a, e, &started
}

const appEditor = "[Desktop Entry]\nType=Application\nName=Editor\nName[fr]=Éditeur\nExec=editor --new %U\nIcon=editor\n"

func TestAppsList(t *testing.T) {
	a, _, _ := appsEnv(t, map[string]string{
		"editor.desktop":       appEditor,
		"hidden.desktop":       "[Desktop Entry]\nType=Application\nName=Hidden\nExec=editor\nNoDisplay=true\n",
		"missing.desktop":      "[Desktop Entry]\nType=Application\nName=Missing\nExec=missing\nTryExec=missing\n",
		"org/vendor-x.desktop": "[Desktop Entry]\nType=Application\nName=X\nExec=x\nTerminal=true\nKeywords=one;two;\n",
	}, "editor", "x")
	apps := must[[]DesktopApp](t)(a.Apps.List())
	var ids, names []string
	for _, d := range apps {
		ids, names = append(ids, d.ID), append(names, d.Name)
	}
	if !slices.Equal(ids, []string{"editor.desktop", "org-vendor-x.desktop"}) || !slices.Equal(names, []string{"Éditeur", "X"}) {
		t.Fatalf("List = %v %v", ids, names)
	}
	if !apps[1].Terminal || !slices.Equal(apps[1].Keywords, []string{"one", "two"}) {
		t.Errorf("X = %+v", apps[1])
	}
}

func TestAppsLaunch(t *testing.T) {
	a, e, started := appsEnv(t, map[string]string{
		"editor.desktop": appEditor,
		"top.desktop":    "[Desktop Entry]\nType=Application\nName=Top\nExec=top\nTerminal=true\nPath=/tmp\n",
	}, "editor", "top", "foot")
	if err := a.Apps.Launch("editor.desktop"); err != nil {
		t.Fatal(err)
	}
	c := (*started)[0]
	if c.Path != "/usr/bin/editor" || !slices.Equal(c.Args, []string{"editor", "--new"}) || c.Dir != e.dir {
		t.Errorf("editor: %s %q in %s", c.Path, c.Args, c.Dir)
	}
	if err := a.Apps.Launch("top.desktop"); !errors.Is(err, ErrNoTerminal) {
		t.Errorf("terminal app without a terminal: %v", err)
	}
	e.vars["TERMINAL"] = "foot"
	if err := a.Apps.Launch("top.desktop"); err != nil {
		t.Fatal(err)
	}
	if c := (*started)[1]; !slices.Equal(c.Args, []string{"foot", "-e", "top"}) || c.Dir != "/tmp" {
		t.Errorf("top: %q in %s", c.Args, c.Dir)
	}
	if err := a.Apps.Launch("nope.desktop"); err == nil {
		t.Error("unknown application launched")
	}
}

func TestAppsNotOnPlatform(t *testing.T) {
	phone, _ := newApp(t, newEnv(t), func(o *Options) { o.Platform = AndroidPlatform })
	if _, err := phone.Apps.List(); !errors.Is(err, ErrNotOnPlatform) {
		t.Errorf("List: %v", err)
	}
	if err := phone.Apps.Launch("x.desktop"); !errors.Is(err, ErrNotOnPlatform) {
		t.Errorf("Launch: %v", err)
	}
	w := httptest.NewRecorder()
	phone.AppIconHandler().ServeHTTP(w, httptest.NewRequest("GET", "/appicon/x.desktop", nil))
	if w.Code != 404 {
		t.Errorf("icon on android: %d", w.Code)
	}
}

func TestAppIcon(t *testing.T) {
	a, e, _ := appsEnv(t, map[string]string{"editor.desktop": appEditor, "none.desktop": "[Desktop Entry]\nType=Application\nName=None\nExec=editor\n"}, "editor")
	icon := filepath.Join(e.dir, "data", "icons", "hicolor", "scalable", "apps", "editor.svg")
	os.MkdirAll(filepath.Dir(icon), 0o700)
	os.WriteFile(filepath.Join(e.dir, "data", "icons", "hicolor", "index.theme"),
		[]byte("[Icon Theme]\nName=Hicolor\nDirectories=scalable/apps\n\n[scalable/apps]\nSize=48\nType=Scalable\nMinSize=1\nMaxSize=512\n"), 0o600)
	os.WriteFile(icon, []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o600)
	h := a.AppIconHandler()
	for path, code := range map[string]int{"/appicon/editor.desktop": 200, "/appicon/none.desktop": 404,
		"/appicon/nope.desktop": 404, "/appicon/..%2f..%2fetc%2fpasswd": 404} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != code {
			t.Errorf("%s: %d, want %d", path, w.Code, code)
		}
		if code == 200 && w.Header().Get("Content-Type") != "image/svg+xml" {
			t.Errorf("%s: %s", path, w.Header().Get("Content-Type"))
		}
	}
}
