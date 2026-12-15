# 0080 — Categories on projects and articles

2026-12-15 · v0.6.0 (tasks, projects and collections), phase D · Spec sections 5, 11, 12 · extends decision 0041

## Context

Decision 0041 gave notes a `category`: one path of levels joined by " / "
(`Software Engineering / Tools`), normalised wherever it is typed, filtered
case-insensitively with its lower levels, listed with `life note
categories`. The roadmap's category tree (phase E) is for notes, projects
and articles, so projects and articles need the field first.

## Decision

**The same field.** `ProjectMeta` (after `area`) and `ArticleMeta` (after
`site`) get `category`, with the note's rules: `NormalizeCategory` on every
write through `set`, the document or the app, `ValidateCategory`, at most
200 bytes. `model.Categorized(t)` and `model.CategorizedTypes` name the
types that have one. Ideas and memos have none.

**Each type has its own categories.** `store.Categories(ctx, types...)`
counts the categories of the types given (none: every categorized type);
the CLI, the app and MCP always ask for one type, so a note's `Home` is not
offered for a project. `ItemFilter.Category` already matched `meta.category`
whatever the type: with no type it finds notes, projects and articles.

**Where it shows.** `life project|article categories`, `--category` on
`life project|article list`, `project_categories` and `article_categories`
with a `category` filter on `projects_list` and `articles_list`, the
category filter of the app's Projects and Articles lists, and category
suggestions in their properties panel. Converting an item keeps the field
between these types. The website already put any item's category in the
page's front matter.

## Consequences

- A project or article with a category cannot be read by a build before
  v0.6.0 (meta refuses unknown keys): update `lifed` first, then every
  device, before setting one.
- The Markdown importer still makes notes only (importing as other types is
  v0.7.0).
