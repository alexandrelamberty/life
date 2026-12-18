package services

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"life/core/browsersync"
	"life/extension"
)

// Browser sync from the app (decision 0115): the browsers on this computer,
// registering the `life` program as the extension's host with them, and
// the browser profiles that sync, to pause, allow or forget. Desktop only.

// BrowserSync is the state the Browser sync dialog shows.
type BrowserSync struct {
	Hosts     []browsersync.HostState `json:"hosts"`
	Browsers  []browsersync.Target    `json:"browsers"`
	Program   string                  `json:"program"`   // the life program found, "" when none
	Extension string                  `json:"extension"` // where Set up writes the extension
}

// ErrNoLifeProgram is Set up without the life program: the host is the
// CLI, which the app cannot stand in for.
var ErrNoLifeProgram = errors.New("the life program was not found next to the app or on PATH; install the CLI first")

// lifeProgram is the life CLI: next to the app's own program, else on PATH.
func (s *BookmarkService) lifeProgram() string {
	name := "life"
	if runtime.GOOS == "windows" {
		name = "life.exe"
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), name)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		if abs, err := filepath.Abs(p); err == nil {
			return abs
		}
	}
	return ""
}

func (s *BookmarkService) findProgram() string {
	if s.program != nil {
		return s.program()
	}
	return s.lifeProgram()
}

func (s *BookmarkService) extensionDir() string {
	return filepath.Join(s.a.c.Config().Paths.DataDir, "browser-extension")
}

// BrowserSync reads the state of browser sync.
func (s *BookmarkService) BrowserSync() (*BrowserSync, error) {
	if !s.a.opts.Platform.Browsers {
		return nil, ErrNotOnPlatform
	}
	ts, err := browsersync.Targets(context.Background(), s.a.c.DB)
	if err != nil {
		return nil, err
	}
	hosts := browsersync.HostStates(s.browserEnv())
	if hosts == nil {
		hosts = []browsersync.HostState{}
	}
	return &BrowserSync{Hosts: hosts, Browsers: ts, Program: s.findProgram(), Extension: s.extensionDir()}, nil
}

// SetUpBrowserSync registers the life program with the browsers named
// (those found when none is) and writes the extension, as `life bookmark
// sync install` does.
func (s *BookmarkService) SetUpBrowserSync(browsers []string) (*BrowserSync, error) {
	if !s.a.opts.Platform.Browsers {
		return nil, ErrNotOnPlatform
	}
	prog := s.findProgram()
	if prog == "" {
		return nil, ErrNoLifeProgram
	}
	if _, err := browsersync.Install(s.browserEnv(), prog, browsers); err != nil {
		return nil, err
	}
	dir := s.extensionDir()
	if err := extension.Write(filepath.Join(dir, "chromium"), "chromium"); err != nil {
		return nil, err
	}
	f, err := os.Create(filepath.Join(dir, "firefox.zip"))
	if err != nil {
		return nil, err
	}
	if err := extension.Zip(f, "firefox"); err != nil {
		f.Close()
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	return s.BrowserSync()
}

// SetBrowser pauses, resumes, allows or forgets a browser profile: change
// is pause, resume, allow or forget.
func (s *BookmarkService) SetBrowser(id, change string) (*BrowserSync, error) {
	if !s.a.opts.Platform.Browsers {
		return nil, ErrNotOnPlatform
	}
	if err := browsersync.SetTarget(context.Background(), s.a.c.DB, id, browsersync.Change(change)); err != nil {
		return nil, err
	}
	return s.BrowserSync()
}
