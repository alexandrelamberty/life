# 0013 — Sync protocol details

2026-11-24 · M2 · Spec sections 6, 8

## Decision

- **Pull reads objects, not the change log.** `GET /sync/pull` selects
  collections and items with `rev > since`, ordered by rev. Every object's
  `rev` is the rev of its latest change, so each object appears once, at its
  latest state, without scanning `changes`.
- **Each pulled change carries `op_id`**, the idempotency key of the push that
  produced that state (from `changes`). A client recognises the echo of its
  own push whose answer was lost, and does not merge it against itself.
- **Before pulling, a client pushes the ops whose answer it never got**
  (outbox rows with `attempts > 0`), once it has checked the server epoch with
  `/health`. Replays are idempotent, so this settles them first.
- **Only `applied` results are stored for replay** (`applied_ops`). `stale`,
  `gone` and `rejected` wrote nothing; evaluating them again can only give the
  same or a fresher answer, since revs only grow. This keeps `applied_ops`
  small (no stored copies of objects).
- **One push request is one transaction.** A database error rolls the whole
  request back and the client retries it.
- **`gone`** is answered to an op on a deleted object whose `base_rev` is not
  the tombstone's rev (with the tombstone's rev), to an op with `base_rev > 0`
  on an object the server does not have (rev 0: purged), and to a delete of an
  object the server never had. A put with `base_rev` equal to a tombstone's
  rev revives the object; a delete of an already deleted object is `applied`
  without a new change.
- **Reject codes**: `invalid`, `collection` (the item's notebook is missing or
  deleted), `not_empty` (a notebook delete while the server still has items in
  it), `slug_taken`, `entity` (calendars, address books and DAV objects are
  synced from M3/M4 on). Decision 0015 says how a client repairs the
  non-permanent ones.
- **Snapshot** is NDJSON: one `Change` per line, collections first, tombstones
  included, then a trailer `{"epoch":…,"cursor":…}`. The trailer comes last so
  a cut-off stream is detected; the client applies nothing without it.
- **A pull is applied in one transaction**, all pages fetched first, with
  foreign key checks deferred to the commit: pull order is by latest rev, so
  an item can arrive before a later change to its notebook. The cursor is
  saved in the same transaction.
- **A `stale` answer whose current object lies in a notebook the client does
  not have yet** is not merged at once: the client pulls first (which brings
  both) and merges then.
- **Purging** runs at `lifed serve` start and daily. A tombstone is purged when
  its delete reached the server (`changes.at`, server time) more than
  `retention.tombstone_days` ago. `server_meta.purge_horizon` holds the newest
  purged rev; a pull below it is `410 Gone`.
- **HTTP statuses**: 401 unknown or revoked token, 429 after 10 failed
  authentications per IP in a minute, 426 unsupported `Life-Protocol`, 413 a
  push over 200 ops or 64 MB.

## Why

The spec described the endpoints and statuses but left these points open.
The sync simulation (section 16) found the in-flight, stale-notebook and
deferred-foreign-key cases; each is now covered by a scenario test in
`internal/synctest`.
