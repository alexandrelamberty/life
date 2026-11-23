# 0009 — Export archive: notebooks, round trip and import conflicts

2026-11-23 · M1 · Spec section 10 (export archive)

## Decision

- Notebook metadata is exported to `notebooks/<slug>/collection.json`, like
  calendars and address books. Item files stay under `items/<type>/<yyyy>/`; the
  notebook is named in each item's `collection` field.
- `<yyyy>` is the UTC year of `created`; `<slug>` in the file name is derived
  from the title (memos: first line of the body), lower-case ASCII letters,
  digits and `-`, at most 50 characters, `untitled` when empty.
- The round-trip guarantee ("identical files") ignores the `exported_at` field
  of `manifest.json`, which is the only value that changes between two exports
  of the same data.
- `life import` matches objects by `id`. An object that exists locally with
  different content is reported and skipped, never overwritten; the command then
  exits with code 1. Identical objects are skipped silently. Every imported
  object gets an outbox row (each local mutation does).
- `life export <dir>` accepts an empty or missing directory, or a directory that
  holds a previous export (it has `manifest.json`). In the second case every
  entry except `.git` is replaced.

## Why

The spec gave no place for notebook metadata, and a manifest carrying the export
time can never be byte-identical across two exports.
