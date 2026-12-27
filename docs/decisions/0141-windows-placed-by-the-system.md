# 0141 — Windows open where Wails and the system put them

2026-12-27 · v0.11.0 · Changes 0047, 0068 · Spec section 12

## Context

The small windows (quick capture, quick list, viewers, palette, files popped
out) were centred by the app on the screen of the focused window. For that it
asked the X server for the focused window or the pointer, looked up the screen
in Wails' list, set the position through Wails and again through X11. The main
window lost its own centring on 2026-12-12 already. The code depends on the
display it runs on, does nothing on Wayland, and is one more thing to go wrong
on another computer.

## Decision

- **The app knows nothing of screens.** It gives a window a size and opens it
  the standard Wails way; Wails and the window manager choose the place. Gone:
  `workScreen`, `screenAt`, `centre`, `placeWindow`, `xtray.FocusPoint`,
  `xtray.Place`, and the step between viewers of their own.
- Two things about X11 stay, as they are not about screens: the small windows
  are marked dialogs so that tiling window managers float them (0047), and the
  menu of the XEmbed tray icon opens at the click, as any menu (0046).
- The app sets no graphics option either: WebKitGTK and the system's drivers
  choose how to draw.

## Consequences

- With several screens, a small window may open on another screen than the
  focused window's, as the window manager decides.
- Viewers kept open side by side can open on top of each other; move them.
- Messages of the graphics drivers, such as Mesa's "DRI2: failed to create
  screen", come from WebKitGTK and the drivers, where "screen" is not a
  monitor. This change does not touch them.
