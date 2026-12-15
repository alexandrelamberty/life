# 0086 — Moving files in Files, inside a share

2026-12-15 · v0.7.0 (capture and attachments), phase D · Spec section 12 · extends decision 0076, follows decision 0079

## Context

Files (decision 0076) could rename and delete a file of a network share but
not move it: reorganising a folder meant downloading and uploading again.
The user's choices (2026-12-15): move by dragging, by selection and with
*Move to…*; only inside Files (not dropped from the file manager, not
dragged into an item); and, of the two ways asked, **within one share**:
a move between two shares (copy, then delete) is *later*.

## Decision

- **`FileService.Move(share, paths, toDir)`** renames each file or folder
  into `toDir` with the share's own move (`shares.FS.Rename`: `os.Rename`,
  SFTP rename, WebDAV `MOVE` with `Overwrite: F`, SMB rename), so a move is
  instant and a folder takes all it holds. It answers a `MoveResult`: how
  many moved, how many were in `toDir` already (left alone), the names
  `toDir` holds already (not moved: nothing is replaced), the ones that
  failed with why, and the moved entries where they are now. Each path is
  moved on its own: one failing leaves the others moved. Refused as a whole:
  the root, a folder into itself or below itself, `..`, a `toDir` that is
  missing or a file.
- **Move to…** on a row (beside Rename and Delete), over the file shown,
  and in the selection's bar: a dialog (`MoveToFolder`) that starts in the
  folder shown, goes down by a folder's name and up by the path, makes a
  *New folder…* there, and moves with *Move here*. Folders being moved are
  shown but cannot be opened; *Move here* is off where nothing would move.
  On the phone too.
- **Selection (desktop):** Ctrl+click and Shift+click select rows, files and
  folders (`lib/move.ts`, as decision 0079); Escape clears; the bar
  ("N selected", *Move to…*, *Clear*) takes the count line's place, so no
  row moves.
- **Dragging (desktop):** a row drags itself, or the selection when it is
  in it (`application/x-life-move-file`). It drops on a folder of the list,
  a folder of the tree (of the same share; a closed one held over for 0.7 s
  opens) or a folder of the path above the list. A target that would move
  nothing, or a folder into itself, takes no drop (`canMoveInto` in
  `lib/files.ts`).
- The notice says what happened (`moveNotice`): "Moved 2 items to docs",
  "1 already there", "docs already has b.txt: not moved", or why one failed.
  The list and the tree read the folders again; a file shown that moved is
  closed.

## Consequences

- Moving between shares is *later*: Move to… lists only the share shown,
  and another share's folders take no drop.
- A move on a share that ignores case (SMB) refuses a name that differs only
  in case from one in the folder, as Rename does.
- Checked on Xvfb with a folder share: two selected files dragged onto a
  folder of the list, a folder dragged onto a folder of the tree, a file into
  a folder that opened while held, Move to… into a folder made in the
  dialog, and a file dragged onto the share in the path.
