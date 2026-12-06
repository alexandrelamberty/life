package main

import (
	_ "embed"
	gosync "sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"life/app/services"
)

// shell is the desktop around the services: windows, the tray, opening
// links. Its methods are bound too (UIService in the frontend).
type shell struct {
	svc  *services.App
	app  *application.App
	main *application.WebviewWindow

	mu      gosync.Mutex
	capture *application.WebviewWindow
}

// ServiceName names the service in the bindings.
func (s *shell) ServiceName() string { return "UIService" }

func (s *shell) showMain() {
	s.main.Show()
	s.main.Focus()
}

// showCapture opens the quick-capture window, or focuses it.
func (s *shell) showCapture() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.capture != nil {
		s.capture.Show()
		s.capture.Focus()
		return
	}
	w := s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:          "capture",
		Title:         "Quick capture",
		Width:         520,
		Height:        260,
		AlwaysOnTop:   true,
		DisableResize: true,
		URL:           "/#/capture",
	})
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		s.mu.Lock()
		s.capture = nil
		s.mu.Unlock()
	})
	s.capture = w
}

// CloseCapture closes the quick-capture window (after saving or Escape).
func (s *shell) CloseCapture() {
	s.mu.Lock()
	w := s.capture
	s.capture = nil
	s.mu.Unlock()
	if w != nil {
		w.Close()
	}
}

// OpenMain shows the main window, at a route of the frontend ("" = keep).
func (s *shell) OpenMain(route string) {
	if route != "" {
		s.app.Event.Emit("ui:navigate", route)
	}
	s.showMain()
}

// OpenURL opens a web or mail link in the system browser or mail program;
// the app's own window never navigates away.
func (s *shell) OpenURL(url string) error { return s.app.Browser.OpenURL(url) }

// AttachFiles asks for files and attaches them to an item. With insert, a
// reference to each is added at the end of the body. Cancelling attaches
// nothing.
func (s *shell) AttachFiles(itemID string, insert bool) ([]services.Attachment, error) {
	paths, err := s.app.Dialog.OpenFile().
		SetTitle("Attach files").
		CanChooseFiles(true).
		AttachToWindow(s.main).
		PromptForMultipleSelection()
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	var out []services.Attachment
	for _, p := range paths {
		a, err := s.svc.Items.Attach(itemID, p, insert)
		if err != nil {
			return out, err
		}
		out = append(out, *a)
	}
	return out, nil
}

// SaveAttachment asks where to save an attached file and copies it there.
// It reports false when the dialog was cancelled.
func (s *shell) SaveAttachment(attID, filename string) (bool, error) {
	dest, err := s.app.Dialog.SaveFile().
		SetFilename(filename).
		CanCreateDirectories(true).
		AttachToWindow(s.main).
		PromptForSingleSelection()
	if err != nil || dest == "" {
		return false, err
	}
	return true, s.svc.Items.SaveAttachment(attID, dest)
}

//go:embed build/appicon.png
var trayIcon []byte

// tray adds the system tray menu (section 12, "Desktop specifics").
func (s *shell) tray() {
	t := s.app.SystemTray.New()
	t.SetIcon(trayIcon)
	t.SetTooltip("Life")
	m := application.NewMenu()
	m.Add("New memo…").OnClick(func(*application.Context) { s.showCapture() })
	m.Add("Open Life").OnClick(func(*application.Context) { s.showMain() })
	m.Add("Sync now").OnClick(func(*application.Context) {
		go s.svc.Sync.SyncNow(false)
	})
	m.AddSeparator()
	m.Add("Quit").OnClick(func(*application.Context) { s.app.Quit() })
	t.SetMenu(m)
	t.OnClick(func() { s.showMain() })
}
