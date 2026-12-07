# 0036 — The item editor: in the item list, body only, three views

2026-12-07 · after M6 phase G (UI work on the desktop app) · Spec section 12

## Context

The app's editor (decision 0031) opened on a page of its own and showed the
whole Life Markdown text: the YAML frontmatter (ID, type, title, tags,
status, dates, `rev`…) above the body. The item list and the properties
column went away while editing, and the frontmatter, most of which the
properties column already edits, took the top of the editor. The only view
choice was "Show/Hide preview".

## Decision

- **Where:** an item is edited in the list of its type. The address is the
  list's with `edit=<buffer>` added (`#/items/note?tag=go&id=X&edit=X`); the
  editor takes the place of the item's text, the list stays on the left, and
  the column with properties, attachments and links stays on the right and
  keeps working. A new item has nothing saved yet: list and editor only.
  Choosing another item or changing a filter leaves the editor; its text is
  kept in the buffer, as when leaving the edit page was. `#/edit/<id>` stays
  for events, tasks, journal entries and contacts; an item's buffer opened
  there (an older link) moves to its list.
- **Body only:** the editor shows the item's body. The frontmatter is cut off
  in the frontend (`lib/frontmatter.ts`) after the line that closes it and
  kept as text, byte for byte; what is kept and submitted is always that text
  followed by the body, so `Keep`, `Submit`, validation and the 3-way merge
  are unchanged. "Metadata" shows it in a second editor; it opens by itself
  when saving reports an error outside the body. A text without frontmatter,
  or with an unclosed one, is shown whole.
- **Title:** a field above the editor. Typing in it rewrites the `title:`
  line of the frontmatter only: plain when YAML reads it back as the same
  string, else double-quoted.
- **Views:** Markdown, Split (Markdown left, rendered right) and Preview. The
  choice is remembered on the device; Split by default. In Preview the editor
  stays mounted (undo, cursor). The phone keeps its Text/Preview button.
- **Attachments while editing:** the Attachments panel beside the editor
  has "Insert" per file and "Insert all", which insert references at the
  editor's cursor, and its files can be dragged onto the text (the reference
  goes where it is dropped, on a line of its own). Outside an edit these are
  disabled. Its "Attach…" inserts the new files' references at the cursor
  too, instead of appending them to the saved body, which the edit's save
  would then have to merge.
- Events, tasks, journal entries and contacts are edited as before (whole
  text, own page): their frontmatter holds most of what they are.

## Why

Most of the frontmatter is already edited in the properties column, which
now stays in view, and the list stays in reach while writing. Keeping the
frontmatter as text instead of rebuilding it from fields means the app
cannot lose or reorder a key, and the edit flow on the Go side, which the
CLI shares, does not change. A change made in the properties column while
editing is saved at once; the hidden frontmatter still has the old value,
and the merge on save keeps the column's change unless the frontmatter was
changed for the same key.
