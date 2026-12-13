# 0074 — A device's own backups, and "This device only"

2026-12-13 · v0.5.0 (devices and backup), phase F · Spec sections 8, 12, 14 · extends decisions 0072, 0073

## Context

A device used without a server keeps its only copy of the data in
`life.db`. Nothing backed it up. The v0.5.0 plan names this "client-only
use" and asks for a backup of its own: `life backup|restore`, Settings →
Backup, and a schedule (a timer on the desktop, the background job on
Android). The app also kept telling such a device "Not paired: set up
sync", as if something were wrong.

## Decision

**One backup format for lifed and the clients.** The server's backup code
moved to `core/backups`: make, list, prune, look up (a name, a folder or a
database file), stage and check, copy attachment files back, write a tar.
A `Layout` names the files: `lifed.db` and `lifed.toml` on the server,
`life.db` and `config.toml` on a client. `server/backup` now uses it, and
behaves as before. A client backup records the device's name
(`BackupInfo.device`).

**Settings in the database.** A client keeps its backup settings in its
`settings` table (`backup.dir`, `backup.at`, `backup.keep_days` and the
last backup, attempt and error), so the CLI and the app share them without
a `config.toml` key, and they do not sync. The default folder is
`backups/` next to the database.

**When.** `life backups now --due` and the app's loop (once a minute, while
it runs) make the daily backup once the time has passed and none was tried
today; the Android background job does the same before it syncs. A
`life.db.backup.lock` keeps the CLI and the app from backing up at once.
The background job only runs with a network (its WorkManager constraint,
decision 0034); we left that as it is rather than change the sync job.

**Restore only when not paired.** A paired device's data is on the server,
whose backup is the one to restore (decision 0073); restoring a device's
old copy would push its outbox or be undone by the next sync. `life
restore` and Settings → Backup refuse on a paired device.

**Restore in place, while the app runs.** The backup is copied next to the
database (`life.db.restoring`), migrated and checked (`--force` keeps one
that fails), and given this device's pairing identity and backup and sync
settings. The current database is kept as `life.db.before-restore-<time>`.
Then SQLite's backup API (`NewRestore`) copies the staged file into the
open database, under the backup lock and the sync lock. Other connections
and processes see the new content as after any write, so the app and the
CLI can restore while the other runs; the app's watcher refreshes the
screens. The backup's epoch and cursor stay: pairing again with the server
it knew goes on from there.

**"This device only".** Settings → Sync offers "Use this device only"
(`sync.local_only`): the sync state is then `local`, shown as "This
device only" with a link to Settings → Backup, instead of "Not paired".
Pairing clears it; a paired device cannot set it.

## Consequences

- `PRAGMA integrity_check` on a connection that read the FTS index before
  another connection wrote reports an FTS "checksum mismatch" that is not
  there (MATCH queries are right, and a fresh connection's check passes).
  The restore test therefore checks with a fresh handle. This is not caused
  by the restore: any write from another connection shows it.
- Backups on the phone go to the app's own storage unless the folder is
  changed; network shares as destinations come with phase G.
- Not done: undoing a restore from the app (restore the kept file with
  `life restore <path>`), and restoring a backup that is not in the backup
  folder from the app.
