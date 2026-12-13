# 0062 — Ctrl+K opens an item here or in the quick viewer

2026-12-13 · v0.4.0 (views), phase C · Spec section 12 · extends decisions 0047, 0048

## Context

Ctrl+K in the main window opened a found item in that window, in the list
of its type, which leaves the screen the user was on. The palette window
(decision 0048) already opens items in the quick viewer, a small floating
window that reads only (decision 0047), and Ctrl+Enter in Life. The user
wants the same choice in the main window: keep the current screen and read
the item beside it, or go to it.

## Decision

**A preference, and Shift for the other way.** Settings → Appearance →
"Ctrl+K opens items": *in this window* (the default) or *in the quick
viewer*, kept as `palette_open` in `desktop.json` (`viewer`, or nothing for
the default; any other value reads as the default). Shift+Enter, or a
Shift+click, opens the item the other way. Only items open in the viewer;
events, tasks, journal entries and contacts always open in this window, as
the viewer shows items alone.

**The palette window is unchanged**: it has no "this window", so Enter
opens an item in the quick viewer and Ctrl+Enter in Life, whatever the
preference.

**The phone** has no quick viewer: everything opens in the app, and the
preference is not shown.

The rule is one function, `target` in `lib/palette.ts`, tested case by
case. The palette's footer says what Enter and Shift+Enter do with the
current preference.

## Why

The quick viewer is already there and costs nothing to open: no second
main window, no second editor on the same buffer. Shift as the way to get
the other choice leaves Ctrl+Enter its meaning in the palette window.
The preference is the app's, like the theme and `keep_quick_list`, not a
`config.toml` key the CLI shares.
