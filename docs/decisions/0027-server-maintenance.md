# 0027 — Server maintenance: collections, export, check, backup, restore

2026-12-06 · M4 · Spec sections 14, 15

## Decision

### Top-level commands

The admin commands are top-level, like `pair` and `devices`, not under
`lifed admin`: `lifed collections`, `lifed export`, `lifed check`,
`lifed backup`, `lifed restore`. The spec's `lifed admin export` and
`lifed admin check` are renamed accordingly.

### What each does

- `lifed collections list|new|rename|rm` manages notebooks, calendars and
  address books on the server, with a `changes` row like any write, so clients
  receive the change on their next sync. `rm` of a calendar or address book
  takes its objects with it (as a DAV `DELETE` does) and needs `--yes` when it
  holds any. `rename` changes the collection's `/dav/` URL; DAV clients must
  add it again.
- `lifed export <dir> [--git]` writes the export format of section 10 (the
  same code as `life export`). The manifest carries the server epoch and its
  latest rev.
- `lifed check` only reads, and is safe while serving. It checks:
  - SQLite's `integrity_check` and `foreign_key_check`;
  - the change log: every collection, item and DAV object has a `changes` row
    at its current rev;
  - every live DAV object parses, with the ETag, UID and component it was
    stored with;
  - every live object is in a live collection that takes it;
  - the search index and links (the same counts as `life doctor`).
  It exits 1 when any check fails.
- `lifed backup <file>` writes a consistent copy with SQLite's `VACUUM INTO`,
  which reads one snapshot, so the server keeps running. The file must not
  exist; it is written next to the target and renamed, mode 0600.
- `lifed restore <file> --yes` replaces the database with a backup:
  1. It refuses while `lifed serve` runs (below).
  2. It copies the backup to `lifed.db.restoring`, migrates it if it is older,
     and runs the checks. A failing backup is refused unless `--force`.
  3. It moves the current database (with its `-wal` and `-shm`) aside as
     `lifed.db.before-restore-<UTC time>`, then renames the copy into place.
  4. It gives the server a new epoch. Clients see it, run a snapshot resync,
     keep local changes newer than the server's version, and push their
     outbox again (sections 8 and 14). Devices paired after the backup was
     made must pair again: their tokens are not in it.

### One server per data directory

`lifed serve` holds an exclusive lock on `<data_dir>/lifed.lock` (the same
OS file lock as the client's sync lock; released when the process exits,
even after a crash). `restore` takes the same lock first, so it can never
swap the database under a running server. The other commands work while the
server runs, as SQLite's WAL allows.

### Deployment files

`deploy/` holds:

- a systemd unit (`lifed.service`, hardened, with write access only to
  `/var/lib/lifed`);
- a Dockerfile (static binary on distroless, TLS from mounted files, since a
  container address is not loopback);
- `litestream.yml` for continuous replication;
- `lifed-backup.sh` with a service and a nightly timer. The script writes a
  `lifed backup` copy, checks the copy with `lifed check`, commits a
  `lifed export --git`, and removes copies older than `KEEP_DAYS`.

## Why

A backup is only useful if it restores. Checking the copy before swapping it
in, and keeping the old database, makes a restore reversible. The new epoch
is what makes a restore safe for clients: without it, a client whose cursor
is past the restored rev would never learn that its newer changes are
missing on the server. `VACUUM INTO` gives a consistent copy without
stopping the server or a second tool. Litestream covers point-in-time
recovery, and a Litestream restore goes through `lifed restore` like any
backup.
