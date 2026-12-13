# 0055 — A reading layout for the rendered text: alerts, code, headings

2026-12-13 · v0.3.0 (editor and preview), phase B · Spec section 12 · extends decisions 0042, 0054

## Context

The rendered text used the app's compact UI type: 14 px, headings the size
of the app's own titles, bare code blocks, a plain grey quote for every
note to the reader. Long notes read as a form. GitHub, Obsidian and Hugo
share a syntax for call-outs (`> [!NOTE]`) that showed here as a quote
starting with `[!NOTE]`, on the website too. Links to a heading of the
same note (`[see](#set-up)`) went nowhere, as headings had no ids.

## Decision

### Rendered by Go, so every client and the website agree

- **Alerts.** A block quote whose first line is `[!TYPE]` (letters, any
  case; a fold sign `+`/`-` after it is accepted and ignored) and optionally
  a title becomes `<div class="markdown-alert markdown-alert-<type>">` with
  `<p class="markdown-alert-title">` (the title, or the type's name) and the
  quote's content. The marker anywhere else, in code or in a quote's later
  line, stays text. The five GitHub types get their own colour and icon;
  another word looks like a note. The classes are GitHub's, so themes that
  style GitHub's alerts style ours.
- **Code blocks** are framed in `<div class="life-code" data-lang="go">`
  (the fence's language in lower case when it is a plain name, else no
  `data-lang`); indented blocks too. A runnable block (decision 0039) keeps
  its own frame and is not framed twice, so `RunBlocks` reads it as before.
- **Heading ids.** goldmark's slug of the text with the prefix `h-`
  (`## Set up` → `h-set-up`, a second one `h-set-up-1`). The sanitiser
  still allows no `id` from a body except footnote anchors and these, on
  `h1`–`h6` only: the prefix keeps them apart from the app's own ids.

### Shown by the app

- `Markdown.svelte` adds to each code block the language and a Copy button
  over its top right corner (on hover; always on the phone), and to each
  heading a `#` link shown on hover. A `#slug` link scrolls to the footnote
  or the heading (`h-<slug>`) of that name.
- `app.css` gives `.markdown` its own rhythm: a slightly larger size and
  line height, headings in steps with rules under h1 and h2, spacing
  between blocks, tables with a header and stripes that scroll when wide,
  `kbd`, `mark`, `details`, footnotes in a smaller muted size, ticked
  checklist items muted, and checklists without bullets (goldmark marks
  task lists with no class, so the rule finds the boxes with `:has`).
- **Dark highlighting.** `render.ThemedCSS` resets, under the dark scope,
  each token class the light style sets and the dark one does not:
  github-dark leaves punctuation and names to the block's colour, so the
  light style's near-black showed on the dark background.

### The website

`life site build` writes `layouts/_default/_markup/render-blockquote-alert.html`
with the same markup, for alerts only: other block quotes stay the theme's
(Hugo 0.132 or later, where render hooks know alerts; `_default/_markup`
works before and after Hugo 0.146's new layout names). Styling them is the theme's, as
for embeds.

## Why

Alerts are the one call-out syntax several tools share, and rendering them
in Go keeps one meaning for the app, exports and the site. The frames and
ids are markup Go controls; buttons, hover and clipboard stay in the app,
which already mounts viewers into Go's placeholders the same way.
