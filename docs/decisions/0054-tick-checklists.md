# 0054 — Ticking checklists in the rendered text

2026-12-13 · v0.3.0 (editor and preview), phase A · Spec section 12

## Context

GFM task lists (`- [ ] milk`) rendered as disabled check boxes: to tick one
you opened the editor, found the line and typed an `x`. Checklists are the
most common thing changed in a note while reading it (shopping, packing,
steps), and the editor's preview is where you look while writing them.

## Decision

- **Go numbers the boxes.** `core/render` renders each box as
  `<input data-task="<n>" disabled type="checkbox">`, n in document order. An
  AST transformer sets the number before the footnote transformer moves
  footnote definitions, so a box inside a footnote keeps its number; the
  sanitiser allows `data-task` (digits) on `input` only.
- **The saved body is ticked, found by number.** `render.ToggleTask(src, n,
  checked)` parses src with the same parser as rendering, finds box n by its
  number and changes the one character between its brackets: `x` to tick,
  a space to untick. `[X]` counts as ticked; a box already as asked leaves the
  text unchanged. Boxes in code spans, code blocks or anywhere the renderer
  does not make a box are text, as when rendering. Nothing else in the body
  changes, line ends and all.
- **The item view saves at once.** `ItemService.SetTask(id, updated, n,
  checked)` reads the item, refuses when its `updated` is not the one the page
  showed (`ErrItemChanged`: the page reloads, the box can be ticked again),
  ticks and saves through the usual path (outbox row in the same
  transaction). An open edit of the item is merged on save, as with any
  change made elsewhere (section 10, step 7).
- **The editor's preview changes the text being edited.**
  `ItemService.PreviewTask(text, n, checked)` finds the box in the editor's
  text with the same body Preview renders and returns the character to
  change, as a UTF-16 offset (the editor's unit); the editor replaces that one
  character, so undo and the cursor behave, and the change is saved with the
  rest of the edit.
- **Where.** Items, on the desktop and the phone. The quick viewer stays read
  only (decision 0047); the bodies of events, tasks, journal entries and
  contacts are DAV objects and stay read only here (*later*). The website and
  exports keep disabled boxes.

## Why

Ticking the text itself, not a separate state, keeps the body the one truth:
the CLI, exports, the website and other Markdown tools see the same `[x]`.
Finding the box again by number in the saved body, with the renderer's own
parser, means a page cannot change anything but one character between two
brackets, and the `updated` check stops a tick from landing on a box that
moved since the page was shown.
