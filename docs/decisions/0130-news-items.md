# 0130 — News on the website

2026-12-21 · v0.11.0 · Builds on 0127 · Spec sections 5, 10, 11

## Context

Short announcements (a release, a talk, a change) are not articles: they
are brief, dated and often point elsewhere. Writing them as articles mixed
them into `/articles/`, and an article's `url` is its canonical address.

## Decision

- **A `news` item type** in the website family (0127), its own type rather
  than a kind of article, so a list, a section, a toolset and a feed of
  its own come for free: the website fields plus `url`, an optional
  http(s) link to read more.
- On the site the `url` stays `params.url` (a theme's "read more" link);
  only an article's `url` is `params.canonical`.
- A new site gets a `/news/` section; the section name is the type itself,
  not a plural (`core/site` `sectionPlural`).
- No duplicate check on the link: several news items may point to one page.
- MCP has a `news` toolset (list by status, search, get, create, update,
  set status, archive). The CLI is `life news …`.

## Consequences

- An existing site gets no news section by itself: add one in Settings →
  Website → Sections (type News) or in `site.toml`.
