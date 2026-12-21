# 0131 — Work on the website

2026-12-21 · v0.11.0 · Builds on 0127 · Spec sections 5, 10, 11

## Context

A portfolio shows what you made: for whom, in which role, when, and where
to see it. Projects already hold some of this, but a project is personal
(its status, its area, its notes) and is published with the globe, as it
is. A portfolio entry is written for visitors, and not every one is a
project in Life.

## Decision

- **A `work` item type** in the website family (0127): the website fields
  plus `project`, `role`, `client`, `start`, `end`, `url`, `sources` and
  `category`. Role and client are short (200 bytes, no control
  characters); the end is not before the start; `url` and `sources` are
  http(s), as a project's websites and sources.
- **A work may show a project.** `project` holds a project's ID. When it is
  set or changed, the save checks that it names a project (else a
  validation error on `project`) and adds a link to it, so the project
  lists the work among its backlinks. An unchanged `project` is not checked
  again, so a work whose project was archived or deleted since still saves.
- On the site `project` is not a param: when the project is published, the
  page gets `params.project` with its title and link (relative, or absolute
  between the sites of the domains layout); otherwise nothing, since an ID
  tells a visitor nothing.
- **Make work from a project** (`items.MakeWork`, `life project make-work`,
  MCP `work_from_project`, the project's ⋯ menu in the app): a draft with
  the project's title, tags, notebook, category, start, its due date as the
  end when the project is done, its first website as `url` and its sources.
  The project is not changed.
- A new site gets a `/work/` section (the type's name, not a plural, as
  news). MCP has a `work` toolset with a category filter.

## Consequences

- Work is categorized as notes, projects and articles are
  (`life work categories`).
- An existing site gets no work section by itself: add one in Settings →
  Website → Sections.
