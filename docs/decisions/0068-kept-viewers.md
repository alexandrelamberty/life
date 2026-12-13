# 0068 — Several quick viewers: the pin keeps them open

2026-12-13 · v0.4.0 (views), after phase H · Spec section 12 · extends decisions 0047, 0048

## Context

The quick viewer (decision 0047) is one window, made ahead and reused:
opening another item, from the palette window, the quick list or a
wikilink, replaces the one it shows. The user wants several notes open side
by side, each in its own small window.

## Decision

**A pin, the same for every viewer.** Each quick viewer has a pin button
(and the key P). On, viewers are kept open: an item never replaces the one
a viewer shows, it opens in a viewer of its own. Off, as before: the
reusable viewer shows the next item. It is one switch for all viewers, not
a pin per window: turned on in any viewer, it holds for all; the others
show it the next time they show or get the focus. Settings → Appearance
has the same switch, "Keep quick viewers open". It is kept on the device,
`keep_viewers` in `desktop.json`.

**Where an item opens** (`chooseViewer`, tested case by case): in the
viewer of its own that already shows it, brought to the front, whether or
not viewers are kept; else, not kept, in the reusable viewer; kept, in the
reusable viewer when it is hidden or already shows the item, else in a new
viewer of its own.

**Viewers of their own** are made when asked, like a popped-out file
(decision 0063): the same size as the reusable one, floating, each a step
below and to the right of the last so they do not hide each other, and
closed for good. Their page is `#/quick-view/<id>?own=1`, so Escape, and
opening the item in Life, close that window rather than hide the reusable
one. A wikilink in any viewer opens its item by the same rules.

## Why

A global switch is one thing to remember: "I am comparing notes now" turns
it on, "back to normal" off, without keeping track of which window is
pinned. The reusable viewer stays the first one used, so its quick start
(made ahead, decision 0047) is not lost.

## Consequences

- Viewers of their own start a moment slower than the reusable one: their
  web view is made when they open.
- Turning the pin off closes nothing; the viewers already open stay until
  closed.
