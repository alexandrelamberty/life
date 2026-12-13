# 0056 — Diagrams and math, in the app and on the website

2026-12-13 · v0.3.0 (editor and preview), phase C · Spec section 12 · extends decisions 0042, 0055

## Context

Notes hold flows, sequences and small graphs, and formulas. Written as
Mermaid, Graphviz (DOT) or TeX they showed as code. The app works offline
on the desktop and the phone, and a note synced from elsewhere must not be
able to run script; the website is static and theme-agnostic.

## Decision

### Syntax

- ` ```mermaid ` blocks are Mermaid; ` ```dot ` and ` ```graphviz ` are DOT.
- Math is TeX as Pandoc, GitHub and Obsidian write it: `$…$` inline,
  `$$…$$` displayed within a line, a block from a line `$$` to the next
  (or one line `$$…$$` alone), and ` ```math ` blocks. An inline `$` opens
  only before a character that is not a space and closes only after one,
  at a `$` not followed by a digit, on the same line, never across a
  backtick: "$5 and $10" stays text. `\$` is a dollar. A `$$` block left
  open ends with its container, like a fenced block. `render.MathAt` and
  `render.MathBlockLine` hold these rules; the renderer and the website's
  rewrite both use them.

### core/render

Diagrams keep their highlighted source inside
`<div class="life-diagram" data-kind="mermaid|dot" data-lang>`; math
becomes `<span class="life-math">` or
`<div class="life-math life-math-display">` holding the escaped TeX. No new
attribute passes the sanitiser. Without the app, a reader sees the source.

### The app

`lib/diagrams.ts` loads each library the first time a body needs it
(mermaid 12, @viz-js/viz 3, KaTeX 0.18, the version mermaid uses, so it is
bundled once) and caches drawings by source and theme, so the editor's
preview does not redraw what did not change.

- **A diagram is an image.** Mermaid (`securityLevel: 'strict'`, plain SVG
  labels) and viz.js draw SVG, which is shown as an `<img>` from a `data:`
  URL: an image runs no script and reaches nothing, whatever the SVG
  holds. The SVG is sized from its viewBox; CSS keeps it within the text.
  Mermaid draws in its dark theme in the dark theme; Graphviz, black on
  white, is inverted. A theme change redraws.
- **Math is KaTeX's HTML** with `trust: false` (no `\href`, `\url`,
  `\htmlClass`…), `throwOnError: false` (an error shows the TeX in red),
  and limits on size and macro expansion.
- The code button over a diagram shows its source; Copy copies it. An
  error shows the source and the library's message.
- Cost: the app's frontend grows by about 8.6 MB (mermaid's diagram types
  and layout engines, viz.js's WebAssembly, KaTeX's fonts). Nothing loads
  until a body has a diagram or a formula.

### The website

- **Math** is rewritten by `life site build` into the `life-math`
  shortcode, which Hugo typesets as MathML with `transform.ToMath` when it
  builds (Hugo 0.132 or newer): no script or stylesheet on the site.
  ` ```math ` blocks go through a code block render hook that does the
  same.
- **Diagrams** go through code block render hooks for mermaid, dot and
  graphviz, which put the source in `div.life-diagram` and load
  `static/life/diagrams.js` once per page. That script draws each diagram
  as the app does, to an `<img>`, loading `mermaid.min.js` or
  `viz-global.js` from the same folder the first time. A content root with
  a published diagram gets the three files; the build removes them with
  the last diagram. They come from the site, never a CDN, at the versions
  the app uses: `scripts/vendor-site-js.sh` copies them from the app's
  `node_modules` into `core/site/sitestatic/life`, gzipped (2.1 MB in the
  `life` binary, about 7 MB written out).

## Why

Rendering in the client keeps Go's output and sanitiser fixed and works
offline; showing diagrams as images makes the libraries' large surface
harmless for data the user did not write on this device. MathML on the
website needs nothing from the theme or the visitor. Serving the diagram
scripts from the site costs size but keeps visitors' browsers from
contacting a third party, as chosen for this phase.
