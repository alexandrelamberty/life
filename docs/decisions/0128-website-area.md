# 0128 — A Website area, and Settings → Website in tabs

2026-12-21 · v0.11.0 · Builds on 0042, 0052, 0127 · Spec section 12

## Context

The website lived in Settings → Website, one long page: the folder, the
site's facts, build and preview, the Hugo config, the theme, every
section's form and the list of what is on the site. Sections were edited in
place and saved together, so the page files, the introductions and the
layout switch stayed locked until the sections were saved ("save sections
first"). The things one writes for the site had no place in the menu.

## Decision

- **A Website area** in the menu, at its bottom above sync and settings,
  under a heading that opens and closes it (2026-12-22): its overview
  (`#/website`) and the website types (`SeparateTypes`: articles in v0.11.0,
  then pages, news, works and galleries), each with its own list. The
  overview shows a card per type (drafts, scheduled, published), what is
  scheduled, the latest drafts and, on the desktop, the site panel: build,
  preview, update, stop, show files, the pages a build publishes and the
  published items no section takes. The phone has the overview without the
  panel (Hugo does not run there).
- **Settings → Website in three tabs.** *Site*: the folder, a new site,
  Hugo, the theme. *Sections*: a table (name or path, what it takes, the
  number of pages) with move up and down, an edit dialog, remove, and the
  introduction or the page files opened below the row. Each change saves
  `site.toml` at once, so nothing waits for a save. *Advanced*: the Hugo
  configs (the shared one and, with a site per section, each section's)
  and the layout switch.
- The Hugo config stays a plain text field and sections move with buttons:
  a YAML/TOML editor and drag and drop are *later*.

## Why

- Writing and building are daily; setting the site up is rare. The area
  holds the first, the settings the second.
- Saving each section change removes the locks and the "unsaved sections"
  state that the reloads after each data change had to keep.

## Consequences

- The section order still decides which section takes an item (0042);
  with a site per section the page section `home` stays first (0052).
