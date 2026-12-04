# 0014 — Conflicts are recorded on the client

2026-11-24 · M2 · Spec sections 6, 9

## Decision

Client migration `0003_sync.sql` adds a `conflicts` table to clients, with the
same definition as the server's, so it is a shared table. A merge records a
field-level loss there: `losing_version` is JSON with the conflicting fields
(local and kept value of each), the whole local object and the remote rev.
`life conflicts` lists open rows and the conflict copies (items tagged
`conflict`); `life conflicts resolve` marks a row resolved. These rows are
local bookkeeping and are not synced; conflict copies are items and sync.

The same migration adds `outbox.rejected`: a row the server rejected as
invalid is kept, shown by `life sync status`, and not sent again until the
object changes (a new local change replaces it, decision 0010).

## Why

Section 9 says the local value is "recorded in a conflict", but in section 6
the `conflicts` table existed only on the server, and the server never merges
(section 8). The device that merged is the one that tells the user.
