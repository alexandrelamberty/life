//go:build !android

package main

import (
	_ "embed"
	"fmt"
	"os"
	"path"

	"github.com/wailsapp/wails/v3/pkg/application"

	"life/app/services"
)

// background is the colour of a window before its page paints, in the
// theme of the app (Prefs.theme, else the system's): the page's --panel
// with panel (the small windows), else its --bg. Without it a window of the
// dark theme is white while it loads.
func (s *shell) background(panel bool) application.RGBA {
	theme := "system"
	if p, err := s.svc.Settings.Prefs(); err == nil {
		theme = p.Theme
	}
	dark := theme == "dark" || theme != "light" && s.app.Env.IsDarkMode()
	switch {
	case dark && panel:
		return application.NewRGB(0x20, 0x21, 0x24)
	case dark:
		return application.NewRGB(0x1b, 0x1c, 0x1e)
	case panel:
		return application.NewRGB(0xff, 0xff, 0xff)
	}
	return application.NewRGB(0xfb, 0xfb, 0xfa)
}

func (s *shell) showMain() {
	s.main.Show()
	s.main.Focus()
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

func (s *shell) openURL(url string) error { return s.app.Browser.OpenURL(url) }

func (s *shell) attachFiles(itemID string, insert bool) ([]services.Attachment, error) {
	paths, err := s.app.Dialog.OpenFile().
		SetTitle(s.svc.T("files.attach.title")).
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

func (s *shell) saveShareFile(share, p string) (bool, error) {
	dest, err := s.app.Dialog.SaveFile().
		SetFilename(path.Base("/" + p)).
		CanCreateDirectories(true).
		AttachToWindow(s.main).
		PromptForSingleSelection()
	if err != nil || dest == "" {
		return false, err
	}
	return true, s.svc.Files.Save(share, p, dest)
}

func (s *shell) saveVCard(id, filename string) (bool, error) {
	dest, err := s.app.Dialog.SaveFile().
		SetFilename(filename).
		CanCreateDirectories(true).
		AttachToWindow(s.main).
		PromptForSingleSelection()
	if err != nil || dest == "" {
		return false, err
	}
	return true, s.svc.Contacts.SaveVCard(id, dest)
}

func (s *shell) saveData(filename string, data []byte) (bool, error) {
	dest, err := s.app.Dialog.SaveFile().
		SetFilename(filename).
		CanCreateDirectories(true).
		AttachToWindow(s.main).
		PromptForSingleSelection()
	if err != nil || dest == "" {
		return false, err
	}
	return true, os.WriteFile(dest, data, 0o644)
}

func (s *shell) saveServerBackup(name string) (bool, error) {
	dest, err := s.app.Dialog.SaveFile().
		SetFilename("lifed-backup-" + name + ".tar").
		CanCreateDirectories(true).
		AttachToWindow(s.main).
		PromptForSingleSelection()
	if err != nil || dest == "" {
		return false, err
	}
	return true, s.svc.Server.SaveBackup(name, dest)
}

// The tray's icon: the app icon with a bigger mark, legible at 16–24 px
// (docs/brand, decision 0125).
//
//go:embed build/trayicon.png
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
	m.Add(s.svc.T("tray.search")).OnClick(func(*application.Context) { s.showPalette() })
	m.Add(s.svc.T("tray.new_memo")).OnClick(func(*application.Context) { s.showCapture() })
	m.Add(s.svc.T("types.memo")).OnClick(func(*application.Context) { s.showList("memo") })
	m.Add(s.svc.T("types.note")).OnClick(func(*application.Context) { s.showList("note") })
	m.Add(s.svc.T("tray.open")).OnClick(func(*application.Context) { s.showMain() })
	m.Add(s.svc.T("sync.now")).OnClick(func(*application.Context) {
		go s.svc.Sync.SyncNow(false)
	})
	m.AddSeparator()
	m.Add(s.svc.T("tray.quit")).OnClick(func(*application.Context) { s.app.Quit() })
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

// fileDrop is the files:dropped event: files dropped from the file manager
// on an element marked data-file-drop-target (the editor), with the drop
// point in CSS pixels of the page, so the editor attaches them there.
type fileDrop struct {
	Paths  []string `json:"paths"`
	X      int      `json:"x"`
	Y      int      `json:"y"`
	Target string   `json:"target"`
}

// filesDropped makes the event from what Wails reports of a drop.
func filesDropped(paths []string, d *application.DropTargetDetails) fileDrop {
	ev := fileDrop{Paths: paths}
	if ev.Paths == nil {
		ev.Paths = []string{}
	}
	if d != nil {
		ev.X, ev.Y = d.X, d.Y
		ev.Target = d.Attributes["data-file-drop-target"]
	}
	return ev
}
