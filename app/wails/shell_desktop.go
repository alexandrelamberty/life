//go:build !android

package main

import (
	_ "embed"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"life/app/services"
)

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

func (s *shell) closeCapture() {
	s.mu.Lock()
	w := s.capture
	s.capture = nil
	s.mu.Unlock()
	if w != nil {
		w.Close()
	}
}

func (s *shell) openURL(url string) error { return s.app.Browser.OpenURL(url) }

func (s *shell) attachFiles(itemID string, insert bool) ([]services.Attachment, error) {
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

func (s *shell) chooseFolder(title string) (string, error) {
	return s.app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(false).
		AttachToWindow(s.main).
		PromptForSingleSelection()
}

func (s *shell) chooseFile(title string) (string, error) {
	return s.app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AttachToWindow(s.main).
		PromptForSingleSelection()
}

func (s *shell) chooseFiles(title string) ([]string, error) {
	return s.app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AttachToWindow(s.main).
		PromptForMultipleSelection()
}

func (s *shell) saveAttachment(attID, filename string) (bool, error) {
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

func (s *shell) safeArea() Insets { return Insets{} }
