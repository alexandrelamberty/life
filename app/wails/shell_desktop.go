//go:build !android

package main

import (
	_ "embed"
	"fmt"
	"net/url"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"life/app/services"
)

func (s *shell) showMain() {
	s.main.Show()
	s.main.Focus()
}

// showCapture opens the quick-capture window, or focuses it.
func (s *shell) showCapture() { s.showCaptureKind("") }

// showCaptureKind opens quick capture set to a kind: memo, task, idea or
// note ("" = as it is; a new window starts on memo).
func (s *shell) showCaptureKind(kind string) {
	route := "/#/capture"
	if kind != "" {
		route += "?kind=" + url.QueryEscape(kind)
	}
	s.mu.Lock()
	if w := s.capture; w != nil {
		s.mu.Unlock()
		if kind != "" {
			w.SetURL(route)
		}
		w.Show()
		w.Focus()
		return
	}
	w := s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:          "capture",
		Title:         "Quick capture",
		Width:         520,
		Height:        260,
		AlwaysOnTop:   true,
		DisableResize: true,
		URL:           route,
		Hidden:        true,
		// Centred on the screen the user works on; Wails would otherwise
		// centre a new window on the first monitor.
		Screen: s.workScreen(),
	})
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		s.mu.Lock()
		s.capture = nil
		s.mu.Unlock()
	})
	s.capture = w
	s.mu.Unlock()
	// A dialog to the window manager: i3 floats it (decision 0047).
	floatWindow(w)
	w.Show()
	w.Focus()
}

// workScreen is the screen of the focused window or the pointer; nil when
// unknown (Wails then picks).
func (s *shell) workScreen() *application.Screen {
	x, y, ok := focusPoint()
	if !ok {
		return nil
	}
	return screenAt(s.app.Screen.GetAll(), x, y)
}

// screenAt is the screen whose physical bounds hold (x, y), or nil.
func screenAt(screens []*application.Screen, x, y int) *application.Screen {
	for _, sc := range screens {
		b := sc.PhysicalBounds
		if x >= b.X && x < b.X+b.Width && y >= b.Y && y < b.Y+b.Height {
			return sc
		}
	}
	return nil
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

// tray adds the system tray menu (section 12, "Desktop specifics"): Wails'
// StatusNotifierItem, or on an X11 panel without a host for it the app's
// own XEmbed icon (tray_linux.go, decision 0046).
func (s *shell) tray() {
	if !sniHost() && s.xembedTray() {
		return
	}
	t := s.app.SystemTray.New()
	t.SetIcon(trayIcon)
	t.SetTooltip("Life")
	m := application.NewMenu()
	m.Add("Search…").OnClick(func(*application.Context) { s.showPalette() })
	m.Add("New memo…").OnClick(func(*application.Context) { s.showCapture() })
	m.Add("Memos").OnClick(func(*application.Context) { s.showList("memo") })
	m.Add("Notes").OnClick(func(*application.Context) { s.showList("note") })
	m.Add("Open Life").OnClick(func(*application.Context) { s.showMain() })
	m.Add("Sync now").OnClick(func(*application.Context) {
		go s.svc.Sync.SyncNow(false)
	})
	m.AddSeparator()
	m.Add("Quit").OnClick(func(*application.Context) { s.app.Quit() })
	t.SetMenu(m)
	t.OnClick(func() { s.showMain() })
}

// trayMenu runs an entry of the XEmbed tray's menu window.
func (s *shell) trayMenu(action string) error {
	s.mu.Lock()
	menu := s.menu
	s.mu.Unlock()
	if menu != nil {
		menu.Hide()
	}
	switch action {
	case "palette":
		s.showPalette()
	case "capture":
		s.showCapture()
	case "memos":
		s.showList("memo")
	case "notes":
		s.showList("note")
	case "open":
		s.showMain()
	case "sync":
		go s.svc.Sync.SyncNow(false)
	case "quit":
		s.app.Quit()
	default:
		return fmt.Errorf("unknown tray menu entry %q", action)
	}
	return nil
}

func (s *shell) safeArea() Insets { return Insets{} }
