//go:build linux && !android

package main

import (
	"log"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"lifedesktop/xtray"
)

// Wails' tray is a StatusNotifierItem: a panel shows it only when a
// StatusNotifierWatcher runs (KDE, GNOME with AppIndicator, waybar…).
// Panels with an XEmbed tray only (polybar, i3bar, tint2) have none; there
// the app docks its own XEmbed icon, as Electron falls back to
// GtkStatusIcon, and shows its menu in a small window (decision 0046).

// sniHost reports whether a StatusNotifierWatcher owns its name on the
// session bus now.
func sniHost() bool {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	defer conn.Close()
	var has bool
	err = conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, "org.kde.StatusNotifierWatcher").Store(&has)
	return err == nil && has
}

// xembedTray docks the XEmbed icon: a left click opens Life, a middle click
// quick capture, a right click the menu. It reports false when there is no
// X display, so the caller falls back to Wails' tray.
func (s *shell) xembedTray() bool {
	icon, err := xtray.DecodeIcon(trayIcon)
	if err != nil {
		log.Printf("tray: %v", err)
		return false
	}
	var t *xtray.Tray
	t, err = xtray.Start(icon, "Life", func(c xtray.Click) {
		switch c.Button {
		case 1:
			s.showMain()
		case 2:
			s.showCapture()
		case 3:
			w, h := t.ScreenSize()
			x, y := xtray.PlaceMenu(c.X, c.Y, trayMenuWidth, trayMenuHeight, w, h)
			s.toggleTrayMenu(t, x, y)
		}
	})
	if err != nil {
		log.Printf("tray: no XEmbed tray: %v", err)
		return false
	}
	return true
}

// The menu window's size: seven entries and a separator (TrayMenu.svelte).
const trayMenuWidth, trayMenuHeight = 220, 280

// toggleTrayMenu shows the menu window at (x, y), or hides it when it is
// open. It is made once and hidden after use; losing the focus or Escape
// hides it too. GTK4 cannot say that a window is a popup, so the tray's X
// connection marks it (a utility window, which tiling window managers
// float) before each show, and moves it there.
func (s *shell) toggleTrayMenu(t *xtray.Tray, x, y int) {
	s.mu.Lock()
	w := s.menu
	if w == nil {
		w = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:          "traymenu",
			Title:         "Life",
			Width:         trayMenuWidth,
			Height:        trayMenuHeight,
			Frameless:     true,
			AlwaysOnTop:   true,
			DisableResize: true,
			HideOnEscape:  true,
			Hidden:        true,
			URL:           "/#/tray-menu",
			// The theme's colour until the page paints.
			BackgroundColour: s.background(true),
		})
		s.menu = w
		// Wails' HideOnFocusLost is off under i3, sway and Hyprland (focus
		// follows the mouse there); a menu closes when it loses focus anyway.
		w.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) { w.Hide() })
	} else if w.IsVisible() {
		s.mu.Unlock()
		w.Hide()
		return
	}
	s.mu.Unlock()
	// GTK makes a new X window each time a hidden window shows again.
	xid := xWindowID(w)
	if xid != 0 {
		if err := t.Popup(xid); err != nil {
			log.Printf("tray: menu window: %v", err)
		}
	}
	w.SetPosition(x, y)
	w.Show()
	if xid != 0 {
		t.MovePopup(xid, x, y)
	}
	w.Focus()
}

// focusPoint is where the user works on an X11 display (xtray.FocusPoint).
func focusPoint() (x, y int, ok bool) { return xtray.FocusPoint() }

// floatWindow makes a small window float under a tiling window manager
// (decision 0047): realized but not yet shown, it is marked a dialog. Call
// it on a hidden window, then show it. It returns the window's X11 id (0
// on another display), for placeWindow.
func floatWindow(w *application.WebviewWindow) uint32 {
	xid := xWindowID(w)
	if xid != 0 {
		if err := xtray.Dialog(xid); err != nil {
			log.Printf("window %s: %v", w.Name(), err)
		}
	}
	return xid
}

// placeWindow asks the window manager to put the X11 window xid at (x, y)
// with the size w×h: GTK4 cannot move a window itself, and a hidden window
// shown again does not keep its size.
func placeWindow(xid uint32, x, y, w, h int) {
	if xid != 0 {
		if err := xtray.Place(xid, x, y, w, h); err != nil {
			log.Printf("window place: %v", err)
		}
	}
}

// canNotify reports whether notifications can be shown: Wails' service
// needs the session bus, and fails the app's start without one (decision
// 0092). A notification server need not run: a notification then fails
// alone, and the log says so.
func canNotify() bool {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
