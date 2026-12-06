# 0030 — Quick capture, tray and launching pages

2026-12-06 · M5 · Spec section 12

## Decision

- **Quick capture** is a small window (`/#/capture`): a memo, task, idea or
  note in one line or a few. Enter saves and closes, Ctrl+Enter saves and
  opens the new object in the main window, Escape closes.
- It opens from the **tray** ("New memo…") and from **`life-desktop
  --capture`**. The app does not register a global shortcut itself: the user
  binds that command to a key in the desktop's shortcut settings (GNOME,
  KDE, sway, Windows, macOS all can).
- The app is **single-instance**. A second launch passes its arguments to the
  running app and exits, so the shortcut is fast once the app runs; when it
  does not, `--capture` starts it with the main window hidden.
- **`life-desktop --open <page>`** opens a page (`calendar`, `tasks`,
  `item/<id>`, …: the frontend's hash routes) the same way. It serves desktop
  launchers and scripts.
- Closing the main window hides it; the app keeps syncing from the tray.
  "Quit" in the tray ends it.

## Why

- Global shortcuts are not portable: Wayland compositors do not let an app
  grab keys, and each desktop has its own portal or settings. A command bound
  by the user works everywhere, the same way.
- A separate small window keeps capture quick: no navigation, nothing loaded
  but the form.

## Consequences

- The setup guide explains binding the command to a key.
- A tiling window manager may tile the capture window; users can add a
  floating rule for the title "Quick capture".
