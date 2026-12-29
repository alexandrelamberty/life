# 0046 — An XEmbed tray icon where no StatusNotifierItem host runs

2026-12-10 · UI work on the desktop app · Spec section 12

## Context

The tray icon did not show on an i3 desktop with polybar. Wails v3's Linux
tray is a StatusNotifierItem (D-Bus): a panel shows it only through a
StatusNotifierWatcher and host (KDE, GNOME with AppIndicator, waybar,
xfce4-panel's SNI plugin). Polybar, i3bar, tint2 and stalonetray have the
older XEmbed system tray only. `life-desktop` registered its item on the bus
and nobody displayed it, while Electron apps (Claude Desktop) did show: since
Electron 22 they fall back to `GtkStatusIcon`, an XEmbed icon, when no
StatusNotifierItem host runs (electron#36815, which names i3).

The app's GTK is GTK4 (Wails v3's default, WebKitGTK 6.0), which has no
`GtkStatusIcon` and cannot share a process with GTK3. Building on Wails'
GTK3 path would change the web engine of the whole app for one panel;
asking users to run a bridge (snixembed) works but leaves the app broken
without it.

## Decision

**The app docks its own XEmbed icon when no StatusNotifierWatcher runs.**
At start, `tray()` asks D-Bus whether `org.kde.StatusNotifierWatcher` has an
owner. If it does, Wails' tray is used as before. If not, `app/wails/xtray`
docks an icon with the freedesktop System Tray protocol:

- a 24-bit window with a `ParentRelative` background and `_XEMBED_INFO`,
  docked with `SYSTEM_TRAY_REQUEST_DOCK` to the owner of
  `_NET_SYSTEM_TRAY_S<screen>`;
- the icon scaled (area average) to the size the tray gives the window and
  composited over the tray's background with RENDER `Over`, so its
  transparency shows the bar;
- a new tray (a `MANAGER` message on the root window, polybar restarting)
  gets the icon again; a tray that goes away leaves it hidden.

`xtray` speaks X11 through `github.com/jezek/xgb`, in pure Go: no cgo, no
new C library, and no Xlib error handler beside GTK4's (an X error is a Go
error, not an exit).

**The menu is a small window of the app.** Without GTK3 there is no native
menu for an XEmbed icon, so a right click opens a frameless, always-on-top
220×280 window at the pointer (below it with a bar at the top, above it with
a bar at the bottom), the frontend route `#/tray-menu` (`TrayMenu.svelte`) in
the app's theme: Search…, New memo…, Memos, Notes, Open Life, Sync now, Quit. It hides on Escape,
when it loses the focus and after an entry (`UIService.TrayMenu`). A left
click opens Life, a middle click quick capture.

GTK4 has no way to say a window is a popup, and a tiling window manager
such as i3 tiles every normal window. So before each show the app realizes
the window, takes its X11 id through cgo (`xid_linux.go`, GDK's X11 API)
and, on the tray's own X connection, makes it a utility window kept above
and out of the taskbar (`_NET_WM_WINDOW_TYPE_UTILITY`, `_NET_WM_STATE`),
which i3 floats; it then moves it to the pointer. GTK gives a hidden window
a new X window when it shows again, hence "before each show". Wails turns
`HideOnFocusLost` off under i3, sway and Hyprland (focus follows the mouse
there), so the app hides the menu on `WindowLostFocus` itself.

## Consequences

- The choice is made at start: a StatusNotifierItem host started later (a
  bridge, a panel restart into an SNI panel) is used from the next start.
- Windows and macOS keep Wails' tray (`tray_other.go`).
- `xtray` tests cover the icon pixels and the menu placement; docking,
  drawing and clicks are checked by hand (`XTRAY_MANUAL=1 go test -run
  Manual -v ./xtray`, and `docs/desktop-checklist.md`).
- The app's icon (`build/appicon.png`) is still Wails' placeholder, opaque;
  a real icon with transparency is *later*.

## Update 2026-12-27

Removed: the app has no tray (decision 0142).
