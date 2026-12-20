# 0129 — What is dragged sits at the pointer

2026-12-20 · Spec section 12 · Replaces the dragging point of 0111

## Context

The picture of what is dragged appeared far from the pointer: the further
from its left edge it was grabbed, the further right it was. Decision 0111
gave three screens a picture of their own (`holdDragImage`) with the offset
of the grab; they were off by as much. Measured with WebKitGTK 2.54: it
turns the offset around, so a picture grabbed at (200, 20) is drawn 200 px
right of and 20 px below the pointer, its own picture and `setDragImage`
alike.

## Decision

- One listener for the whole app (`lib/dragimage.ts`, started in `main.ts`)
  sets the picture of every drag: rows, cards, events, images.
  (WebKitGTK's own pictures of selected text and plain links are at the
  pointer already.) Screens set only the data. A new drag needs nothing.
- The picture's top left corner is at the pointer (offset 0), not held where
  it was grabbed: that is right on every engine, also once WebKitGTK is
  fixed, and leaves the target above the pointer in view.
- In a wide row (bookmarks, feeds, files) the picture is the part marked
  `data-drag-image`: the name.
- A row without a background gets the panel's while the picture is taken,
  and square corners, so it can be read without a compositor.
- WebKitGTK sends no `dragend` for some cancelled drags, which left the row
  faded. The same file sends it when the pointer next moves with no button
  down.
