# 0016 — Snapshot resync rules

2026-11-24 · M2 · Spec sections 6, 8, 14

## Decision

A client resyncs from `GET /sync/snapshot` on its first sync (no epoch yet),
on `life sync --full`, after `410 Gone`, and when the server epoch changed.
The outbox is always kept, and objects with pending changes merge as in a
pull. For objects without pending changes:

- **First, full, gone:** a local object the snapshot lacks was deleted and its
  tombstone purged on the server, so it is deleted locally.
- **Epoch changed** (the server was restored from a backup): the server may be
  older than this device. A local object the snapshot lacks is pushed again as
  new; a local object whose rev is higher than the snapshot's and whose content
  differs is pushed again on top of the snapshot's version. Other devices do
  the same; conflicting values then merge as usual.

## Why

After `410` the server is authoritative; after a restore it may have lost
recent changes that devices still hold (section 14: "changes made after the
backup are not lost"). Rev numbers continue from the backup, so "higher local
rev" means "seen after the backup point". The M4 restore drill exercises this
end to end; `TestEpochChangeRestoresNewerData` covers it now.
