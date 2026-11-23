# 0001 — Own migration runner, embedded per role

2026-11-23 · M0 · Spec sections 4, 6

## Decision

- Migrations are forward-only SQL files `NNNN_name.sql` in `migrations/server/`
  and `migrations/client/`, embedded by a small Go package `migrations`
  (`go:embed` cannot reach parent directories, so `core/store` imports it).
- Each role's set is self-contained; the shared tables are written in both.
  `TestSharedSchemaIdentical` fails if the copies drift.
- `core/store` has its own runner (no goose):
  - schema version in `PRAGMA user_version`, no extra table;
  - role in `PRAGMA application_id` (`LIFC` client, `LIFS` server), so a
    server database cannot be opened as a client or the other way round;
  - header check and all pending migrations run in one `BEGIN IMMEDIATE`
    transaction, so concurrent openers (CLI and desktop app) are safe and a
    failed migration leaves the file unchanged;
  - a database newer than the build, or a foreign SQLite file, is refused and
    never written to.
- WAL is enabled after migrating, not as a per-connection DSN pragma: switching
  journal mode can fail with `SQLITE_BUSY` without honouring `busy_timeout`, and
  it would modify foreign files. The switch is retried while busy.

## Why

One runner for both roles with no dependency; the header fields make role and
version checks atomic with the schema itself.
