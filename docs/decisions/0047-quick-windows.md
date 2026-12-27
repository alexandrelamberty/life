# 0047 — Quick list and quick viewer windows

2026-12-10 · UI work on the desktop app · Spec section 12

## Context

Quick capture (decision 0030) writes a memo without the main window. Reading
works only through the main window: the sidebar, the list of a type, then the
item. To look up a memo or a note from anywhere, the user wants the same kind
of small window for reading: the list of one type, and an item from it.

On i3 the small windows were tiled, or floated only through a rule in the i3
config: GTK4 has no API to say a window is a dialog, and Wails centres a new
window on the first monitor.

## Decision

**Two windows, like quick capture.** `life-desktop --list <type>` (memo,
note, project, idea, article) opens the quick list, `--view <id>` the quick
viewer; a second launch hands them to the running app, which keeps the main
window hidden when it starts for them. The tray has Memos and Notes. Each
window is made once and reused: another type or item changes its route
(`#/quick-list/<type>`, `#/quick-view/<id>`; `quick_desktop.go`).

**The list is for the keyboard.** The filter has the focus; every word must
be in the title, the excerpt, a tag or the category, accents and case
ignored (`lib/quicklist.ts`, in the frontend over the 500 most recent items
of the type; the full text is not searched: Ctrl+K in Life does that). ↑/↓
and PageUp/PageDown select, Enter or a click opens the viewer, Escape clears
the filter and then closes. It reloads when data changes.

**Opening an item closes the list**, as an application launcher closes once
it has launched: the viewer takes its place. Settings → Appearance → "Keep
the quick list open after opening an item" (`keep_quick_list` in
`desktop.json`) keeps it, to read several items in turn. Go reads the
preference when the viewer opens (`SettingsService.Prefs`), so a change in
the main window applies to a list already open.

**The viewer reads only.** It shows the rendered text with the same
`Markdown` component as Life; editing stays in the main window: E opens the
item in Life's editor, Ctrl+Enter in Life. A wikilink to an item shows that
item in the viewer (`Markdown`'s `follow`), to anything else in Life.
Escape closes the viewer and gives the focus back to the list when it stayed
open (`UIService.CloseQuick`).

**The titles say what the windows show.** The list's window is "Memos —
Life", "Notes — Life"…, the viewer's the item's title (its first line, cut
at about 60 characters) then "— Life": a window manager's bar and Alt+Tab
tell them apart (`windowTitle` in `lib/quicklist.ts`; the list's is also set
from Go so the window has it before the page loads).

**Small windows float and open where the user works.** Quick capture, the
list and the viewer open on the screen of the focused window (or the
pointer's), and before they first show, the app marks them
`_NET_WM_WINDOW_TYPE_DIALOG` on X11 (`xid_linux.go`, `xtray.Dialog`), which
i3 and other tiling window managers float. On Wayland neither applies: Wails
places them and sway needs a rule. Because marking a window needs GTK's main
loop, windows asked for on the command line open when the app has started.

**Made ahead, hidden, reused** (added the same day). A web view takes a
while to start: each new window loaded and parsed the whole frontend before
it showed anything. Quick capture, the list, the viewer and the palette are
now made hidden two seconds after the app starts (`warmQuick`), and closing
one only hides it. Showing one changes its route in place and sends its page
`life:shown`, on which it starts afresh (empty filter or text, focus in the
input, the viewer emptied until the item loads); it is marked a dialog again
(GTK gives a hidden window a new X window) and centred on the working screen
at its own size (`xtray.Place`: GTK4 cannot move a window, and a hidden
window shown again does not keep its size). The main window was centred the
same way the first time it showed (dropped, see the update below). A second launch (`life-desktop
--palette` from a key) hands its request to the running app over D-Bus
before it opens the database or starts Wails (`handoff_linux.go`, Wails'
single-instance protocol; Wails' own check remains the fallback). The
windows also open in the theme's colours: the theme is kept in localStorage
and applied by `index.html` before the app loads, each window's background
is the theme's (`shell.background`), and a theme change reaches the other
windows through the storage event.

## Consequences

- The viewer has no properties panel, backlinks or attachments list: those
  stay in Life.
- Tasks, events and contacts have no quick list; they would need their own
  rows (*later*, if wanted).
- `parseLaunch` rejects an unknown `--list` type with exit code 2.
- Four hidden web views stay in memory while the app runs.
- `handoff_linux.go` repeats Wails' D-Bus names; a Wails update that changes
  them only makes the early hand-off fail, and Wails' check takes over.

## Update 2026-12-12: the main window is placed by the system

Centring the main window did not work under a tiling window manager (i3
tiles it and ignores its position) and is not what a normal window does.
The main window now opens where the system places it, like any other
window; only the small windows (quick capture, list, viewer, palette) are
still centred on the working screen.

## Update 2026-12-27: the small windows too

The app no longer places any window (decision 0141).
