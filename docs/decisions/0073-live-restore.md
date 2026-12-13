# 0073 — Restore while the server runs, from an admin device

2026-12-13 · v0.5.0 (devices and backup), phase D · Spec sections 8, 14 · extends decisions 0027, 0070, 0072

## Context

`lifed restore` needs a shell on the server and the server stopped. The
app is to restore a backup with a click (v0.5.0 plan: "restore from the
app"), so the server must restore itself while it runs, and the admin API
must expose the backups (decision 0072).

A restore used to bring back the backup's devices too: a device paired
after the backup had to pair again, and a device revoked after it came
back to life.

## Decision

**Admin API** (admin devices only, decision 0070) under
`/api/v1/admin/backups`: list with the settings and the last restore
(`GET`), back up now (`POST`), change the settings (`PUT …/settings`,
`422` for a bad one), download a backup as a tar (`GET …/{name}/download`:
`<name>/…` and the `blobs/…` it names, so the unpacked `<name>` folder is
a backup folder `lifed restore` takes), and restore (`POST
…/{name}/restore` with `{"confirm": "<name>"}`). Only backups in the
backup directory can be restored over the API, by name: never a path.

**A live restore** answers `202` and runs on in the background, in the
same steps as `lifed restore` (`server/backup/restore.go`):

1. copy the backup next to the database, migrate and check it, while
   the server serves on; a failed check changes nothing;
2. pause: let running requests end, answer new ones `503` with
   `Retry-After: 5`;
3. close the database, keep it as `lifed.db.before-restore-<time>`, move
   the copy in, open it; on any failure put the old one back;
4. keep the running server's devices, pairing codes and backup settings,
   give the server a new epoch, copy back the attachment files the backup
   has and the server lacks;
5. build the handler over the new database and serve again.

The status (running, done, failed; new epoch; files copied) is kept in
memory and returned by `GET /api/v1/admin/backups`; one restore at a
time (`409`). `lifed serve` serves through `server/live`, which owns the
database, the handler and the limiter of failed logins (kept across a
restore); the tombstone purge and the scheduled backup run through it, so
a restore waits for them.

**Devices survive every restore**, `lifed restore` included: the restored
database takes the devices and pairing codes of the one it replaces.
The backup settings were already kept (decision 0072).

`life server backups [list]|now|schedule|download|restore` does all of
it from the CLI; `restore` asks to type the backup's name unless `--yes`,
and waits for the end. `lifed restore` now also takes a backup name or
folder.

## Consequences

- Nobody pairs again after a restore, and a revoked device stays revoked.
- The server is unavailable only for the swap (a database copy is
  already checked), not for the copy and check.
- Clients see the new epoch, reload the server's data and send their
  outbox again (section 14), as after `lifed restore`.
- The restore status is lost when lifed restarts; the server's log and
  the `before-restore` file remain.
- The app's Settings → Server page (phase E) uses this API: on an admin
  device it lists the backups, backs up now, downloads one (desktop: a save
  dialog), changes the schedule, and restores after the backup's name is
  typed, polling until the restore ends and then syncing.
