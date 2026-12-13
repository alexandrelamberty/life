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

**Viewers.** A file is shown at `/sharefile/<share>/<path>` with the rules of
`/attachment/<id>` (decision 0032): only the inline types are served as
themselves, everything else as a download; a sandbox CSP and `nosniff` on
every answer, so an HTML or SVG file on a share cannot run script with the
app's rights. The page mounts the shortcode viewers that read a file from its
URL (image, PDF, audio, video, text, STL model; a CSV as text); the viewers
that read an attachment by its ID (sheets, office documents, rendered HTML and
SVG) are not offered, and those files open in their program. The `Embed` of a
viewer gained optional `open` and `popOut`, which replace the attachment's
actions.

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
- Later: copy and move between folders and shares, sort by date or size,
  thumbnails, a file's text edited in place, opening a file in another app on
  Android (needs a FileProvider, as attachments do).
