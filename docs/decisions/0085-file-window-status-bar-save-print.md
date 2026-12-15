# 0085 — A file's window: edge to edge, status bar, Save… and Print

2026-12-15 · v0.7.0 (capture and attachments), phase C · Spec section 12 · extends decisions 0063, 0076

## Context

A popped-out attachment (decision 0063) or file of a share (decision 0076)
showed its viewer inside the window's padding, in the frame it has in the
text: a border, a header with the name, size and buttons, and a footer
saying Escape closes it. The user wanted the preview without the padding,
its text in a status bar of the window itself, and Open, Save… and Print
there.

## Decision

- **Edge to edge.** In a file's window (`quick-file`, `quick-sharefile`:
  `inFileWindow` in `lib/attach.ts`) the viewer's frame (`EmbedFrame`)
  has no border, radius or padding, and the window none either. The
  window's layout rules are in `app.css` under `.quick-file`, shared by
  both pages.
- **Status bar.** The frame's header moves under the viewer: the file's
  icon, name (a file of a share: `share: path` as its tooltip), size and
  what the viewer knows (pages, length, dimensions), a note when something
  went wrong, the viewer's own tools, then *Open*, *Save…*, *Print* and
  "Esc closes". A file the app has no viewer for gets the same frame around
  a line saying so, so every file window looks alike.
- **Save…** asks where to save a copy: `UI.SaveAttachment` for an
  attachment, `UI.SaveShareFile` for a file of a share (the new
  `Embed.save`), with "Saved <name>" after.
- **Print** prints the page: print CSS lets every box between the window
  and the viewer grow to its content, leaves the status bar out and fits a
  picture to one page. Offered for pictures, PDFs, sheets, documents, text
  and rendered files (`canPrint`); not for sound, video, 3D models or files
  without a viewer.
- **PDFs print as images** (the user's choice, 2026-12-15). pdf.js runs in a
  frame sandboxed to scripts only (decision 0037), which `print()` is
  refused in. On Print the window posts `{ print: true }`; the frame draws
  each page again 2000 pixels across (about 240 dpi on A4), answers with
  the pages as PNG blobs, and the window shows them on paper only, one per
  page, and prints. The sandbox stays as it was. The first 200 pages print,
  as many as the viewer shows.

## Why

The frame already holds the file's name, facts and tools; moving them to
a status bar in window mode keeps one component for every viewer, in the
text and in a window. Relaxing the PDF sandbox with `allow-modals` would
also let a crafted PDF open dialogs; drawing the pages again for paper
keeps the frame unable to reach anything.

## Consequences

- WebKitGTK shows the GTK print dialog (printers, Print to File, page
  setup); checked on Xvfb with Print to File: a two-page PDF printed as two
  sharp pages, a picture on one page, no status bar.
- A large PDF takes a moment to prepare: the button says "Preparing…" until
  the dialog opens.
- The phone has no file windows (decision 0034), so nothing changes there.
