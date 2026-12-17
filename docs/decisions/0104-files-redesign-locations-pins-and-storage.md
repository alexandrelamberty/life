# 0104 — Files redesigned: locations, pinned folders and storage use

2026-12-17 · v0.9.0 (redesign), phase I · Spec section 12 · builds on decisions 0075, 0076, 0086, 0098

## Context

The redesign's Files (`docs/mockups/files-redesign/files-annotated.png`,
decision 0098) asks for:

1. locations with their protocol and an online dot, + to add a share;
2. a compact tree with the open folder highlighted and system folders
   (#recycle, ._DAV) hidden by default;
3. pinned folders, for the places you go back to;
4. storage use per share, amber when it gets full;
5. the path as the title, each part a way up;
6. a search inside the folder, a list / grid switch, refresh, new folder
   and Upload;
7. sortable columns (name, kind, size, modified), coloured type badges, and
   on hover download, link and more;
8. several selected at once to download, move, link or delete, and files
   dropped anywhere to upload;
9. the preview with Open, Download, Link to…, Rename, Delete under ⋯;
10. a real page preview with thumbnails and zoom, then details, linked
    notes, tasks and events, and tags.

The user kept storage use, tags and "Linked to" in (decision 0098). Items
9 and 10's tags and links are decision 0105; this note covers the rest.

The old screen had a tree of every share's folders, a folder list in a
fixed-width column with a count, and the file in a large viewer with a row
of icon buttons.

## Decision

- **Whether a share answers.** `FileService.Status(share)` stats the
  share's root through the kept connection (decision 0076), within ten
  seconds, and answers `Online` with the error when it is not: a share that
  does not answer is a state, not an error. The page asks each share when it
  opens and on Refresh, and draws a green or red dot (grey while asking).
- **Storage use: `shares.UsageOf(ctx, fs)`**, an optional `UsageFS`
  interface each protocol implements as it can:
  - a folder: `statfs` (Unix, Android) or `GetDiskFreeSpaceEx` (Windows,
    `golang.org/x/sys/windows`); other platforms say nothing;
  - SMB: FileFsFullSizeInformation of the share's folder (go-smb2's
    `Statfs`), as the server counts it for this user, so a quota shows as
    the size;
  - SFTP: the `statvfs@openssh.com` extension (OpenSSH has it);
  - WebDAV: a Depth 0 PROPFIND for the RFC 4331 properties
    `quota-used-bytes` and `quota-available-bytes` (Nextcloud, ownCloud,
    Synology, Apache with quotas); a negative available (Nextcloud's "no
    quota") says nothing.

  Used is total minus what is available to the user, so the filesystem's
  reserve counts as used, as a file manager shows it. A share that cannot
  say (`ErrNoUsage`) is left out of Storage. The bar is the accent, amber
  from 70 % and red from 90 % (`storageLevel`).
- **System folders** are names starting with `.`, `#`, `@`, `$` or `~`
  (dot files, Synology's #recycle and @eaDir, QNAP's @Recycle, `._DAV`,
  `$RECYCLE.BIN`) and System Volume Information, lost+found, Thumbs.db and
  desktop.ini (`isSystemName`). The tree and the list hide them behind "N
  hidden folders · Show"; the choice is kept on the device (localStorage).
  A hidden folder on the way to the folder shown stays in the tree.
- **Pinned folders** are a device setting, like the shares: `files.pinned`
  in the settings table, a JSON list of share and path
  (`Client.PinnedFolders`, `SetPinnedFolders`: paths cleaned, repeats
  dropped, at most 50, only this device's shares). They are not synced: a
  share's name means nothing on a device that does not have it. Renaming,
  moving or deleting a folder in Life moves or drops the pins on it and
  below it (`movedPath`, `movePins`, pure and table-tested); removing a share
  drops its pins.
- **The folder.** Its path is the title. The search filters the listed
  entries by every word of the name or a `#tag`. Columns sort with folders
  first, ties by name, unknown dates last (`sortEntries`); a new column
  starts ascending, size and date descending. The sort and list / grid are
  kept in localStorage. Folders show their number of items
  (`FileService.Counts`: one listing per subfolder, at most 200, after the
  list is shown). The grid shows pictures under 15 MB as themselves and
  other files as their badge.
- **Type badges** (`TypeBadge`, `lib/files.ts`): the extension's letters
  (DOCX → DOC, JPEG → JPG) on a tint of the family's palette colour: PDF
  red, images purple, Word and Writer blue, sheets green, slides orange,
  audio and video pink, text and code teal, archives yellow. The Kind column
  names the family ("JPEG image", "Spreadsheet").
- **The selection.** A check box per row (and the header's for all) or
  Ctrl/Shift+click; the bar at the bottom has Download, Move, Link to… and
  Delete. Download of several asks for a folder once and copies into it
  (`FileService.SaveInto`), numbering a name the folder has, as an upload
  does. Delete of several asks once.
- **The page preview** (`PdfPreview`): the same sandboxed pdf.js frame as
  attachments (decision 0037) takes three more messages: `goto`, `zoom`
  (the pages drawn z times the frame's width) and `thumbs` (each page drawn
  small, answered as PNG blobs, at most 50); it reports the page in view.
  Nothing new runs with the app's rights.
- **Layout.** Locations 17 rem (19 from 1600 px, resizable as before), the
  folder, and the file in a 28 rem pane (34 rem from 1600 px) that scrolls:
  header, actions, preview, details, Linked to, tags. The Kind column goes
  when the window is narrower than 1500 px and a file is open. The phone
  keeps one pane at a time and the menu of shares, without the locations
  pane, the grid or thumbnails.

## Consequences

- The page asks every share whether it answers when it opens: a share that
  does not answer costs one connection attempt (up to ten seconds) in the
  background, and the dot stays grey meanwhile.
- Pins live on one device. Syncing them, with the shares, is *later*.
- A folder's item counts cost one listing per folder; over a slow share they
  arrive after the list.
