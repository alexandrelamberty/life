# 0029 — `core/client` and `app/services`

2026-12-06 · M5 · Spec sections 4, 8, 12

## Decision

A new package `core/client` holds what the CLI did in `cmd/life` to start
working, so the desktop app (and later the Android app) does it the same way:

- `Open(ctx, cfg, Options)` opens the database named by the configuration
  (creating or migrating it) and wires `items.Service`, `dav.Service` and
  `editflow.Flow`, with the configured time zone, default collections, editor
  and device name.
- `Session`, `Sync` (under the sync lock), `Login`, `Logout`, `CheckLogin`
  and `ServerURL`: pairing and syncing as `life login`, `life logout` and
  `life sync` do. Errors are typed (`ErrNotLoggedIn`, `PairError`,
  `TokenStoreError`, `PairedElsewhereError`), so each front end words them its
  own way.
- `Status` and `Conflicts`/`FindConflict`: what `life sync status` and
  `life conflicts` show; their JSON is unchanged.
- `Watch`: a watcher that polls SQLite's `PRAGMA data_version` on a
  connection of its own. The value changes whenever another connection
  commits, which covers a CLI command writing to the database the desktop app
  has open. The app uses it to refresh its screens and to notice new outbox
  rows to sync.

`cmd/life` now calls these; its output and exit codes did not change.

### `app/services`: the app's Go side without Wails

The services of section 12 live in `app/services`, a package of the main
module that never imports Wails. Values crossing to the frontend are plain:
times as RFC 3339 strings in the local zone, dates as `YYYY-MM-DD`, item
meta as a list of named fields. An `Emitter` interface carries events; the
Wails program in `app/wails` (its own Go module, like the M2 spike, because
Wails on Linux needs cgo) implements it and registers the services.

`SyncService` holds the scheduler of section 8: sync on start, after local
changes once they have been quiet for 3 seconds, and every 5 minutes after
the last sync. A busy sync lock (the CLI is syncing) is retried after 30
seconds. "Local changes" are new outbox rows, whoever wrote them, so a CLI
command whose own 2-second sync failed is synced by the app too. The timing
logic is a pure planner with table-driven tests; the loop around it is thin.

## Why

Section 12 says the app's Go side only wraps `core`. The CLI's setup and
login code was business logic sitting in `cmd/life`, which the app cannot
import. Moving it keeps one implementation of "how a client opens its
database and talks to the server".

SQLite in WAL mode with `BEGIN IMMEDIATE` transactions and a busy timeout
already makes two processes writing one database safe;
`TestConcurrentWriters` checks it with two clients on one file. The watcher
was chosen over file-system notifications on the `-wal` file because it is
exact (no events for checkpoints) and works the same on every platform.
