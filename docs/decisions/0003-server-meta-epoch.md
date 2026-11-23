# 0003 — `server_meta` table for the epoch

2026-11-23 · M0 · Spec sections 6, 8, 14

## Decision

Add a server-only key/value table `server_meta(key, value)`. Key `epoch` holds a
ULID created on first open (`store.Open` with the server role). The restore
procedure (M4) regenerates it.

`sync_state.schema_version` on clients is the item schema version
(`model.SchemaVersion`), not the database schema, which lives in
`PRAGMA user_version` (decision 0001).

## Why

Sections 8 and 14 require an epoch, but no server table stored it. Adding it in
the first migration avoids a migration in M2.
