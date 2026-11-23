# Life Suite

Self-hosted personal data suite: a Go server (`lifed`) that replaces Radicale,
an offline-first CLI (`life`), and Wails v3 desktop and mobile apps.

The full specification is in `docs/SPEC.md`. Read only the sections the current
milestone needs (table "Sections each milestone needs" in section 17) before planning.
The decisions D1–D11 in section 2 are fixed: ask before deviating from them.

## Current milestone

M1 — CLI with local items (sections 5, 10, 11, 13).

## Rules

- `core/` never imports `server/`, `cmd/` or `app/`. Everything a client does offline lives in `core/`.
- SQLite through `modernc.org/sqlite` only (no CGO in `core/`).
- DAV objects: store raw iCalendar/vCard byte for byte; never re-serialise them.
- Every data mutation writes its log row in the same transaction as the object: a `changes`
  row on the server, an `outbox` row on clients (clients have no `changes` table).
- Merge code is pure and deterministic, with table-driven tests for every case.
- A task is done only when `go test -race ./...` passes.

## Workflow

- One milestone per session. Start with a plan (files, order, tests) and wait for approval before writing code.
- A milestone is finished when its "Done when" criteria in section 17 pass. Then update "Current milestone" above.
- If an implementation choice changes the spec, update `docs/SPEC.md` in the same change.
  The repository copy of the spec is the master from now on.

