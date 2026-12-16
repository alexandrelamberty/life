package services

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	gosync "sync"
	"time"

	"life/app/xdgapps"
)

// Applications in the command palette (decision 0096): on Linux the desktop
// app lists the applications of the desktop's menu (their .desktop files)
// and opens them, when app.palette_apps is on.

// DesktopApp is an application of the desktop's menu.
type DesktopApp struct {
	ID          string   `json:"id"` // the desktop file ID: firefox.desktop
	Name        string   `json:"name"`
	GenericName string   `json:"generic_name,omitempty"`
	Comment     string   `json:"comment,omitempty"`
	Keywords    []string `json:"keywords,omitempty"`
	Terminal    bool     `json:"terminal,omitempty"`
}

// appsFresh is how long a scan of the applications serves.
const appsFresh = 30 * time.Second

// ErrNoTerminal: a terminal application, and no terminal to run it in.
var ErrNoTerminal = errors.New("no terminal found: set $TERMINAL")

// AppsService lists and opens the desktop's applications.
type AppsService struct {
	a *App

	// getenv, lookPath and start are os.Getenv, exec.LookPath and
	// (*exec.Cmd).Start; tests replace them.
	getenv   func(string) string
	lookPath func(string) (string, error)
	start    func(*exec.Cmd) error

	mu      gosync.Mutex
	apps    []xdgapps.App
	scanned time.Time
	icons   *xdgapps.Icons
	iconOf  map[string]string // ID → icon file; "" = none
}

func newAppsService(a *App) *AppsService {
	return &AppsService{a: a, getenv: os.Getenv, lookPath: exec.LookPath, start: startDetached}
}

// startDetached starts cmd in a session of its own and reaps it when it ends.
func startDetached(cmd *exec.Cmd) error {
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func (s *AppsService) env() xdgapps.Env {
	locale := ""
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := s.getenv(k); v != "" {
			locale = v
			break
		}
	}
	var desktops []string
	if v := s.getenv("XDG_CURRENT_DESKTOP"); v != "" {
		desktops = strings.Split(v, ":")
	}
	return xdgapps.Env{Locale: locale, Desktops: desktops, LookPath: s.lookPath}
}

// scan returns the applications, scanning again when the last scan is old.
func (s *AppsService) scan() []xdgapps.App {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.apps == nil || s.a.opts.Now().Sub(s.scanned) > appsFresh {
		s.apps = xdgapps.Scan(xdgapps.ApplicationDirs(s.getenv), s.env())
		s.scanned = s.a.opts.Now()
		if s.apps == nil {
			s.apps = []xdgapps.App{}
		}
	}
	return s.apps
}

func (s *AppsService) find(id string) (xdgapps.App, bool) {
	for _, a := range s.scan() {
		if a.ID == id {
			return a, true
		}
	}
	return xdgapps.App{}, false
}

// List returns the desktop's applications, sorted by name.
func (s *AppsService) List() ([]DesktopApp, error) {
	if !s.a.opts.Platform.Apps {
		return nil, ErrNotOnPlatform
	}
	apps := s.scan()
	out := make([]DesktopApp, 0, len(apps))
	for _, a := range apps {
		out = append(out, DesktopApp{ID: a.ID, Name: a.Name, GenericName: a.GenericName, Comment: a.Comment,
			Keywords: a.Keywords, Terminal: a.Terminal})
	}
	return out, nil
}

// Launch opens the application id, detached from the app: closing the
// app leaves it running. A terminal application runs in $TERMINAL, else
// x-terminal-emulator.
func (s *AppsService) Launch(id string) error {
	if !s.a.opts.Platform.Apps {
		return ErrNotOnPlatform
	}
	app, ok := s.find(id)
	if !ok {
		return s.a.fail(nil, "apps.err.no_such", "id", id)
	}
	args, err := xdgapps.Command(app)
	if err != nil {
		return err
	}
	if app.Terminal {
		term := s.terminal()
		if term == nil {
			return s.a.fail(ErrNoTerminal, "apps.err.no_terminal")
		}
		args = append(append(term, "-e"), args...)
	}
	prog, err := s.lookPath(args[0])
	if err != nil {
		return fmt.Errorf("%s: %w", app.Name, err)
	}
	cmd := exec.Command(prog, args[1:]...)
	cmd.Args[0] = args[0]
	cmd.Dir = app.Path
	if cmd.Dir == "" {
		cmd.Dir = s.getenv("HOME")
	}
	if err := s.start(cmd); err != nil {
		return fmt.Errorf("%s: %w", app.Name, err)
	}
	s.a.log.Info("application opened", "app", app.ID)
	return nil
}

// terminal is the terminal program and its arguments: $TERMINAL, else
// x-terminal-emulator (Debian's alternative); nil = none.
func (s *AppsService) terminal() []string {
	if f := strings.Fields(s.getenv("TERMINAL")); len(f) > 0 {
		return f
	}
	if _, err := s.lookPath("x-terminal-emulator"); err == nil {
		return []string{"x-terminal-emulator"}
	}
	return nil
}

// icon is the icon file of the application id, from the icon theme; ""
// = none.
func (s *AppsService) icon(id string) string {
	app, ok := s.find(id)
	if !ok || app.Icon == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if file, ok := s.iconOf[id]; ok {
		return file
	}
	if s.icons == nil {
		s.icons = xdgapps.IconsFor(s.getenv)
		s.iconOf = map[string]string{}
	}
	file := s.icons.Find(app.Icon)
	s.iconOf[id] = file
	return file
}

// AppIconPrefix is where the app serves the applications' icons:
// /appicon/<desktop file ID>.
const AppIconPrefix = "/appicon/"

// AppIconHandler serves the applications' icons (SVG or PNG).
func (a *App) AppIconHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := url.PathUnescape(strings.TrimPrefix(r.URL.EscapedPath(), AppIconPrefix))
		if err != nil || !a.opts.Platform.Apps || !strings.HasSuffix(id, ".desktop") {
			http.NotFound(w, r)
			return
		}
		file := a.Apps.icon(id)
		if file == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "max-age=3600")
		http.ServeFile(w, r, file)
	})
}
