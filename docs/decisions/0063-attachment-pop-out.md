# 0063 — Open an attachment, or pop its viewer out into a window

2026-12-13 · v0.4.0 (views), phase D · Spec section 12 · extends decisions 0037, 0047

## Context

In the rendered text, a link to an attachment is a chip with the file's
icon and size; clicking it opens the file in its default program. A
shortcode shows the file in a viewer framed in the text (decision 0037),
with an Open button. To look at a sheet or a PDF bigger, or beside another
note, the user had to open it in another program; the app's own viewer
stayed in the text, as wide as the item's column.

## Decision

**Two buttons beside each attachment link.** After the chip: *Open* (the
default program, as clicking the chip does) and *Pop out*, which shows the
file in a window of its own with the app's viewer. A viewer's frame gets
*Pop out* beside its Open button. Only on the desktop: the phone has one
window and opens no other program (decision 0034). Pop out is offered only
for files the app has a viewer for (not archives and other files only
their program shows: `canPopOut` in `lib/attach.ts`, by `fileKind`), and
not inside a popped-out window. Missing attachments get neither.

**The window shows what the text shows.** `UIService.OpenFile(attID)`
opens `#/quick-file/<id>`, whose page asks `ItemService.FileView(attID)`:
Go renders the shortcode `{{< attachment <id> >}}`, so the viewer is the
one `core/render` picks for the file's type, in the same frame (name, size,
the viewer's tools, Open). The viewer fills the window: the shortcode is
rendered with `height=100%` and every box between the window and the
viewer stretches, so a PDF, a sheet, a document or a text file takes the
window's height (and scrolls inside it), and a picture or a video scales
to fit the window both ways. A file with no viewer shows its name, a note
and Open. Escape closes the window. Its title is the file's name and "— Life",
for the window manager's bar and Alt+Tab.

**One window per file, made when asked.** Unlike the quick windows
(decision 0047), which are made ahead and reused, a file's window is made
when it pops out (960×760, floating: a dialog on X11, centred on the
working screen) and closed for good. Popping out a file whose window is
open brings that window to the front. Several files can be open side by
side.

## Why

The viewer components already take an attachment and nothing else, and Go
already knows which viewer a file gets; rendering the shortcode in the new
window reuses both, so a popped-out sheet has its tabs and a PDF its
pages. Windows made on demand cost nothing while unused; files are popped
out now and then, unlike the palette.

## Consequences

- Images placed in the text (`![name](attachment:<id>)`) have no chip and
  no buttons; a shortcode of the image (`{{< image <id> >}}`) has the
  frame's Pop out. Buttons over placed images are *later*.
- On Wayland the window is placed by the compositor, as the quick windows
  are.
