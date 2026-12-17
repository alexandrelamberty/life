# 0108 — Whiteboards redesigned: gallery, board text, Present and Export

2026-12-17 · v0.9.0 (redesign), phase J · Spec sections 5, 12, 13 · builds on 0088, 0089, 0098

## Context

The redesign's Whiteboards screen (`docs/mockups/whiteboards-redesign/whiteboards-annotated.png`,
decision 0098) asks for the following.

- A gallery with a live thumbnail of each board, its date and notebook.
  Search covers the text written on the boards.
- The title, notebook and tags edited in place, and *Saved* for autosave.
- Present (frame by frame) and Export (SVG, PNG, PDF), a links count, and
  details and Delete behind ⓘ and ⋯.
- One floating toolbar, sticky notes, a freehand pen, frames, attachments
  on the canvas, properties for the selection only, and zoom, fit and
  undo always in reach, on a dotted grid that fills the window.
- A minimap. It is left out of v0.9.0 (*later*).

Until now (decision 0089) a whiteboard was a note in the Notes-style list.
Its item view had *Open the whiteboard*, which opened the full-window
drawing pad with Cancel and Save. The words on a board lived only inside
`board.svg`'s Excalidraw scene, which is compressed. Search and the list's
filter (decision 0107) could not find a board by them.

## Decision

- **A screen of its own, `#/boards/<id>`.** The gallery is on the left: a
  card per board with its picture, date (*Today 12:47* or the day) and
  notebook, + to make one, and a search. The chosen board fills the rest.
  On the phone, one pane at a time. Older addresses go there:
  `#/items/board` and `#/items/board?id=<id>` redirect, and
  `itemHref('board', id)` is the board's screen. A list of boards with
  other filters (a saved filter) stays an item list. The sidebar, More,
  Go to → Whiteboards, New → Whiteboard and Today's pinned boards open it.
  The item view's *Open the whiteboard* goes there too. ⋯ → *Open as a note*
  shows the board as a note again, for its own text.
- **Thumbnails** are the board's picture, `board.svg`. `ItemSummary.picture`
  carries its attachment ID (`ItemService.List` asks each board for it). An
  SVG attachment is served sandboxed and cannot be an `<img>` source, so
  the gallery reads its text into a blob URL. In the dark theme the picture
  is inverted as Excalidraw inverts the canvas.
- **The words on a board are kept beside it.** On each save the frontend
  collects the text elements (labels of shapes and arrows are text
  elements) and the names of frames. They are taken in reading order,
  once each, and passed to `ItemService.SaveBoard(id, data, text)`. The
  text is stored in the note's frontmatter as the extra key `board_text`,
  at most 16 KB, and an empty board leaves the key out. The picture, the
  body's reference and the key change in one transaction
  (`items.SaveBoard`), with one outbox row. The client's search index reads
  the key with the body (`search_fts`), and `ItemFilter.Text` matches it.
  Board summaries use it as their excerpt after the note's own text.
  An extra key needs no migration and syncs like the rest of the note. The
  server and other devices index it as they index the note. Reading the
  scene from the blob would not work there, because the store's index
  never reads attachments and a device may lack the blob.
- **Autosave.** A change to the drawing (not the view or the selection)
  saves 1.5 s after the last one. Changes also save when the window hides,
  when another board is chosen, and with Ctrl+S. The header says *Not saved
  yet*, *Saving…*, *Saved* or *Not saved*. If the reference to the picture
  was taken out of the note's text, the next save puts it back at the top.
- **The header.** It has the following.
  - The title as a field, saved on Enter or when it loses focus.
  - The notebook as a chip with a menu that moves the board.
  - The tags as chips with *+ Tag*.
  - The save state.
  - ⋯: *Open as a note*, *Fit the whole board*, Delete.
  - ⓘ: the Details column, with Properties, Links and Attachments, as in
    the item view.
  - *N links*: links and backlinks.
  - Export and Present.
- **Excalidraw in the app's style.** Its CSS variables take the app's
  accent, surfaces, borders, radii and font. Its main menu and library
  button are hidden. The selection's properties sit on the right under the
  board's tools. Boards draw with clean lines (roughness 0), Nunito and
  round corners by default. The canvas is transparent, over a dotted grid
  that moves and scales with the view (`onScrollChange`). The saved
  picture and exports are drawn on white. The footer keeps zoom and undo /
  redo and gains *Fit*.
- **The board's tools** float at the canvas's top right: a sticky note
  (yellow, or pink, green or blue from its menu) and *Add files*. Then the
  board's files, *Card or preview* (decision 0089), and *Link to a note…*.
  The last links the selected shapes to an item chosen by search. The
  element's link is `item:<ID>` and a click on it opens the item. The item
  is also added to the board's `links`, so it is counted and backlinked.
- **Present** puts the board over the whole window in Excalidraw's view
  mode. It shows the frames one at a time, filling the view. Frames are
  ordered in rows from the top, each row from the left. A board without
  frames is shown whole. →, Space and PageDown go forward; ←, PageUp and
  Backspace go back; Home and End jump; Esc stops. Leaving gives back the
  view from before.
- **Export.**
  - *SVG picture*: the board with its scene, so Excalidraw opens it.
  - *PNG picture*: twice the board's size.
  - *PDF*: a page per frame (or the whole board), each page a JPEG of
    the frame, its longer side 842 pt. A small writer in `lib/pdf.ts`
    makes it, with no library.

  On the desktop a save dialog asks where (`shell.SaveData`). The phone
  has no such dialog, so the file is attached to the board.
- **The drawing pad** keeps drawings only. Its board buttons moved to the
  screen. `SketchRequest.board` is gone.

## Consequences

- The note's frontmatter shows `board_text` in the CLI and the editor. It
  is rewritten on the next save of the board, so an edit to it there does
  not last.
- Every autosave is a new `board.svg` attachment and blob, as each Save
  was before, only more often. The old one is deleted in the same
  transaction, and blobs without references are pruned as before.
- Frames clip only their own contents while presenting. Shapes outside any
  frame can show at the edges of a slide.
- Not built (*later*): the minimap and the mockup's sticky note and frame
  buttons inside Excalidraw's own toolbar (Excalidraw takes no custom
  tools; the sticky note is in the board's tools, and the frame tool is
  under the toolbar's ⋯ or F). Also later: snapping beyond Excalidraw's
  own, and a title and close button on the properties panel.
