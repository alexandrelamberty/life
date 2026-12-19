<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/brand/banner-dark.png">
  <img alt="Life Suite: notes, tasks, calendar, journal and contacts, offline on every device, synced through your own server" src="docs/brand/banner-light.png">
</picture>

# Life Suite

A self-hosted suite for personal data: notes, memos, ideas, projects and articles
as Markdown, plus calendars, tasks, journal and contacts over CalDAV/CardDAV.
Every device keeps a full local copy, works offline and syncs through your own
server. Conflicts never overwrite data silently.

<a href="docs/screenshots/today-light.png"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/today-dark.png">
  <img alt="The desktop app's Today screen: overdue tasks, the day's agenda, shopping lists, the journal's week and pinned items" src="docs/screenshots/today-light.png">
</picture></a>

| Part | What it is |
| --- | --- |
| **`lifed`** | The server: one Go binary and one SQLite file. A sync API for the apps, and CalDAV/CardDAV for phones and other clients (a drop-in replacement for Radicale). |
| **`life`** | An offline-first CLI: everything in `$EDITOR` as Markdown. |
| **Desktop app** | Notes, tasks, calendar, journal, contacts, bookmarks and feeds in one window, with a command palette, quick capture and a tray icon. Linux and Windows. |
| **Android app** | The same app on a phone or tablet, with a touch layout and background sync. |

The parts do not depend on each other: use any of them, with or without a server.

## Features

- Notes, memos, ideas, projects and articles as Markdown, with tags, links,
  backlinks, full-text search and attachments (images, audio, video, PDF, sheets).
- Calendars, task lists, journals and address books that sync with DAVx⁵,
  Thunderbird and other CalDAV/CardDAV clients.
- Bookmarks imported from Firefox and the Chromium browsers and kept in sync
  with them through an extension, in a library with triage and link checks.
- Feeds (RSS, Atom, JSON Feed, YouTube) read by your server, with their read and
  starred state on every device; videos and podcasts play in mpv.
- Offline first: changes wait on the device and sync when the network is back.
  Merging works field by field and line by line, and keeps both sides of a real
  conflict.
- A desktop app with live Markdown preview, a task board, a day/week/month
  calendar and a Ctrl+K palette; an Android app that syncs in the background.
- A Hugo website from the items you mark as published.
- MCP tools, so an AI assistant can read and update your data, offline.
- Backups, integrity checks, an export to Markdown files (optionally in git), and
  an importer for Radicale.

Everything in detail: [docs/features.md](docs/features.md).

## A look around

The desktop app, in the light or dark theme to match yours (click a picture to see it full size).

<table>
<tr>
<td width="50%">

<a href="docs/screenshots/tasks-light.png"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/tasks-dark.png">
  <img alt="Tasks: a board of task lists with due dates and priorities" src="docs/screenshots/tasks-light.png">
</picture></a>

<p align="center"><b>Tasks</b></p>
</td>
<td width="50%">

<a href="docs/screenshots/calendar-light.png"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/calendar-dark.png">
  <img alt="Calendar: the week, with the tasks still to schedule" src="docs/screenshots/calendar-light.png">
</picture></a>

<p align="center"><b>Calendar</b></p>
</td>
</tr>
<tr>
<td width="50%">

<a href="docs/screenshots/notes-light.png"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/notes-dark.png">
  <img alt="Notes: Markdown with live preview, links and backlinks" src="docs/screenshots/notes-light.png">
</picture></a>

<p align="center"><b>Notes</b></p>
</td>
<td width="50%">

<a href="docs/screenshots/journal-light.png"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/journal-dark.png">
  <img alt="Journal: a day's entry, its mood and what else happened that day" src="docs/screenshots/journal-light.png">
</picture></a>

<p align="center"><b>Journal</b></p>
</td>
</tr>
<tr>
<td width="50%">

<a href="docs/screenshots/bookmarks-light.png"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/bookmarks-dark.png">
  <img alt="Bookmarks: the library, in folders, with tags" src="docs/screenshots/bookmarks-light.png">
</picture></a>

<p align="center"><b>Bookmarks</b></p>
</td>
<td width="50%">

<a href="docs/screenshots/feeds-light.png"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/feeds-dark.png">
  <img alt="Feeds: the unread entries and the reader" src="docs/screenshots/feeds-light.png">
</picture></a>

<p align="center"><b>Feeds</b></p>
</td>
</tr>
</table>

## Install

Install the latest release, built for Linux, Windows and Android. On Linux:

```sh
curl -fsSL https://github.com/alexandrelamberty/life/releases/latest/download/install.sh | sh                   # life, the CLI
curl -fsSL https://github.com/alexandrelamberty/life/releases/latest/download/install.sh | sh -s -- desktop     # the desktop app
curl -fsSL https://github.com/alexandrelamberty/life/releases/latest/download/install.sh | sh -s -- lifed       # the server
```

- **Windows** (PowerShell): `irm https://github.com/alexandrelamberty/life/releases/latest/download/install.ps1 | iex`,
  with `$env:LIFE_COMPONENT = 'desktop'` for the app.
- **Android**: download `life-android.apk` from the
  [latest release](https://github.com/alexandrelamberty/life/releases/latest) on
  the phone and open it.
- **Docker** (the server): `ghcr.io/alexandrelamberty/lifed:latest`.

To try the latest state of `master` instead, replace `latest/download` with
`download/edge` (image tag `lifed:edge`); edge builds may break.

The scripts check every download against the release's `SHA256SUMS`. Other ways,
and building from source: [docs/setup.md](docs/setup.md).

## Up and running

**1. The server.** `lifed` needs HTTPS. With a certificate and key in
`/etc/lifed/`, write `/etc/lifed/lifed.toml`:

```toml
listen = "0.0.0.0:8443"

[tls]
mode      = "files"
cert_file = "/etc/lifed/lifed.crt"
key_file  = "/etc/lifed/lifed.key"
```

and start it: `sudo systemctl enable --now lifed`. Behind a reverse proxy
(Caddy, nginx, Traefik) or in Docker, see
[Server (lifed)](docs/setup.md#server-lifed).

**2. Pair each device.** On the server, `sudo -u lifed lifed pair` prints a
one-time code. Then, on each device:

- CLI: `life login https://<your server>:8443` and type the code.
- Desktop app: Settings → Sync, the server URL and the code (nothing to do if
  `life login` ran on the same computer: they share one database).
- Android: tap "Not paired: set up sync", the server URL and the code.

**3. Phones and other DAV clients.** `sudo -u lifed lifed devices add-dav phone`
prints an app password. In DAVx⁵ or Thunderbird, use `https://<your server>:8443/`,
any user name and that password.

**Without a server**, everything works on one device: `life memo "Try Life Suite"`,
`life memo list`, or open the desktop app.

## Status

Early and changing fast (0.x): in daily use by its author on Linux and Android,
and being tested on Windows. Planned work is in the
[specification](docs/SPEC.md), progress in
[docs/development.md](docs/development.md#milestones).

## Documentation

| Document | For |
| --- | --- |
| [docs/features.md](docs/features.md) | Everything Life Suite does today, part by part |
| [docs/setup.md](docs/setup.md) | Installing, building and using every part: server, CLI, desktop and Android apps |
| [docs/configuration.md](docs/configuration.md) | Every setting in `config.toml` and `lifed.toml`, file locations, environment variables |
| [docs/cutover.md](docs/cutover.md) | Moving every device from Radicale to `lifed` |
| [docs/dav-compat.md](docs/dav-compat.md) | Checking DAV clients against `lifed` |
| [docs/translating.md](docs/translating.md) | Translating the apps into another language |
| [docs/development.md](docs/development.md) | Working on the code: layout, rules, tests, CI, releases, milestones |
| [docs/SPEC.md](docs/SPEC.md) | The specification: what will be built and why |
| [docs/decisions/](docs/decisions/) | Choices made during implementation that refine the spec |

## License

MIT, see [LICENSE](LICENSE).
