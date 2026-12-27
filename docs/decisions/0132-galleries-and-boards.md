# 0132 — Galleries and whiteboards on the website

2026-12-21 · v0.11.0 · Builds on 0127, 0089 · Spec sections 5, 11, 15

## Context

Photos had no place of their own on the site: a note with images showed
them one under another, at full size, with their EXIF data, GPS included.
Whiteboards were published as a rendered SVG in the page, too small to
read when the board is large.

## Decision

- **A `gallery` item type** in the website family (0127), with the website
  fields only. **Its body is the photo list**: one line
  `![caption](attachment:<id>)` per photo, with any text between them. Order
  and captions are text, so they merge (diff3) and sync as any body, and an
  old client shows a gallery as a note with images. No separate photo
  field: two lists to keep in step would be worse than one.
- **Attaching an image to a gallery always adds its line** at the end of the
  list (`items.AppendPhoto`, in the attachment's transaction), whatever the
  caller asked: the app's drop, `life gallery attach`. An SVG is a drawing
  the app renders (0058), not a photo.
- **On the site** consecutive photo lines (blank lines between included)
  become one `life-gallery` shortcode with a `life-photo` per photo: Hugo
  makes thumbnails (auto-oriented, 800 px), a click opens a lightbox
  (`<dialog>`, ‹ › and arrow keys, swipe). Text between photos ends a grid.
  A whiteboard's picture (its `board.svg`, as the app refers to it) becomes
  the `life-board` shortcode: drag, wheel and pinch zoom, buttons, full
  screen; the picture alone without script. Styles and script are inline,
  once per page, so any theme shows them; the classes `life-gallery*`,
  `life-lightbox*`, `life-board*` are the theme's to restyle.
- A gallery's first photo and a whiteboard's picture are `params.cover`
  when none is chosen. A section that takes only galleries and whiteboards
  starts with `{{< life-thumbs >}}`, its pages as thumbnails of their
  covers; the section page stays the user's to change.
- **GPS stays private.** Every JPEG, PNG and WebP copy a build puts in a
  bundle has its location removed: the EXIF GPS IFD is emptied in place
  (entries and values zeroed, so no offset moves and the orientation,
  camera and date stay), an XMP packet or PNG text chunk naming GPS (or
  compressed, which cannot be checked) is dropped. The copy is written as
  data, so the manifest records its own hash. Attachments are not changed.
  A file the stripper cannot read is copied as it is.
- A new site gets a `/galleries/` section. MCP has a `galleries` toolset.

## Consequences

- Thumbnails take Hugo's image processing at build time; WebP and SVG
  pictures are shown as they are, not resized.
- A whiteboard published before shows the viewer instead of the inline SVG
  at the next build; `board.svg.json` is no longer written.
- The site's own list of a whiteboards or galleries section still shows
  below the thumbnails; take the shortcode out to keep only the theme's.
