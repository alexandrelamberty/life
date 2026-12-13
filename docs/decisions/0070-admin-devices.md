# 0070 — Admin devices

2026-12-13 · v0.5.0 (devices and backup), phase A · Spec sections 6, 8, 11, 14 · extends decision 0017

## Context

v0.5.0 pairs devices with a QR code from another device, and lets the app
back up and restore the server. Until now every paired device could only
sync; everything else was `lifed` in a shell on the server. The user wants
a lost or stolen phone not to be able to restore (and so overwrite) the
server.

## Decision

**A device is an admin or not** (`devices.admin`, server migration 0005).
An admin device may use `/api/v1/admin/…`: list devices, revoke another
one, give or take the admin right; later phases add pairing codes and
backups there. The others get `403`.

- `lifed pair --admin` prints a code whose device becomes an admin
  (`pairing_codes.admin`). `lifed devices admin|unadmin <id>` changes it
  later, `lifed devices list` shows it.
- Only app devices can be admins, not DAV app passwords (`422`).
- Over the API a device cannot revoke itself or take its own admin right
  away (`409`): that is done from another admin device or with `lifed`, so
  the last admin is never locked out by a click.
- The API takes full device IDs only; `life devices` turns a prefix into
  one from the list.
- `GET /api/v1/devices/self` (any device) tells a client whether it is an
  admin; the pair answer says so too, and `life login` prints it.
- Existing devices are not admins after the migration: make one with
  `lifed devices admin <id>`.

The CLI gets `life devices [list]|revoke|admin|unadmin` (G3: CLI first);
the app's device list comes with QR pairing (phase B).

## Consequences

- One flag, not roles: a single user has no need for more.
- A stolen admin device is as strong as a shell on the server until it is
  revoked; mark only the devices you keep at home as admins.
