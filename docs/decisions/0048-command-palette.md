# 0048 — The command palette, and its window

2026-12-10 · UI work on the desktop and Android app · Spec section 12

## Context

Ctrl+K searched everything (section 13) and nothing else. Doing anything
else meant the sidebar and the screens' buttons. The quick windows (decision
0047) showed that a small window without the main one is handy for reading;
the user wants the same for searching and for running the app's actions from
anywhere, like a launcher.

## Decision

**Commands and search share one input.** `Palette.svelte` is the palette:
matching commands first (at most five, from two letters on), then the
search results. `>` first lists commands only, as in editors. Empty, it
lists every command, the eight used last first (`life.palette.recent` in
localStorage). Matching is by letters in order, spaces ignored, accents and
case ignored, more for word starts, letters in a row and the query as a
substring (`lib/palette.ts`): "nn" finds New → Note, "cal w" Calendar: week.
A match needs two points per letter typed, so letters scattered over a long
name or its keywords do not count.
A command also matches its group and some keywords.

**The commands** (`lib/commands.ts`): go to each page and Settings page (the
platform's own), new memo, task, note, project, idea, article, event,
journal entry for today and contact, Sync now and Full sync, quick capture
and the quick lists (desktop), the theme and folding the menu (main window).
A memo and a task open quick capture on that kind on the desktop
(`?kind=`), as they are quick to write. Each command runs through a context
that hides where the palette runs: in the main window a route is a page
there; in the palette window it shows the main window there
(`UIService.OpenMain`), except Go to → an item type, which opens the quick
list of that type: the palette window stays among the small windows (its
"Quick list" commands are then left out). Commands about the current screen ("delete this
item") are *later*.

**The palette window.** `life-desktop --palette` and tray → Search… open it
(`#/quick-palette`, "Search — Life", 640×460), floating and on the focused
screen like the quick windows. It runs a command and closes, and closes
when it loses the focus. An item found opens in the quick viewer (Ctrl+Enter:
in Life); other objects in Life. `UIService.Quick(window, arg)` lets the
frontend open the quick windows: capture (with a kind), a list, the viewer,
the palette.

## Consequences

- Ctrl+K in the main window is the same palette over the page; on the phone
  it is the Search tab, with the commands that make sense there.
- The theme is changed from the main window's palette only: the palette
  window would change its own page alone.
- The XEmbed tray menu has seven entries (220×280).
