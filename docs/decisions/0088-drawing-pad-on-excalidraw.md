# 0088 — The drawing pad on Excalidraw

2026-12-15 · v0.7.0 (capture and attachments), phase F · Spec section 12 · replaces the pad of decision 0059, builds on 0083

## Context

The user chose, for v0.7.0, Excalidraw (MIT) for drawing in items and for
the whiteboards to come (phase G), rather than growing the sketch pad of
decision 0059 (pen, marker, eraser). The spike (decision 0083) found that
Excalidraw 0.18 runs offline in WebKitGTK and Android's WebView and that
one SVG can show the drawing and carry its scene.

## Decision

- **The pad is Excalidraw.** `DrawingPad` covers the window as the sketch
  pad did, with a bar (title, Cancel, Save) over Excalidraw's own canvas and
  tools: hand, selection, rectangle, diamond, ellipse, arrow, line, pen
  (pressure kept; a pen once seen turns touch off, Excalidraw's pen mode),
  text, image, eraser, the shapes library, undo and redo. Its theme follows
  the app's. Loading, saving and exporting files, the theme switch and the
  AI features are hidden: the app saves.
- **Still one SVG attachment.** Save exports the scene as SVG with the
  scene embedded (`exportEmbedScene`) and the used fonts inlined, white
  background, 16 px around the drawing; it is attached and inserted at the
  cursor (new) or replaces the attachment (edited), as before. The note, the
  CLI's exports and the website show it as an image; the pen over it opens
  it again (`isDrawingSVG`: the SVG carries
  `payload-type:application/vnd.excalidraw+json`). Saving with nothing
  drawn says so. Cancel after a change asks first (`getSceneVersion`).
- **Old sketches are converted on open.** An SVG with the old
  `<metadata id="life-sketch">` (still read and checked by `fromSVG`) opens
  as Excalidraw freehand lines in the same place (`sketchElements`): a pen
  keeps its pressure (or simulates it, as it was drawn without), its width
  is `size / 4.25` (Excalidraw draws a freehand line 4.25 × its stroke
  width), a marker is three times as wide at 35 % opacity with an even
  width. Saving writes it as a drawing; until then the old file is kept.
- **Text shows at once.** WebKit draws an SVG image before its embedded
  fonts load and does not draw it again: the text of a drawing just saved
  was invisible until the page was opened again. The export's `@font-face`
  rules get `font-display: swap` (`swapFonts`), so text shows in a fallback
  font until the font loads.
- **Loaded when opened.** Excalidraw and React 19 are a chunk of their own
  (about 1.3 MB of script, 140 KB of CSS) imported when the pad opens; the
  app's main bundle does not grow. Its fonts (about 0.5 MB) are served from
  the app at `/fonts/` (`EXCALIDRAW_ASSET_PATH = "/"`), copied into the
  build by a Vite plugin; Xiaolai (13 MB, Chinese, Japanese and Korean) is
  left out, such text uses a system font. Nothing loads from a CDN.
- `perfect-freehand` and the old pad's code (strokes, eraser, history) are
  gone.

## Consequences

- Checked on the desktop (Xvfb, WebKitGTK 2.54): an old sketch opened as
  its three strokes (pen with pressure, marker, pen without); a rectangle
  and text in Excalifont added offline; saved as one 9.7 KB SVG with the
  scene and the font, which replaced the attachment and opened again with
  its elements; a new drawing inserted at the cursor; Cancel after a change
  asked first, without a change closed. The phone and tablet (touch, pen)
  are checked on the devices.
- `npm audit` reports advisories in Excalidraw's dependencies (katex,
  lodash-es, nanoid); the pad renders only what the user draws, offline.
- The shapes library's *Browse libraries* link needs the network
  (libraries.excalidraw.com); everything else works offline.
- Phase G (whiteboards) builds on this pad: file cards as image elements
  with links (decision 0083).
