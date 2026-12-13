# 0076 — Files: a file manager over the network shares

2026-12-13 · v0.5.0 (devices and backup), phase H · Spec sections 12, 13 · builds on decision 0075

## Context

The user asked for a "Files" entry in the apps' menu: the NAS's files, opened
like an item. Decision 0075 gave every device its shares and one `FS`
interface over SMB, WebDAV, SFTP and folders. Files is the page that uses it.

## Decision

**A screen, not a sync.** Files lists a share's folders and acts on its
files where they are. Nothing is copied into Life unless asked (*Attach to an
item*), so a share of photos does not grow the database or the server.

**`FileService` (app/services/files.go).** `List`, `Stat`, `Mkdir`, `Rename`,
`Remove` (a folder with all it holds), `Upload` (paths from a dialog or a
drop), `UploadData` (base64, the phone's picker), `Save` (to a path from a
save dialog), `Open` (a copy under `open/share/<hash>/<name>` in the state
directory, made again each time: the file may have changed, then the
default program) and `AttachTo` (read from the share into `items.Attach`,
the reference added at the end of the text). Paths are checked with
`shares.Clean`; names may not hold `/` or `\`.

- **Connections are kept.** Connecting to an SMB or SFTP server costs more
  than listing a folder, so each share's `FS` is kept for five minutes after
  its last use. An error that is not the path's (not found, exists, invalid)
  drops it and the call connects once more. A write is never tried again on
  a new connection (it would leave its first part beside a second copy):
  the part is removed. Saving or forgetting a share drops its connection.
- **An upload never replaces a file.** A name the folder has gets a number:
  `photo (2).jpg`. A rename onto another file is refused, except a change of
  case.
- Folders first, then files, by name regardless of case.

**Viewers: the attachments' own.** A file of a share gets every viewer an
attachment gets, chosen the same way (`render.KindOfFile`, the type from the
file's extension with a built-in table, as Android and Windows have no
system one). Those that read the file from a URL read
`/sharefile/<share>/<path>`, served with the rules of `/attachment/<id>`
(decision 0032): only the inline types as themselves, everything else as a
download; a sandbox CSP and `nosniff` on every answer, so an HTML or SVG file
on a share cannot run script with the app's rights. Those that need Go
(sheets, DOCX and ODT, rendered Markdown, HTML and SVG) read it through
`FileService.Sheet`, `Document` and `RenderFile`, which share their code with
`ItemService`'s; the `Embed` carries the share and path and
`lib/embeds/source.ts` picks the source. A Markdown file is rendered as an
item's text (`render` rather than `text`). The `Embed` also gained optional
`open` and `popOut`, which replace the attachment's actions; a share's SVG is
not offered to the sketch pad, which replaces attachments.

**A folder tree.** On the desktop the page has three columns: every share's
folders as a tree, the folder's contents, the file. The tree reads a folder's
subfolders when it is opened, opens the way down to the folder shown, and
reads a folder again after a change in it (new folder, rename, delete,
refresh). The phone keeps one pane at a time and a menu of shares.

**Pop out.** As an attachment (decision 0063): a floating window per file,
`#/quick-sharefile/<share>/<path>`, its viewer filling the window.

**Phone.** The same page, one pane at a time; uploads come from the system's
picker. Opening in another app, popping out and saving a copy are not there
(no `OpenFiles`, one window, no save dialog).

## Consequences

- Files over a slow share are as slow as the share: nothing is cached but
  the connection. A video is read whole before it plays (the players use a
  `blob:` URL), as an attachment is.
- Deleting on a share is for good; the dialog says so.
- Later: copy and move between folders and shares (dragging in the tree), sort by date or size,
  thumbnails, a file's text edited in place, opening a file in another app on
  Android (needs a FileProvider, as attachments do).
