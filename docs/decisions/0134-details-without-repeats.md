# 0134 — Details without repeats, an outline while editing, deleted attachments leave the text

2026-12-20 · after v0.10.0-rc.4 · Spec sections 12, 13 · Changes 0032, 0107

## Context

The Details column repeated what the top of an item shows: created, updated,
pinned and archived. Its outline disappeared while the item was edited, when
it helps most. And an attachment deleted there left its reference in the text,
which then showed "Missing attachment" until it was removed by hand.

## Decision

- Properties holds the type's fields only. The dates and the pin are at the
  top of the item, and Archive / Unarchive is in ⋯ above Delete. The type
  under the title and the notebook and category in the breadcrumb are menus
  that change them (they no longer filter the list: its chips do). The
  breadcrumb no longer ends with the title, which is right under it. The
  phone has no breadcrumb: its notebook and category menus are beside the type. While the
  item is edited its top is not shown, so these change in reading mode. A
  whiteboard's page has no such top, so its Details keep them all.
- While an item is edited, the outline lists the headings of the text being
  typed, also with the preview hidden, and marks the one the cursor is under.
  A click moves the cursor there and scrolls the preview. The renderer's own
  parser says where each heading is (`HeadingOffsets`), so headings in code
  do not count.
- Deleting an attachment in the app takes its references (image, link,
  shortcode) out of its item's body, in the transaction that deletes it, and
  out of the text being edited (`WithoutAttachment`, the same code). One
  alone on its line goes with the line; a link inside a sentence leaves its
  words. Each candidate is checked with the parser: code is not touched.

## Consequences

- An unsaved edit not open at the time merges on save, as with any change
  made meanwhile. Discarding an edit does not bring the reference back: the
  file is gone.
- References in other items' texts stay and show the attachment as missing.
- `life attachment rm` still leaves the text alone.
- The notebook menu sets `collection`. The Details column's old Notebook
  field set `notebook`, which is no field: the item stayed where it was and
  got a stray `notebook:` in its extra fields. Those stay until removed.
