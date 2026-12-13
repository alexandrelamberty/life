# 0059 — Sketches: drawing in an item

2026-12-13 · v0.3.0 (editor and preview), phase F · Spec sections 12, 13 · builds on decisions 0037, 0058

## Context

A quick drawing, a diagram by hand or a note written with the pen tablet
(on the desktop, the Android tablet or the phone) had no place in Life: you
drew elsewhere and attached a picture you could not change again.

## Decision

### One SVG file per sketch

A sketch is an SVG attachment. Its paths draw the strokes, so it is an
image wherever an image goes: the note (through the `render` viewer of
decision 0058, as an `<img>`), exports, the website, other programs. Its
`<metadata id="life-sketch">` holds the strokes as JSON (version, size,
background, each stroke's tool, colour, width, whether it had real
pressure, and its points as x, y, pressure), so the sketch opens again and
is edited stroke by stroke. One file, not an SVG and a separate stroke
file as first planned: nothing can get out of step, and the Attachments
panel shows one entry. The JSON is validated when read (sizes, `#rrggbb`
colours, the two tools, finite numbers); anything else opens as a plain
SVG, not editable.

Strokes are outlines from perfect-freehand (MIT, small): a pen's pressure
makes the line thinner or thicker; a mouse or a finger gets pressure from
its speed. A marker is three times as wide, flat and translucent.

### The pad

A full-window sheet of paper (white, so ink reads in both themes) sized to
the window when made and scaled to fit when edited. Pen, marker and an
eraser that removes whole strokes; seven colours and four widths; undo,
redo (200 steps) and Clear. Keys: P, M, E, Ctrl+Z, Ctrl+Shift+Z or Ctrl+Y,
Ctrl+S, Escape (asks before discarding a change).

- **A pen first.** Once a pen has touched the sheet, touches are ignored:
  a hand resting on a tablet draws nothing.
- **The pen's eraser.** The eraser end, or the eraser button held
  (`buttons & 32`), erases whatever tool is chosen.
- Coalesced pointer events keep fast strokes smooth; points are rounded
  (0.1 unit, pressure 0.01) to keep files small.

### Where it opens

- The pen button in the editor's toolbar (desktop and phone), and
  "New → Sketch" in the palette while an item is edited: saved as
  `sketch-YYYY-MM-DD-HHMM.svg` and inserted at the cursor. A new item
  takes attachments once saved, as for files.
- The pen button over a sketch in the rendered text (the item view, the
  editor's preview): opens it with its strokes.

### Editing replaces the attachment

Attachments never change: their files are addressed by content.
`items.ReplaceAttachment` (`ItemService.ReplaceAttachment`) stores the new
drawing as a new attachment of the same item and, in one transaction, puts
its ID in place of the old one in the body and deletes the old attachment.
When the item is being edited, the editor replaces the ID in its text too,
so the preview and the saved edit agree; an edit open elsewhere still
holds the old ID and is merged on save as any change made meanwhile.

## Consequences

- No new syntax: a sketch is `{{< attachment <id> >}}` of an SVG.
- Real pen behaviour (pressure curves, palm rejection, the eraser end) on
  WebKitGTK and Android's WebView is checked on the devices; the pad was
  tested in Chromium with the mouse and with synthetic pen and touch
  events.
