# Development

How to work on Life Suite. The design is in [SPEC.md](SPEC.md). This page covers
the day-to-day mechanics.

## Prerequisites

- Go 1.26 or newer.
- A C compiler (gcc or clang) for `go test -race`. The code itself never uses cgo.
- Optional: [Task](https://taskfile.dev) for the shortcuts in `Taskfile.yml`.

## Everyday commands

| Command | Does |
| --- | --- |
| `go test -race ./...` | All tests. Must pass before any change is done |
| `go vet ./...` | Static checks |
| `gofmt -l .` | Lists files that need formatting (CI fails if any) |
| `go mod tidy` | Keeps `go.mod`/`go.sum` clean (CI fails if it changes them) |
| `task test` | `go vet` and `go test -race` |
| `task cross` | What the CI cross job does: vet, link tests and build for every release target |

## Repository layout

```
core/            shared library for every client and the server (no HTTP, no UI)
  model/         types, validation, IDs, timestamps
  store/         SQLite open + migration runner (client and server roles)
  config/        client paths and config.toml
  arch_test.go   enforces the import rules below
server/          lifed only
  config/        lifed.toml and LIFED_* variables
cmd/life/        CLI entry point
cmd/lifed/       server entry point
internal/buildinfo/  version string for both binaries
migrations/      SQL migrations per role + embed.go
docs/            spec, decisions, these docs
```

Packages planned for later milestones (`core/doc`, `core/sync`, `server/dav`, `app/`,
`web/`, …) are listed in spec section 4.

## Rules

These are also in `CLAUDE.md`, and the first three are enforced by tests or CI.

- `core/` never imports `server/`, `cmd/` or `app/` (`core/arch_test.go`).
- No cgo: SQLite is `modernc.org/sqlite` (`core/arch_test.go`, and the CI cross job
  builds with `CGO_ENABLED=0`).
- Timestamps are always `model.Timestamp` / `model.FormatTime`, using the format
  `2006-01-02T15:04:05.000Z` ([decision 0002](decisions/0002-timestamp-format.md)).
- DAV objects are stored byte for byte and never re-serialised (D2).
- Every data mutation writes its log row in the same transaction: a `changes` row
  on the server, an `outbox` row on clients.
- Merge code is deterministic and covered by table-driven tests.
- The decisions D1–D11 in spec section 2 are fixed. Discuss before deviating.

## Database and migrations

`store.Open(ctx, path, store.RoleClient|store.RoleServer)` opens the database,
checks it and migrates it. Details are in
[decision 0001](decisions/0001-migration-runner.md).

- The schema version is stored in `PRAGMA user_version`. The role is stored in
  `PRAGMA application_id` (`LIFC` / `LIFS`), so a server database can't be opened
  as a client database.
- Migrations only move forward and all pending ones run in one transaction, so a
  failure leaves the file unchanged.

To change the schema:

1. Add the next numbered file, `NNNN_short_name.sql` (lower case, no gaps), to
   `migrations/server/`, `migrations/client/`, or both.
2. A change to a **shared** table (`collections`, `items`, `dav_objects`,
   `attachments`, `links`, `search_fts`) must go into **both** directories with
   identical SQL. `TestSharedSchemaIdentical` fails otherwise.
3. Never edit a migration that has been committed. Add a new one instead.
4. Update the SQL in spec section 6 in the same commit.

To inspect a database, use any SQLite shell, for example
`sqlite3 ~/.local/share/life/life.db .schema`.

## Tests

- Tests are table-driven. Each validation rule, merge case and bug fix gets a row.
- Store tests use real database files in `t.TempDir()`, never `:memory:`. Opening
  `:memory:` is rejected.
- Code that depends on the platform takes `GOOS` and an environment function as
  parameters, so every platform can be tested on any host (see
  `core/config/paths.go`).
- Commands are tested in-process through `run(args, stdout, stderr)` in each
  `cmd/*/main.go`.

## CI

| Workflow | Runs |
| --- | --- |
| `.forgejo/workflows/ci.yml` (main) | `test` on the `ci` runner: gofmt, tidy check, vet, `go test -race` on linux/amd64. `cross` on the `build` runner: vet, link all tests and build for linux/amd64, linux/arm64, darwin/arm64, windows/amd64 without cgo |
| `.github/workflows/ci.yml` | `go test -race` natively on all four targets, on GitHub-hosted runners, when the repository is pushed or mirrored to GitHub |

See [decision 0006](decisions/0006-ci.md).

## Changing the spec

The repository copy of `docs/SPEC.md` is the master version.

- If an implementation choice changes or fills in the spec, update `SPEC.md` in
  the same commit.
- Add a note `docs/decisions/NNNN-short-title.md` with the date, milestone and
  affected sections, a **Decision** section, and a **Why** or **Consequences**
  section.

## Milestones

Work happens one milestone at a time (spec section 17). For each one:

1. Read the sections that milestone needs (the table in section 17), then plan the
   files, order and tests.
2. Build it.
3. It is finished when its "Done when" criteria pass.
4. Then update "Current milestone" in `CLAUDE.md` and the status table in `README.md`.
