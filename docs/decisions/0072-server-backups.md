# 0072 — The server backs itself up

2026-12-13 · v0.5.0 (devices and backup), phase C · Spec section 14 · extends decision 0027

## Context

Backups were `lifed backup <file>` plus a systemd timer running
`deploy/lifed-backup.sh`. The attachment files were in no backup: the docs
asked for restic or borg on `blobs/`. The app is to list, make, schedule
and restore backups (phases D and E), so lifed must own them.

## Decision

**A backup is a folder** in the backup directory, named by its UTC time
(`20261213T030000Z/`), with:

- `lifed.db`: a `VACUUM INTO` copy, opened and checked like `lifed check`
  (without the files); a copy that fails is not kept;
- `lifed.toml`: the configuration file lifed read, when there is one;
- `blobs.txt`: the SHA-256 of every attachment file the copy names,
  tombstones included (a tombstone can be revived);
- `manifest.json`: time, lifed version, epoch, sizes, file counts.

**Attachment files are shared**: `<dir>/blobs/` holds them in the same
content-addressed layout as the server's `blobs/`, so each file is copied
once, by the first backup that names it. A file the server does not have
yet (an upload on its way) is counted as missing, not an error. A backup is
written as `<name>.partial` and renamed when complete; partial folders
older than an hour are removed.

**Retention**: backups older than the days kept (default 14) are removed,
never the newest; then the shared files no remaining backup names.

**Settings live in the database** (`server_meta`: `backup_dir`,
`backup_at`, `backup_keep_days`, and the last result), not in
`lifed.toml`, so the app can change them. The directory defaults to
`<data_dir>/backups` and must be an absolute path outside `data_dir`: a
second disk or a NAS share mounted on the server. `lifed serve` looks once
a minute and makes the day's backup when the daily time (`HH:MM`, the
server's zone) has passed; it is off until set. A failure is logged and
kept as the last error.

`lifed backups [list]|now|schedule [--at HH:MM|--off] [--keep N] [--dir
path]` does the same from a shell, safely while the server runs.
`lifed backup <file>` and the nightly script stay for those who use them.

## Consequences

- One copy of each attachment file however many backups: a large photo
  library costs its size once.
- The settings travel with the database: a restore keeps the running
  server's backup settings, not the backup's (decision 0073).
- The export to git (`lifed export --git`) stays in the nightly script; it
  is a readable copy, not a restorable one.
