# 0023 — Radicale importer rules

2026-12-04 · M3 · Spec section 15

## Decision

- The command is `lifed import radicale <collection-root>/<user>` (not
  `lifed admin import radicale`): `lifed` has no `admin` group; `import` sits
  beside `pair`, `devices` and `migrate` as a top-level command.
- The whole import is one transaction, with a savepoint per object, so a
  rejected object never leaves a half-written row and the server may keep
  running. `--dry-run` runs the same transaction and rolls it back.
- An object whose raw text equals the stored one is left alone. One whose raw
  text differs is replaced (a new `changes` row) and listed as updated.
  Objects that are in lifed but no longer in Radicale are listed as "only in
  lifed" and kept, never deleted.
- When two files of a collection hold the same UID, the file that sorts first
  is imported and the other is rejected with the name of the first.
- Rejected files are copied with a `<file>.reason.txt` to
  `<data_dir>/import-rejects/<YYYYMMDDTHHMMSS>/<collection>/`. Not in a dry run.
- A colour that is not `#RRGGBB` or `#RRGGBBAA` is kept as a dead property,
  not dropped. A calendar without `C:supported-calendar-component-set` takes
  VEVENT, VTODO and VJOURNAL. Folders without a `tag` are reported and
  skipped; so are nested folders and hidden files.
- The exit code is 0 even when objects are rejected: rejects are an expected
  outcome that the report explains. Errors that stop the import (unreadable
  folder, database failure) exit non-zero.
