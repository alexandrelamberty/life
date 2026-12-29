# Life Suite

Self-hosted personal data suite: a Go server (`lifed`) that replaces Radicale,
an offline-first CLI (`life`), and Wails v3 desktop and Android apps (no iOS, decision 0020).

The full specification is in `docs/SPEC.md`. Read only the sections the current
milestone needs (table "Sections each milestone needs" in section 17) before planning.
The decisions D1–D11 in section 2 are fixed: ask before deviating from them.

## Current milestone

Versions follow the roadmap in the Life project "Life Suite" (decision 0069). Released: v0.11.0 Website
(2026-12-29), which also ships v0.10.0 Bookmarks and feeds. Next: v0.12.0, publishing the website from GitHub and
attachments over MCP. The milestones of the spec below wait for their long checks, which v1.0.0 needs.

M6 — Android app (sections 8, 12): phases A–G are built (2026-12-07, decision 0034); M6 is done when the week
offline on the phone (flight mode) syncs back cleanly and its conflicts resolve in the UI
(`docs/android-checklist.md`, last section).
M5 (desktop app) phases A–H are built (2026-12-06; H = collections in the app, decision 0033); M5 is in its
daily-use check: daily use on the main computer, CLI and desktop on one database, `docs/desktop-checklist.md`
gone through.
M4 is built; its cut-over (`docs/cutover.md`), restore drill and four-week check run alongside M5.
M3 and M2 are done. M1 is built and in its two-week daily-use check.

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
- A milestone is finished when its "Done when" criteria in section 17 pass. Then update "Current milestone" above
  and the status table in `docs/development.md` (Milestones).
- If an implementation choice changes the spec, update `docs/SPEC.md` in the same change and add a note in
  `docs/decisions/`. The repository copy of the spec is the master from now on.
- Work for version X.Y goes on branches named `vX.Y-name`, each merged into `master` once and then deleted.
- Tag a version only with `scripts/release/release.sh` (`docs/development.md`, Releases), and only when asked:
  it starts a public build. Never move or reuse a published tag.

## Documentation

User and developer docs describe what exists now, not what the spec plans. Keep them current in the same change
as the code; a task is not done while they are stale. Mark planned features *later* rather than documenting them as working.

| When you change… | Update |
| --- | --- |
| A command, flag, exit code or its output | `docs/setup.md` (usage) and `docs/features.md` |
| A key, default, rule or env var in `config.toml` / `lifed.toml`, or a file location | `docs/configuration.md` |
| Build steps, install steps, requirements, Go version | `README.md` (Install, Up and running) and `docs/setup.md` |
| Repository layout, rules, test conventions, migrations, CI, Taskfile | `docs/development.md` |
| Milestone status | `docs/development.md` status table (Milestones) |

Check examples against the real binaries (build and run them) before saying the docs are up to date.

