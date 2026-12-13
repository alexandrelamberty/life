# 0058 — Rendering code blocks and files

2026-12-13 · v0.3.0 (editor and preview), phase E · Spec section 12 · extends decisions 0037, 0039, 0055

## Context

A note about a web page, a template or an icon holds HTML, Markdown or
SVG as code. To see what it looks like you copied it elsewhere. Attached
HTML and SVG files were links: SVG can hold script, so it was never shown,
and `![x](attachment:<svg>)` was a broken image, as the app does not serve
SVG inline.

## Decision

### Syntax, as for Run

A fenced block whose info string is `<language> render`, the language
`markdown` (or `md`), `html` or `svg`, shows its code and, under it, what
it renders to. The marker is the second word, so other tools highlight
the block as its language; a plain ` ```html ` block stays code. The
`render` shortcode does the same for an attached `.md`, `.html` or `.svg`
file; `{{< attachment >}}` picks it for HTML and SVG files (by type, or by
extension for files stored with a generic type), and `items.Reference`
writes that shortcode for them. Markdown files keep the `text` viewer,
which already renders them. `.html` and `.htm` now attach as `text/html`.

### Rendered by Go, when the body is

`render.Rendered(kind, src)`, also behind `ItemService.RenderFile`:

- **Markdown** is rendered as a body of its own, marked nested: its run
  blocks stay code, its task boxes get no number (they do not tick), and
  render blocks inside it stay code. Nothing in it can act on the outer
  body, whose `RunBlocks` and `TaskBoxes` never see it.
- **HTML** goes through the body's sanitiser, then is parsed as the
  content of a `div` and written again (`golang.org/x/net/html`, already a
  dependency), so a stray `</div>` cannot leave its box.
- **SVG** becomes `<img class="life-svg" src="data:image/svg+xml;base64,…">`:
  an image runs no script and loads nothing.
- At most 1 MB of source. An error (an SVG that is not one) shows in place
  of the output.

The output sits in `<div class="life-rendered-output">` after the block's
framed code, inside `<div class="life-rendered" data-lang>`; the app labels
it "Rendered". The body's sanitiser now allows `data:` URLs of images
(bluemonday's `AllowDataURIImages`: image types, base64), which office
documents needed too (decision 0057): a `data:` link leads nowhere in the
app.

### The website

`life site build` adds a `life-rendered` shortcode after a render block:
HTML and SVG rendered and sanitised by the build as in the app, Markdown
left for Hugo to render (`RenderString`). Attached HTML and SVG files are
rendered into a JSON file in the bundle, as documents are; Markdown files
are rendered by Hugo from the bundle's copy.

## Why

Rendering in Go with the same sanitiser keeps one meaning on every client
and the site, and needs no frame or script: the risks of HTML and SVG are
the ones the body sanitiser and an `<img>` already handle. The nested mark
is what keeps a Markdown sample harmless: a run block or checklist shown
as an example must not run or tick the note's own.
