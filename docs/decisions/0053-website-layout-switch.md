# 0053 — Switching a site's layout

2026-12-13 · after decision 0052 · Spec section 10 · extends decision 0042

## Context

A site's layout, one Hugo site or a Hugo site per section (decision 0042),
was chosen when the site was made and could only be changed by moving files
and rewriting configs by hand (the user's test site still has the
`hugo.toml.single-layout` such a change left behind). The v0.2.0 roadmap asks
for the choice at any time.

## Decision

- `life site layout <dir> single|domains [--dry-run]` and, in the app,
  Settings → Website → *Change layout…* switch an existing site. The app and
  `--dry-run` show the plan first: every file that moves or is copied,
  files in the way, and notes. `site.PlanLayout` makes the plan,
  `site.SwitchLayout` carries it out.
- **The Hugo config does not move.** A site per section now reads the Hugo
  config Hugo would find in the folder (`hugo.toml`, …, `config.yaml`) as
  the config every section shares; a new site per section still gets
  `config.yaml`. So the switch never converts a config and loses its
  comments. Going to a site per section, `sections/home/config.yaml` gets
  the one site's `baseURL` (the main domain); going back, the main domain's
  `baseURL` goes into the folder's config when it has none.
- **Content moves.** A page section's pages move between `content/<name>/`
  and `sections/<name>/content/`, an items section's between
  `content/<name>/` and `sections/<name>/content/<name>/`, and the one
  site's own pages (`content/_index.md`, `content/cv/` …) become the `home`
  section's and back. Files of an items section's site with no place in one
  site stay where they are, listed.
- **The site's folders** (`static/`, `assets/`, `layouts/`, `data/`,
  `i18n/`, `archetypes/`): going to a site per section they are copied into
  every section, since a section's Hugo site does not read the folder's;
  going back, each section's copies merge into the folder's when they hold
  the same bytes.
- **Nothing is overwritten.** A destination that holds other bytes, or two
  files bound for one place with different bytes, refuses the whole switch
  before anything moves. A destination with the same bytes is fine.
- Files the builds generated move with their record
  (`.life-site/generated.json`), so the next build owns them at their new
  place; generated shortcodes are left for the next build to remove.
- The app stops the preview before switching: its folders move.

## Consequences

- `sections/<name>/config.yaml` files stay in `sections/` after switching to
  one site, unused, so switching back keeps each section's `baseURL`.
- A page section's starter `_index.md` that was never edited may be removed
  by a build in the other layout, which writes a new one when needed (as
  for any generated file that is unchanged).
