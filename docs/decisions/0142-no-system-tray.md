# 0142 — No system tray

2026-12-27 · v0.11.0 · Replaces 0046, changes 0030, 0047 · Spec section 12

## Context

Wails' Linux tray is a StatusNotifierItem, which panels such as polybar and
i3bar do not show. Decision 0046 worked around it with an XEmbed icon of the
app's own: an X11 client in Go, a window drawn as a menu, and code to place
it. That is a lot of code for an icon, tied to X11, and everything its menu
did has another way.

## Decision

- **The app has no tray icon**, on any system. Gone: `xtray/`, the tray menu
  window, its route, its icon and the `xgb` library.
- **Closing the main window still hides it**, and Life keeps syncing,
  reminding and answering `--capture`, `--palette` and the like at once.
- **Starting Life again shows the window**, as a second launch always did.
- **Quit Life** is a command of the palette (Ctrl+K, `--palette`) and Ctrl+Q
  in the main window.
- The dialog hint that makes tiling window managers float the small windows
  (0047) stays. It is now a few lines of Xlib on GTK's own connection
  (`desktop_linux.go`).

## Consequences

- Nothing on the screen says that Life still runs after its window closes;
  Settings → Notifications says it.
- A tray can come back when Wails supports the panels in use.
