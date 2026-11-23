# 0010 — Collapsing outbox rows

2026-11-23 · M1 · Spec section 6 (client-only tables)

## Decision

A local change to an object deletes that object's unsent outbox rows
(`attempts = 0`) and inserts one new row with the whole object and a fresh
`op_id`, in the same transaction as the object write. `base_rev` is the
object's `rev` at the time of the change. The `bases` table is not written
before M2.

## Why

Section 6 says several changes to one object collapse into the latest. Rows
with `attempts > 0` may have reached the server already; keeping them lets
the sync engine (M2) replay them idempotently by `op_id`.
