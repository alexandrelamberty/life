# 0139 — One feed for a site of several sites

2026-12-22, written down 2026-12-27 · v0.11.0 · Builds on 0052, 0053, 0127 · Spec section 10

## Context

With the layout `domains`, every section is a Hugo site of its own. The home
site cannot see the pages of the others, so its RSS feed could not list what
is new on the whole site.

## Decision

- **The build writes the entries for the home site**: with the layout
  `domains` and a `home` section, `life site build` writes
  `sections/home/data/feed.yaml`, one entry per published item of every
  section, newest first. Themes read it as `hugo.Data.feed` (lunar does, for
  its "Everything" feed) and choose how many entries to show.
- An entry has `title`, `url`, `date`, `updated`, `section` (the item's
  type), `summary` (the description, else the first paragraph with words, at
  most 220 characters), `image` (the cover), `tags` and `announce`.
- The address is the section's `baseURL`; a section page is no entry.
- **`announce: true`**, an extra key of an item as `cover` is, goes on its
  page as `params.announce` and in its entry. A theme can then date the item
  from its last change, to announce a rewrite. Without it a changed item
  stays at its publish date.
- The file is generated: every build replaces it, and it is in the manifest
  like the pages.

## Consequences

- A site in one piece (layout `single`) gets no such file: Hugo sees all its
  pages.
- A theme that does not read `hugo.Data.feed` is not changed by it.
