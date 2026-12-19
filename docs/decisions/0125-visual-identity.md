# 0125 — A visual identity: the "L." monogram

2026-12-19 · v0.10.0 · Spec section 12 · Builds on 0034, 0046, 0115

## Context

The desktop and Android apps still had Wails' default icon, a black "W",
for the window, the packages, the tray and the launcher. Only the browser
extension (0115) and the menu's header had a mark of their own: a green
tile with the letter L, set in whatever font the system had. The README had
no picture, and the repository no social preview.

## Decision

- The mark is an L with round ends and a dot where its arm would rise:
  "L." for Life. It is geometry, not a letter of a font, so it looks the
  same everywhere. Of four directions drawn (a day ring, this monogram, a
  grid of four tiles, a leaf), it is the one that carries on the L the app
  and the extension already showed, and stays legible at 16 px.
- The app icon is the mark in white on a tile of the app's accent green
  (`#2e6b53`, `--accent` of the light theme), corner radius 22 %. Light
  (off-white tile, green mark), dark (`#2b2c2f`, mint mark) and mint
  (`#5db38c`, dark mark) variants exist for places that need them.
- Icons at 32 px and below (tray, favicon, the extension's 16 and 32) use
  the same tile with the mark 1.3 times bigger. The tray shows the coloured
  tile, not a monochrome mark, so it reads on light and dark panels alike.
- Android gets an adaptive icon (API 26+): the accent green behind the mark
  as a vector, the same vector as the monochrome layer of themed icons
  (Android 13), and PNG fallbacks per density for older launchers. The
  notification icon stays the bell (0093).
- The README opens with a banner, light or dark by the reader's GitHub
  theme; `docs/brand/social-preview.png` is the repository's social preview.
- One script, `docs/brand/build.py`, draws every picture from the mark's
  path; the SVG sources sit beside it. macOS's `appicon.icon` (Icon
  Composer) keeps Wails' file: macOS is no target.

## Consequences

- To change the mark or its colours, edit `build.py`, run it, then
  `wails3 generate icons` for the `.ico` and `.icns` (docs/brand/README.md).
- The menu's header draws the mark as an SVG in `--accent`/`--accent-fg`,
  so it follows the theme as before.
