# Life Suite

A self-hosted suite for personal data: notes, memos, ideas, projects and articles
as Markdown, plus calendars, tasks, journal and contacts over CalDAV/CardDAV.

- **`lifed`**: one Go binary with one SQLite file, replacing Radicale. It serves
  CalDAV/CardDAV for phones and other clients, and a sync API for Life Suite's own apps.
- **`life`**: an offline-first CLI. Edit everything in `$EDITOR` as Markdown and sync
  when a network is available.
- **Desktop and Android apps**: Wails v3, with one shared web frontend. Linux first for the CLI and desktop; iOS is not a target.

Every client keeps a full local copy, works offline and syncs through the server.
Conflicts never overwrite data silently. See [docs/SPEC.md](docs/SPEC.md) for the full design.

## Status

Early development. Work proceeds one milestone at a time (spec section 17).

| Milestone | Content | State |
| --- | --- | --- |
| M0 Foundations | Data model, SQLite store and migrations, config loading, CI | **done** |
| M1 CLI with local items | Item commands, editor flow, search, links, export/import | **built**; in daily use until the two-week check |
| M2 Server and item sync | `lifed` sync API, pairing, merging; mobile spike | **done** (mobile spike: go for Wails on Android, [decision 0019](docs/decisions/0019-mobile-spike.md)) |
| M3 DAV in the server | CalDAV/CardDAV, Radicale importer | **done** (real data imported with no rejects; DAVx⁵ and Thunderbird pass, [decision 0024](docs/decisions/0024-dav-client-matrix.md)) |
| M4 CLI for calendar, tasks, journal, contacts; cut-over | DAV in `/api/sync`, `life cal/task/journal/contact`, `lifed check/backup/restore/export`, `deploy/` | **built**; cut-over and four-week check pending ([docs/cutover.md](docs/cutover.md)) |
| M5 Desktop app | `core/client`, `core/render`, `app/services`, `life-desktop` (Wails v3, Svelte 5) | **built**; in daily use until the check (CLI and desktop on one database), see [docs/desktop-checklist.md](docs/desktop-checklist.md) |
| M6 Android app | `life-android` (same frontend and services), sync that follows the phone's lifecycle | **built**; the week offline on the phone is next, see [docs/android-checklist.md](docs/android-checklist.md) ([decision 0034](docs/decisions/0034-android-app.md)) |

What works today:

- `life` manages memos, notes, ideas, projects and articles in a local SQLite
  database: create, list, show, edit in `$EDITOR`, change fields with `set`,
  archive, delete, convert between types, promote an idea to a project.
- Editing is crash-safe: `life recover` finishes edits left behind.
- Full-text search with filters, tags, links and backlinks.
- `life export` writes everything as Markdown files (optionally committed to git);
  `life import` reads them back without overwriting anything.
- `life import --markdown <dir>` brings a folder of Markdown files in as notes:
  frontmatter fields, a category from the folders, attachments and links between
  them; the desktop app does it from Settings → Import. Notes have a `category`
  (`Software / Go`): `life note list --category`, `life note categories`.
- `life doctor`, `life config`, shell completion, `--json` output.
- `life mcp` serves MCP tools on stdio for an AI assistant (Claude Code:
  `claude mcp add life -- life mcp`), on the local database, offline;
  `[mcp]` in `config.toml` picks the toolsets and read-only mode, and
  `life mcp tools` lists them. Toolsets for notes, articles, memos, ideas and
  projects list, search, read, create, change and archive them (mark an
  article read, promote an idea); tasks, calendar, journal and contacts are
  listed (open or overdue tasks, the agenda, entries by day, contacts by
  name or phone), read, created and changed field by field, keeping the rest
  of the iCalendar or vCard as it was (complete a task, add to the day's
  journal entry). An update is refused when the item changed since the
  assistant read it. There is no delete tool.
- `life sync retry` sends changes the server rejected again, after a server update.
- `lifed serve` runs the sync server over HTTPS; `lifed pair` and
  `lifed devices list|revoke` manage devices; `lifed migrate` creates or
  upgrades the database.
- `life login` pairs a device (token in the OS keyring); every change syncs right
  after, offline changes wait in the outbox, and `life sync` syncs on demand.
- Merging never loses data: different fields and different lines merge; the
  same field changed twice keeps the first and records the other
  (`life conflicts`); clashing lines go to a conflict copy; an edit beats a
  delete. Editing an item that a sync changed meanwhile merges too.
- `lifed serve` also serves CalDAV and CardDAV under `/dav/` (calendars, task
  lists, journals, address books; time-range queries with recurrence;
  sync-collection). Objects are stored byte for byte.
  `lifed devices add-dav <name>` creates an app password for a DAV client.
- `lifed import radicale` imports a Radicale user's calendars and address
  books; it can be run again, and reports every reject with its reason.
- Calendars, task lists, journals and address books sync to `life` too, and
  merge property by property with what phones write over CalDAV/CardDAV.
- `life cal agenda|add|show|edit|rm` (recurrences expanded, offline),
  `life task add|list|done|…`, `life project tasks`, `life journal today|new|list|…`
  and `life contact list|find|new|…`. Dates like `fri 2pm` or `+3d`; edits in
  `$EDITOR` change only the properties you touched.
- `life collections default` keeps this device's default collections in the
  database; with several that fit and none the default, `life` lists them.
- Search, links, `life collections`, export and import cover events, tasks,
  journal entries and contacts.
- `lifed collections`, `lifed check` (integrity), `lifed backup` and
  `lifed restore` (new epoch; clients resend what the backup lacks),
  `lifed export --git`; a systemd unit, Dockerfile, Litestream config and a
  nightly backup timer in `deploy/`.
- Attachments: `life <type> attach` adds files (up to 50 MB) to an item,
  `life attachment get|open|rm` uses them. Files sync through the server and are
  downloaded when first needed (or all of them, with `sync.attachments = "all"`);
  exports include them; `lifed check --blobs` verifies them.
- `life <type> publish <ref>` (or the globe button in the app) marks items for a website; `life site
  init|theme|build|serve` makes a Hugo site of them, one section per type (or per notebook),
  with a theme from git, an archive or a folder (Hugo required), page sections you write
  yourself, a generated menu, the site's name, slogan and license kept in `site.toml`
  (`init --title --description --license`), and optionally a Hugo site per section for (sub)domains
  (`init --domains`); the desktop app does the same from Settings → Website, with a preview in the browser.

- `life-desktop` (build it from `app/wails`, see [docs/setup.md](docs/setup.md)) shows
  and edits the same database as `life`: today, items with properties and
  backlinks, an editor with live preview and `[[` completion, tasks, a
  day/week/month calendar, journal, contacts, a Ctrl+K palette (commands and
  search), conflicts, pairing
  and background sync, a tray icon (also in XEmbed trays: polybar, i3bar,
  tint2), a quick-capture window
  (`life-desktop --capture`), and a quick list of one item type with a quick
  viewer (`life-desktop --list memo`, `--view <id>`), and the palette in a
  window of its own (`life-desktop --palette`). Paste or drop files into the editor to attach
  them; images show in the text, and `{{< attachment <id> >}}` shortcodes play
  audio and video and show PDFs, CSV/XLSX sheets, text files and STL 3D models. Code blocks marked
  ` ```bash run ` get a Run button, with the output below, once turned on.
  Settings → Configuration changes every `config.toml` setting, keeping the
  file's comments. A Collections page manages notebooks,
  calendars and address books and the defaults; with no default the app asks
  which collection to use. Tasks is a board with a column per task list
  (chosen in Settings → Tasks); drag a task to another column to move it.

- `life-android` (build it from `app/wails`, see [docs/setup.md](docs/setup.md))
  runs on an Android phone or tablet with a touch layout (tabs, sheets, a plain
  editor with a toolbar, a two-week agenda, swipe to complete) and its own database,
  pairs with `lifed` and syncs on start, on return to the app, after changes,
  when the network comes back, and about every 15 minutes while closed (a
  WorkManager job); the token is kept in the Android Keystore.

- Releases (decision 0050): a version tag builds every part on GitHub Actions
  into one GitHub release with `install.sh` and `install.ps1`, `SHA256SUMS`
  and build provenance; `lifed` also as `.deb`, `.rpm` and the image
  `ghcr.io/alexandrelamberty/lifed`. Every push to `master` updates an `edge`
  pre-release. No release is published yet: the first is `v0.1.0-rc.1`.

Radicale stays in service until
the cut-over in [docs/cutover.md](docs/cutover.md) is done.

## Quick start

From a release (Linux, macOS; on Windows `install.ps1`, see
[docs/setup.md](docs/setup.md#install-from-a-release)):

```sh
curl -fsSL https://github.com/alexandrelamberty/life/releases/latest/download/install.sh | sh                 # life, the CLI
curl -fsSL https://github.com/alexandrelamberty/life/releases/latest/download/install.sh | sh -s -- desktop   # the desktop app
curl -fsSL https://github.com/alexandrelamberty/life/releases/latest/download/install.sh | sh -s -- lifed     # the server
```

The parts do not depend on each other: the desktop app works without the CLI,
and both work without a server until you pair them with one.

From source, with Go 1.26 or newer:

```sh
git clone https://github.com/alexandrelamberty/life.git && cd life
go build -o bin/ ./cmd/life ./cmd/lifed

# Capture something
./bin/life memo "Try Life Suite"
./bin/life note new "First note" --tag test --no-edit
./bin/life memo list

# Create a server database in a scratch directory
LIFED_DATA_DIR="$PWD/tmp/lifed" ./bin/lifed migrate
# database …/tmp/lifed/lifed.db: schema version 4, epoch 01…
```

To sync, run `lifed serve` behind HTTPS, get a code with `lifed pair`, and run
`life login https://<server>` on each device. See [docs/setup.md](docs/setup.md).

See [docs/setup.md](docs/setup.md) for every command.

## Documentation

| Document | For |
| --- | --- |
| [docs/setup.md](docs/setup.md) | Installing (releases, install scripts), building and running every part |
| [docs/configuration.md](docs/configuration.md) | Every setting in `config.toml` and `lifed.toml`, file locations, environment variables |
| [docs/development.md](docs/development.md) | Working on the code: layout, rules, tests, migrations, CI, releases |
| [docs/dav-compat.md](docs/dav-compat.md) | Checking DAV clients against `lifed`; recording client sessions |
| [docs/cutover.md](docs/cutover.md) | Moving every device from Radicale to `lifed`, and the M4 acceptance checks |
| [docs/SPEC.md](docs/SPEC.md) | The specification: what will be built and why |
| [docs/decisions/](docs/decisions/) | Choices made during implementation that refine the spec |

## License

MIT, see [LICENSE](LICENSE).
