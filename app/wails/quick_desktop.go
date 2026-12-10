//go:build !android

package main

import (
	"errors"
	"fmt"
	"net/url"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"life/core/model"
)

// The quick windows (decision 0047): a list of one item type and a viewer
// of one item, small windows like quick capture that `--list <type>`,
// `--view <id>` and the tray open without the main window. Each is made
// once and reused: another type or item changes its route.

// showList opens the quick list of an item type, or brings it back on that type.
func (s *shell) showList(typ string) {
	s.showQuick(&s.list, "quicklist", listTitles[typ]+" — Life", 440, 560, "/#/quick-list/"+url.PathEscape(typ))
}

// listTitles name the quick list's window by what it lists, for the window
// manager (its bar, Alt+Tab); the page sets the same (QuickList.svelte), and
// the viewer the item's title.
var listTitles = map[string]string{"memo": "Memos", "note": "Notes", "project": "Projects", "idea": "Ideas", "article": "Articles"}

// showViewer opens the quick viewer on an item.
func (s *shell) showViewer(id string) {
	s.showQuick(&s.viewer, "quickview", "Life", 600, 680, "/#/quick-view/"+url.PathEscape(id))
}

// showPalette opens the command palette window (decision 0048). It closes
// when it loses the focus, like a launcher.
func (s *shell) showPalette() {
	if win, made := s.showQuick(&s.palette, "quickpalette", "Search — Life", 640, 460, "/#/quick-palette"); made {
		win.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) { s.closeQuick("palette") })
	}
}

func (s *shell) quick(window, arg string) error {
	switch window {
	case "capture":
		switch arg {
		case "", "memo", "task", "idea", "note":
		default:
			return fmt.Errorf("quick capture has no kind %q", arg)
		}
		s.showCaptureKind(arg)
	case "list":
		if !model.ItemType(arg).Valid() {
			return fmt.Errorf("no quick list of %q", arg)
		}
		s.showList(arg)
	case "viewer":
		return s.openViewer(arg)
	case "palette":
		s.showPalette()
	default:
		return fmt.Errorf("unknown quick window %q", window)
	}
	return nil
}

func (s *shell) openViewer(id string) error {
	if id == "" {
		return errors.New("no item to view")
	}
	s.showViewer(id)
	// The list closes once it has opened an item, unless Settings keeps it.
	if p, err := s.svc.Settings.Prefs(); err == nil && !p.KeepQuickList {
		s.closeQuick("list")
	}
	return nil
}

// showQuick shows the window in *slot at route, making it when there is
// none (made).
func (s *shell) showQuick(slot **application.WebviewWindow, name, title string, w, h int, route string) (win *application.WebviewWindow, made bool) {
	s.mu.Lock()
	win = *slot
	if win == nil {
		win = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:   name,
			Title:  title,
			Width:  w,
			Height: h,
			URL:    route,
			Hidden: true,
			// On the screen the user works on, like quick capture.
			Screen: s.workScreen(),
		})
		win.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
			s.mu.Lock()
			if *slot == win {
				*slot = nil
			}
			s.mu.Unlock()
		})
		*slot = win
		s.mu.Unlock()
		floatWindow(win)
		win.Show()
		win.Focus()
		return win, true
	}
	s.mu.Unlock()
	win.SetTitle(title)
	win.SetURL(route)
	win.Show()
	win.Focus()
	return win, false
}

func (s *shell) closeQuick(name string) {
	s.mu.Lock()
	var win, back *application.WebviewWindow
	switch name {
	case "list":
		win, s.list = s.list, nil
	case "viewer":
		win, s.viewer = s.viewer, nil
		back = s.list
	case "palette":
		win, s.palette = s.palette, nil
	}
	s.mu.Unlock()
	if win != nil {
		win.Close()
	}
	if back != nil {
		back.Focus()
	}
}
