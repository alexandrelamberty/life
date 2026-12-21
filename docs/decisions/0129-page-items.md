# 0129 — Pages of the website as items

2026-12-21 · v0.11.0 · Builds on 0042, 0052, 0127 · Spec sections 5, 10, 11, 12

## Context

The site's own pages (home, about, a CV, a section's introduction) were
files in the site folder: `_index.md` written once by a build, then the
user's, edited in Settings → Website → Pages and files (0042, 0052). They
lived on one computer, outside sync, search, links and the editor.

## Decision

- **A `page` item type** in the website family (0127): the website fields
  plus `section` (the site section it belongs to; empty = the site's home,
  or the `home` section with a site per section), `path` (its place in that
  section: empty = the section's own page, else up to four levels of
  `[a-z0-9][a-z0-9_-]*` joined with `/`), `menu` (`true` = in the main
  menu) and `weight` (−10000 to 10000).
- **Placement.** A page does not match sections by type: it goes where its
  section and path say. A section's own page is a branch bundle
  (`_index.md`), any other a leaf bundle (`<path>/index.md`). With a site per
  section, a page section's own page is its site's home. The oldest page
  keeps a place two pages want; the other, and a page whose section is not in
  `site.toml`, is reported with the items no section takes. An item whose
  slug a page's first level takes gets the usual ID suffix. Archived pages
  are off the site.
- **A section page you wrote stays yours.** When a page item takes a
  section page that a build did not write, or that you changed since, the
  build stops (`ErrPageFile`) and says to move it into Life.
- **Menu in the page's frontmatter.** A page with `menu: true` gets Hugo's
  own `menu: {main: {name, weight}}`, which Hugo merges with the menu Life
  generates from the sections; `weight` is also the page's weight.
- **Links between pages** are relative from the page's folder (`Page.Dir`),
  whatever its depth; between sites of their own they stay absolute.
- **Moving the files in:** `life site import-pages <dir> [--dry-run]
  [--notebook n]` and *Move pages into Life…* in Settings → Website. Every
  page file you wrote (a page section's pages, an items section's
  introduction, with one site the pages in `content/` outside the sections)
  becomes a published page item at its place: frontmatter `title`,
  `description` (the summary), `date`, `draft`, `weight`, `menu` and `tags`
  fill its fields, other keys become extra keys. The bundle's files become
  attachments and the body's links to them (`](photo.jpg)`, `src="photo.jpg"`)
  point at them. The file is removed once its item is saved. A file a build
  wrote and nobody changed, a path Life cannot hold (capitals, spaces) and a
  place a page item already has are left as they are.
- Pages and files in Settings stays for `data/` files and what you have not
  moved.
- MCP has a `pages` toolset (list by status, search, get, create, update,
  set status, archive).

## Consequences

- A theme that reads only `params.navigation` (lunar) does not list pages
  in its menu; most read `menus.main`.
- Frontmatter keys a theme reads (`layout`, …) are kept as extra keys,
  which the site does not publish: set them in the theme's config instead.
