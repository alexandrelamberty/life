# 0127 — The website family: articles become your own writing

2026-12-21 · v0.11.0 · Builds on 0042, 0112 · Spec sections 5, 6, 9, 10, 11, 12

## Context

The website (decision 0042) took any item marked with the globe
(`publish: true`). An article was a page saved from the web, with
`read_status`, `rating` and `site`; since v0.10 bookmarks hold what is
saved for later (decision 0112), and no article on the user's database was
a saved page. What the site lacked was a way to write for it: a draft, a
publish date, a summary and a cover, and a date in the future.

## Decision

- **A website family of types**, `model.WebTypes`: in v0.11.0 the article,
  then page, news, work and gallery (decisions 0129–0132). Their meta embeds
  `WebFields`: `status` (`draft` · `published`), `published` (the publish
  date), `summary` (at most 1000 characters; newlines allowed, no other
  control characters) and `cover` (an attachment ID). They are on the site
  when their status is published and the date is today or earlier; a
  published item with a later date is **scheduled**, a state no one stores:
  it is derived from the date and the build day (`IsScheduled`, `IsLive`).
  The globe stays for the own types (memo, note, idea, project, whiteboard:
  `model.GlobeType`); personal types never go on the site.
- **The article keeps its name, IDs and `url`, `author`, `category`**;
  `url` becomes the canonical address of a piece first published elsewhere
  (`params.canonical`). `read_status`, `rating` and `site` are gone.
- **Schema 2.** `model.SchemaVersion` is 2. An item of schema 1 still
  decodes: `DecodeMeta` and `doc.Parse` drop the old article keys
  (`model.LegacyKey`) and read an empty status as draft. Nothing rewrites
  the stored rows (no change row without a mutation): an article is
  normalised when it is next saved, so the user's four articles are drafts
  without a write. An old client that pushes an article with the old keys
  is accepted; the server keeps the row as sent.
- **Old keys never come back as extra keys.** `set` refuses them
  (`read_status is no longer a field of articles`), the Markdown import
  renames them `imported_<key>`, and convert to an article keeps them as
  `<oldtype>_<key>`.
- **The list filter** `status` (CLI `--status`, MCP `status`, the app's
  chip) takes `draft`, `scheduled` and `published` for website types
  (`store.StatusClause`), and each other type's own statuses.
- **Publishing a website item** sets its status: `life article publish
  <ref> [--on <day>]` publishes now or on a day, `unpublish` makes it a
  draft and keeps the date; MCP `article_set_status`; the app's publish
  button and the Status field (`items.SetWebStatus`). A publish without a
  date takes today; with a date, it keeps it.
- **On the site** the page's date is the publish date, its description the
  summary, its cover the cover attachment (copied into the bundle);
  `status`, `summary` and `cover` are not written as params. A build lists
  the scheduled items; the build that runs on their day publishes them.
- **`life article add <url>` is gone**: it points to `life bookmark add
  --later <url>`, which saves a link to read later.
- **Migrations** client 0011 and server 0009 rebuild `items` with the new
  types in its `CHECK`, as 0007 did.
- **Section type `whiteboard`**: a section can take whiteboards (notes with
  `board: true`) apart from notes; a new site lists them before notes.

## Why

- Normalising at decode instead of rewriting rows keeps the rule that every
  mutation writes its log row, and keeps a schema-1 client's pushes valid.
- A derived "scheduled" cannot disagree with the date, needs no job on the
  build day, and merges as the two fields it comes from.

## Consequences

- Update the server first: a v0.10 client cannot read an article saved by
  v0.11 (its meta has keys it does not know), as with 0112. Its sync stops
  with a schema error until it is updated; nothing is lost.
- A schedule needs a build on or after its day: the site is static.
- Merging is per key as before: two devices that publish on different days
  conflict on `meta.published`.
