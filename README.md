# Life Suite

A self-hosted suite for personal data: notes, memos, ideas, projects and articles
as Markdown, plus calendars, tasks, journal and contacts over CalDAV/CardDAV.

- **`lifed`**: one Go binary with one SQLite file, replacing Radicale. It serves
  CalDAV/CardDAV for phones and other clients, and a sync API for Life Suite's own apps.
- **`life`**: an offline-first CLI. Edit everything in `$EDITOR` as Markdown and sync
  when a network is available.
- **Desktop and mobile apps**: Wails v3, with one shared web frontend.

Every client keeps a full local copy, works offline and syncs through the server.
Conflicts never overwrite data silently. See [docs/SPEC.md](docs/SPEC.md) for the full design.

## Status

Early development. Work proceeds one milestone at a time (spec section 17).

| Milestone | Content | State |
| --- | --- | --- |
| M0 Foundations | Data model, SQLite store and migrations, config loading, CI | **done** |
| M1 CLI with local items | Item commands, editor flow, search, links, export/import | next |
| M2 Server and item sync | `lifed` sync API, pairing, merging | planned |
| M3 DAV in the server | CalDAV/CardDAV, Radicale importer | planned |
| M4 CLI for calendar, tasks, journal, contacts; cut-over | | planned |
| M5 Desktop app | | planned |
| M6 Mobile app | | planned |

What works today:

- `lifed migrate` creates or upgrades the server database.
- `life version` and `lifed version` print the version.

Nothing is usable day to day yet. Radicale stays in service until M4.

## Quick start

You need Go 1.26 or newer.

```sh
git clone <repo-url> life && cd life
go build -o bin/ ./cmd/life ./cmd/lifed

# Create a server database in a scratch directory
LIFED_DATA_DIR="$PWD/tmp/lifed" ./bin/lifed migrate
# database …/tmp/lifed/lifed.db: schema version 1, epoch 01…
```

## Documentation

| Document | For |
| --- | --- |
| [docs/setup.md](docs/setup.md) | Building, installing and running `life` and `lifed` |
| [docs/configuration.md](docs/configuration.md) | Every setting in `config.toml` and `lifed.toml`, file locations, environment variables |
| [docs/development.md](docs/development.md) | Working on the code: layout, rules, tests, migrations, CI |
| [docs/SPEC.md](docs/SPEC.md) | The specification: what will be built and why |
| [docs/decisions/](docs/decisions/) | Choices made during implementation that refine the spec |
