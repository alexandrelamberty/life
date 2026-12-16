# 0089 — Whiteboards are notes marked as boards

2026-12-16 · v0.7.0 (capture and attachments), phase G · Spec sections 5, 12 · builds on 0083, 0088

## Context

v0.7.0 adds a Whiteboards section: Excalidraw canvases where the user
draws and places the item's files, as cards or as previews (the spike,
decision 0083, showed that files work as image elements with a link). A
whiteboard needs a place in the data model. A new item type would be the
plain answer. However, the item type is checked in three places: an
`items.type` CHECK constraint (client and server migrations 0001),
`model.Type` validation and the sync pull. A pull that meets an object it
rejects aborts its whole transaction, so a device left on v0.6 would stop
syncing at the first whiteboard. The user chose a note marked as a board.

## Decision

- **A whiteboard is a note with `board: true`** in its frontmatter. The key
  is an extra key (section 5: `extra`), which every build keeps and
  writes back unchanged. No migration and no new type are needed, and v0.7
  can be released in any order: an older app, the CLI and the website show
  a whiteboard as a note with a picture.
- **The board is one SVG attachment named `board.svg`**, made like a
  drawing (decision 0088): it draws the board and carries its Excalidraw
  scene. The first save puts its reference at the top of the note's body,
  in the same transaction as the attachment (`items.SaveBoard`). Later
  saves replace it (`ReplaceAttachment`), so the note, exports and the
  website show the board as it was last saved. The rest of the body is the
  note's own text.
- **Files on the board are the note's attachments.** *Add files* attaches
  them and places each at the middle of the view. Pictures (PNG, JPEG, GIF,
  WebP, SVG) come as a preview, downscaled to 1600 pixels. Other files come
  as a card: an SVG the app draws with an icon, the name and the size, since
  emoji do not draw inside an SVG image. *Card or preview* switches the
  selected ones. The files menu places an attachment already on the note.
  Each placed file links to `attachment:<id>`; following the link opens the
  file in the app's viewer over the board. Removing it from the board leaves
  the attachment on the note.
- **The app gets a Whiteboards section** (desktop menu, phone's More), with
  + to make one. Lists filter on the key (`ItemFilter.Boards`: `only`,
  `exclude`, or both by default). Notes leave boards out, All and Today keep
  them, and the chip names them *whiteboard*. A board's item view has *Open
  the whiteboard*; its picture in the text has no pen. Opening it as a plain
  drawing would lose the board tools.
- **The CLI has no board commands.** `life note` lists, shows and edits
  boards as notes, and `life note set <id> board=false` turns one back into
  a note.

## Consequences

- A board is as large as its scene plus its previews. Previews are
  downscaled pictures, so a board of many photos grows by a few hundred KB
  per photo.
- Converting a board to another type keeps the key. That is harmless,
  because only notes are boards.
- If a board's picture is removed from the note, the next save makes a new
  `board.svg`. Its reference goes back at the top of the body.
