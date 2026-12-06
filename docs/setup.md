# Setup

How to build, install and run `life` and `lifed` in their current state (milestone
M2: items sync between devices through `lifed`). Sections marked *later* describe
what the spec plans and are not built yet.

## Requirements

- Go 1.26 or newer. The `go` command downloads a newer toolchain automatically if
  yours is older, unless `GOTOOLCHAIN=local` is set.
- No C compiler is needed to build: SQLite is pure Go (`modernc.org/sqlite`).

Release binaries are built for linux/amd64, linux/arm64, darwin/arm64 and
windows/amd64. Other platforms that Go supports should work but are not tested.

## Build

```sh
go build -trimpath -o bin/ ./cmd/life ./cmd/lifed
```

To stamp a version:

```sh
go build -trimpath -ldflags "-X life/internal/buildinfo.Version=v0.1.0" -o bin/ ./cmd/life ./cmd/lifed
```

To cross-compile, set `GOOS` and `GOARCH`, for example
`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build …`.

Or install into `$(go env GOPATH)/bin`:

```sh
go install ./cmd/life ./cmd/lifed
```

## Server (`lifed`)

### Install

```sh
sudo install -m 0755 bin/lifed /usr/local/bin/lifed
sudo useradd --system --home /var/lib/lifed --shell /usr/sbin/nologin lifed
sudo install -d -o lifed -g lifed -m 0700 /var/lib/lifed
sudo install -d -m 0755 /etc/lifed
```

### Configure

Create `/etc/lifed/lifed.toml`. The file is optional: every key has a default. A
typical setup behind a reverse proxy on the same host:

```toml
listen   = "127.0.0.1:5232"   # Radicale's port
data_dir = "/var/lib/lifed"

[tls]
mode = "off"                  # TLS terminated by the local proxy (Caddy, nginx)
```

Or serving TLS directly, for example with a Tailscale certificate
(`tailscale cert`):

```toml
listen = "100.64.0.1:443"

[tls]
mode      = "files"
cert_file = "/etc/lifed/host.crt"
key_file  = "/etc/lifed/host.key"
```

`lifed` refuses `tls.mode = "off"` on any address other than loopback, because TLS
is always required. See [configuration.md](configuration.md) for every key and
environment variable.

**Behind a proxy on another machine** (for example Traefik in front of a
container): the proxy cannot reach a loopback address, so `lifed` serves TLS
itself and the proxy forwards to it over HTTPS. A self-signed certificate is
enough for that hop:

```sh
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
  -keyout /etc/lifed/lifed.key -out /etc/lifed/lifed.crt -days 365 \
  -subj /CN=lifed -addext "subjectAltName=IP:<lifed-ip>"
```

```toml
listen = "0.0.0.0:8443"

[tls]
mode      = "files"
cert_file = "/etc/lifed/lifed.crt"
key_file  = "/etc/lifed/lifed.key"
```

A Traefik route for it (file provider):

```yaml
http:
  routers:
    lifed:
      rule: "Host(`lifed.example.org`)"
      entryPoints: [websecure]
      service: lifed
      tls:
        certResolver: <your-resolver>
  services:
    lifed:
      loadBalancer:
        serversTransport: lifed-tls
        servers:
          - url: "https://<lifed-ip>:8443"
  serversTransports:
    lifed-tls:
      rootCAs: [/etc/traefik/lifed.crt]   # or insecureSkipVerify: true
```

Give the route no login middleware (forward-auth and the like): DAV clients
cannot log in through a web page. Behind a proxy, `lifed` sees every request
coming from the proxy's address, so the limit of 10 failed logins a minute
applies to all clients together (*later*: reading the client address from the
proxy).

### Create the database

```sh
sudo -u lifed lifed migrate
# database /var/lib/lifed/lifed.db: schema version 3, epoch 01…
```

`migrate` is safe to run again. It applies only pending migrations, and it leaves
the epoch unchanged. `lifed serve` also migrates at start, so this step is
optional.

The data directory then holds:

| Path | Content |
| --- | --- |
| `lifed.db` (+ `-wal`, `-shm`) | The SQLite database, in WAL mode |
| `blobs/` | Attachment files (*later*) |
| `import-rejects/` | Files `lifed import radicale` could not import, with their reasons |

### Run

```sh
sudo -u lifed lifed serve
# {"time":"…","level":"INFO","msg":"listening","addr":"127.0.0.1:5232","tls":"off","epoch":"01…",…}
```

`serve` answers the sync API under `/api/` and CalDAV/CardDAV under `/dav/` (see
*Calendars and contacts over DAV* below). It logs JSON lines to stderr (one per request, at `log_level`), stops cleanly
on Ctrl-C or SIGTERM, and removes deleted items older than
`retention.tombstone_days` at start and then daily. Clients reach it over HTTPS
only (see *Configure*).

A systemd unit, a Docker image, and backups with Litestream and the restore
procedure are *later* (M4, spec section 14).

### Pair a device

Each device gets its own token. On the server:

```sh
sudo -u lifed lifed pair
# Pairing code: 7KQ2M-X9D4F
# Valid once, until 14:32. On the device, run:
#   life login <server-url>
```

Then run `life login` on the device (see *Sync* below) and type the code. The
server may keep running while you pair.

| Command | Does |
| --- | --- |
| `lifed pair` | Print a one-time pairing code, valid for 10 minutes |
| `lifed devices list [--json]` | Paired devices and DAV app passwords: ID, name, scope (`app` or `dav`), when added, last seen, last cursor (`-` for DAV), active or revoked |
| `lifed devices add-dav <name>` | Create an app password for a CalDAV/CardDAV client and print it once |
| `lifed devices revoke <id>` | Revoke a device or app password (ID or a unique prefix); it stops working at once |
| `lifed import radicale <dir> [--dry-run] [--json]` | Import a Radicale user's calendars and address books |
| `lifed migrate` | Create or upgrade the database, then exit |
| `lifed serve` | Run the server |
| `lifed version` | Print the version |

All commands take `--config <file>` (see [configuration.md](configuration.md)).

### Calendars and contacts over DAV

`lifed serve` is a CalDAV and CardDAV server for third-party clients (DAVx⁵,
Thunderbird). Each client
gets its own app password:

```sh
sudo -u lifed lifed devices add-dav phone
# App password for phone (device 01…):
#   kqnbp3-f5gbgn-t284c3-sjrdza
# It is shown only now. In the client, use the server URL https://<host>/ (or .../dav/),
# any user name, and this password.
```

`lifed devices list` shows it with scope `dav`, and `lifed devices revoke <id>`
revokes it. The user name is ignored; any value works.

| Client | Account settings |
| --- | --- |
| DAVx⁵ (Android; Tasks.org for tasks) | *Login with URL and user name*: `https://<host>/`; contact groups: the same method as your existing account; *per-contact categories* if your contacts carry `CATEGORIES` |
| Thunderbird | Calendars: *New calendar → On the network*, location `https://<host>/`. Contacts are added separately: *Address Book → New Address Book → Add CardDAV Address Book*, same URL. The user name may not be empty |

These are the clients that are tested ([decision 0024](decisions/0024-dav-client-matrix.md)).
Other standard CalDAV/CardDAV clients (macOS Calendar and Contacts, jtx Board)
should work but are not tested.

The URLs under `/dav/`:

| Path | What |
| --- | --- |
| `/.well-known/caldav`, `/.well-known/carddav` | Redirect to `/dav/` |
| `/dav/principals/me/` | The one user |
| `/dav/calendars/me/<slug>/` | A calendar, task list or journal |
| `/dav/addressbooks/me/<slug>/` | An address book |

Clients can create, rename and colour calendars and address books, and create,
change, move and delete events, tasks, journal entries and contacts. Objects
are stored exactly as the client sent them. Time-range queries handle
recurrence, exceptions and time zones; `sync-collection` gives clients
incremental sync. Not supported: server-side expansion of recurrences
(`expand`; clients get the full object), and time ranges on alarms
([decision 0022](decisions/0022-dav-in-m3.md)).

`life sync` also brings these calendars, task lists, journals and address
books to the device and sends its changes back (see *Sync* below).

### Import from Radicale

`lifed import radicale` reads Radicale's file storage for one user (the folder
`collection-root/<user>`) and imports every calendar and address book. Stop
Radicale or use a copy of its folder, so files do not change during the import.
`lifed serve` may keep running.

```sh
sudo -u lifed lifed import radicale /var/lib/radicale/collections/collection-root/me --dry-run
# (output for the test fixture testdata/radicale/collection-root/me)
# Dry run: nothing was written.
# skipped README: a file outside any collection
# addressbook contacts: created; 2 added, 0 updated, 0 unchanged, 0 rejected
# calendar jtx: created; 1 added, 0 updated, 0 unchanged, 0 rejected
# notes/: skipped: no calendar or address book tag in .Radicale.props (1 files)
# calendar personal: created; 3 added, 0 updated, 0 unchanged, 3 rejected
#   REJECTED broken.ics: invalid object: VEVENT DTSTART: invalid DATE-TIME "2024-03-12"
#   REJECTED event2.ics: its UID is already used by event.ics in this collection
#   REJECTED journal.ics: component not allowed: the calendar takes VEVENT, VTODO (C:supported-calendar-component-set)
# Total: 6 added, 0 updated, 0 unchanged, 3 rejected.
```

Without `--dry-run` it writes the same, in one transaction, and copies every
rejected file with a `.reason.txt` next to it to
`<data_dir>/import-rejects/<time>/<collection>/`. Folder and file names become
the URL segments, so clients keep their paths.

Running it again is safe:

- an object whose text is unchanged is left alone;
- one whose text changed in Radicale is replaced and listed as
  `updated <file> (differed from lifed)`;
- one that is in lifed but no longer in Radicale is listed as `only in lifed`
  and kept.

Folders without a calendar or address book tag, nested folders and hidden
files are listed as skipped. The command exits with 0 even when objects are
rejected; read the report. `--json` prints the report as JSON.

## CLI (`life`)

### Install

Copy `bin/life` somewhere on your `PATH`, for example `~/.local/bin/`.

### Configure

`life` works without a config file. To change defaults, create `config.toml` in the
config directory (`~/.config/life/` on Linux, `~/Library/Application Support/life/`
on macOS, `%APPDATA%\life\` on Windows):

```toml
editor     = "nvim"
week_start = "monday"

[defaults]
notebook = "inbox"
```

See [configuration.md](configuration.md) for every key, file location and override.

### Use

`life` works on the local database (`~/.local/share/life/life.db` on Linux), so
every command works offline. Once the device is logged in to a `lifed` server
(see *Sync*), changes are synced after each command and with `life sync`.

The grammar is `life <noun> <verb> [args] [flags]`. Run `life --help`, or
`life <noun> --help`, for the full list.

#### Items

There are five item types: `memo`, `note`, `project`, `idea` and `article`. Every
type has the same verbs.

| Command | Does |
| --- | --- |
| `life <type> new [title] [--tag t]… [--collection c] [--no-edit]` | Create an item. Opens the editor, unless `--no-edit` is given or text is piped on stdin (it becomes the body) |
| `life <type> list [--tag t]… [--status s] [--archived\|--all] [--sort updated\|created\|title] [--limit n] [--collection c]` | List items, newest change first. Pinned items are marked `*`. Archived items are hidden unless `--archived` (only archived) or `--all` |
| `life <type> show <ref> [--raw\|--render]` | Print the item as Life Markdown. `--raw` prints only the body; `--render` formats it for the terminal |
| `life <type> edit <ref>` | Edit the item in your editor (see below) |
| `life <type> set <ref> key=value…` | Change fields without the editor |
| `life <type> archive <ref>` / `unarchive <ref>` | Hide from or bring back to default lists |
| `life <type> rm <ref> [--yes]` | Delete. Asks first; without a terminal, `--yes` is required |
| `life <type> convert <ref> <new-type>` | Change the type. Fields the new type lacks move to extra fields, so converting back restores them |
| `life memo "text"` | Capture a memo in one line |
| `life idea promote <ref>` | Create a project from an idea; both are linked and the idea's `promoted_to` is set |
| `life article add <url> [--title t] [--tag t]…` | Save an article by URL (fetching its content is *later*) |

`life project tasks` arrives with tasks in M4 (*later*).

A `<ref>` is a full ID, a unique ID prefix of 4 or more characters, or part of the
title as written, spaces included (case does not matter; for a memo without a
title, its first line). An exact
title match wins over partial ones. When several items match, `life` lets you pick
one: with `fzf` if it is installed, otherwise from a numbered list. Without a
terminal it exits with code 4 and lists the matches.

```sh
life memo "Buy milk"
life note new "Go tips" --tag dev/go --no-edit
echo "Save articles, read them offline." | life idea new "Read-later app"
life idea set read-later status=growing tags+=selfhost
life idea list
life idea show read-later
life idea promote read-later
```

Commands that create or change an item print its ID on stdout, and a short message
on stderr, so scripts can capture the ID:

```sh
id=$(life memo "Call the bank")
```

#### Life Markdown

`show` and the editor use the same text format: YAML frontmatter between `---`
lines, then the Markdown body.

```markdown
---
id: 01KA8K2Q7XG4M9T3V5W8Y0ZB1C
type: idea
title: Read-later app
collection: inbox
tags: [selfhost]
links: []
pinned: false
archived: false
status: growing
promoted_to: null
created: 2026-11-23T19:20:00.000+01:00
updated: 2026-11-23T19:41:12.345+01:00
rev: 0
---
Save articles, read them offline. See [[01KA7P3A0B1C2D3E4F5G6H7J8K]].
```

- The common fields come first, then the fields of the type (an empty one shows
  as `null`), then any other keys you add, sorted, then `created`, `updated` and
  `rev`. Times are shown in your time zone.
- Keys `life` does not know are kept as they are. Add `mood: curious` and it stays.
- `id`, `type`, `created`, `updated` and `rev` are read-only. If you change them in
  the editor, the change is undone with a warning. Use `convert` to change the type.
- `[[<id>]]` or `[[<id>|label]]` in the body links to another item.

Fields per type:

| Type | Fields |
| --- | --- |
| memo | `due` (date) |
| note | `source` (URL) |
| idea | `status`: seed, growing, ready, done, dropped; `promoted_to` (project ID) |
| project | `status`: planned, active, paused, done, cancelled; `start`, `due` (dates); `area`; `task_list` (calendar slug) |
| article | `url`, `author`, `site`, `published` (date), `read_status`: unread, reading, read; `rating` (1–5) |

Dates are written `YYYY-MM-DD`.

#### Editing

`life <type> edit <ref>` writes the item to a buffer file in the state directory
(`~/.local/state/life/edits/<id>.md` on Linux) and opens your editor (`editor` in
`config.toml`, else `$VISUAL`, else `$EDITOR`, else `vi`).

- Saving without changes deletes the buffer and prints `no changes`.
- If the text does not parse or a field is invalid, the error is put at the top
  of the buffer as `# life:` lines and the editor opens again. Save an empty file
  to cancel.
- If the item changed while you were editing (a sync ran, or another command
  saved it), your edit is merged into it. Fields changed on both sides keep the
  other value, and yours is recorded for `life conflicts`; body lines changed on
  both sides keep the other text, and yours goes to a conflict copy. If the item
  was deleted meanwhile, it is restored with your edit.
- `life <type> new` uses the same flow, starting from a template. Leaving the
  template unchanged creates nothing.

The buffer stays until the edit finishes, so a crash or a closed terminal loses
nothing. `life recover` finds leftover buffers:

| Command | Does |
| --- | --- |
| `life recover` | On a terminal, asks for each buffer: resume in the editor, apply as is, discard, or skip. Otherwise lists them |
| `life recover list` | List leftover buffers (`changed` means you typed something) |
| `life recover apply <id>` | Save a buffer as it is |
| `life recover resume <id>` | Reopen a buffer in the editor |
| `life recover discard <id>` | Delete a buffer |

#### Changing fields with `set`

```sh
life project set "Read-later app" status=active due=2027-03-31
life note set "Go tips" tags+=golang,cli    # add tags
life note set "Go tips" tags-=cli           # remove a tag
life note set "Go tips" source=             # clear a field
life note set "Go tips" collection=work     # move to another notebook
life note set "Go tips" reviewed=true       # an extra field (value read as YAML)
```

`+=` and `-=` work on `tags` and `links`. `type` and the read-only fields cannot be
set.

#### Templates

To start new items from your own template, put a Life Markdown file in the
templates directory (`~/.config/life/templates/<type>.md` on Linux). Every key is
optional; the ones present replace the defaults, and the body becomes the
starting body. For example `templates/project.md`:

```markdown
---
tags: [weekly]
status: active
---
## Goals

## Notes
```

#### Search, tags and links

```sh
life search ete                   # finds "Été à Paris": accents are ignored
life search "read later" proj*    # a phrase and a prefix
life search type:idea tag:selfhost status:growing
life search budget in:work before:2026-01-01
life tags                         # every tag with its number of items
life links "Go tips"              # outgoing links and backlinks
```

Filters: `type:`, `tag:` (also matches child tags: `tag:dev` finds `dev/go`),
`status:`, `is:archived`, `is:pinned`, `before:` and `after:` (creation date,
`YYYY-MM-DD`), `in:<notebook>`. Archived items are left out unless `is:archived`
is given. `--type`, `--tag` and `--limit` (default 50) work as flags too.

A link to an item that does not exist (deleted, or not synced yet) is shown as
missing, never as an error.

#### Notebooks

Items live in notebooks. The default notebook (`inbox`, or `defaults.notebook` in
`config.toml`) is created on first use.

```sh
life collections list
life collections new work --name "Work"
life note new "Q1 plan" --collection work --no-edit
life collections rename work job      # items move with it
life collections rm job               # only when empty
```

Using an unknown notebook is an error (exit code 5); create it first. Calendars
and address books arrive in M4 (*later*).

#### Export and import

```sh
life export ~/life-export             # Markdown, iCalendar, vCard + manifest.json
life export ~/life-export --git       # also commit the result (git init on first use)
life import ~/life-export --dry-run   # show what would happen
life import ~/life-export
```

- The folder must be missing, empty, or an earlier export, whose content is
  replaced (a `.git` folder is kept). With `--git`, an export without changes
  makes no commit.
- Items are written to `items/<type>/<year>/<id>--<title>.md`, notebooks to
  `notebooks/<slug>/collection.json`. Times are in UTC so the files do not depend
  on your time zone.
- Export is one-way: editing the files changes nothing until you run `import`.
- Import adds what is missing and never overwrites. An item that differs from
  your local copy is reported as a conflict and left alone, and `import` then
  exits with code 1. Importing into an empty database restores everything.

#### Checks and settings

```sh
life doctor              # config, database, search index, editor, leftover edits, outbox, server
life doctor --reindex    # rebuild the search index and links first
life config get          # every setting
life config get defaults.notebook
life config path         # where the config, database and edit buffers are
life config edit         # edit config.toml; checked on save
```

`life config set` is *later*.

#### Output for scripts

Every read command accepts `--json` (same as `--format json`) for stable JSON,
and `--format plain` for tab-separated lines without a header. Tables show a
10-character ID prefix; `plain` and `json` show full IDs.

Items in JSON:

```json
{
  "id": "01KA8K2Q7XG4M9T3V5W8Y0ZB1C",
  "type": "idea",
  "title": "Read-later app",
  "collection": "inbox",
  "tags": ["selfhost"],
  "links": [],
  "pinned": false,
  "archived": false,
  "meta": {"status": "growing", "promoted_to": null},
  "extra": {},
  "body": "Save articles, read them offline.",
  "created": "2026-11-23T18:20:00.000Z",
  "updated": "2026-11-23T18:41:12.345Z",
  "rev": 0
}
```

`meta` always holds every field of the type, `null` when unset. Times are UTC.

| Exit code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | General error (also: `import` left objects out, `doctor` found a failure) |
| 2 | Usage error (unknown command or flag, missing argument, `rm` without `--yes` and no terminal) |
| 3 | Not found |
| 4 | Ambiguous reference and no terminal to choose |
| 5 | Validation error (bad field value, unknown notebook, invalid config) |
| 6 | Sync or network error, from `life sync` and `life login` (the local change is saved) |

Global flags: `--db <path>` (or `LIFE_DB`) uses another database, which is handy
for tests. `--no-sync` (or `--offline`) skips the automatic sync after the
command. Colours follow `NO_COLOR` and are only used on a terminal.

#### Shell completion

```sh
life completion bash > ~/.local/share/bash-completion/completions/life
life completion zsh  > "${fpath[1]}/_life"
life completion fish > ~/.config/fish/completions/life.fish
```

Completion suggests item IDs (with titles), tags and notebooks from the local
database.

#### Later

Calendar, tasks, journal and contacts (`life cal`, `life task`, `life journal`,
`life contact`) arrive in M4. The full plan is in spec section 11.

### Sync

Pair the device once, with a code from `lifed pair` on the server:

```sh
life login https://lifed.example.ts.net
# Pairing code (run `lifed pair` on the server): 7KQ2M-X9D4F
# Paired with https://lifed.example.ts.net as "laptop" (device 01…).
# Synced: 12 received, 3 sent. (full resync: first)
```

The URL must use https; without an argument it is `server_url` from
`config.toml`. The device token goes to the OS keyring (Secret Service, macOS
Keychain, Windows Credential Manager), never to a file. On a machine without a
keyring, use `life login --print-token --code <code> > token`, keep the token
somewhere safe, and set `LIFE_TOKEN` to it.

From then on, every command that changes something syncs right after, for at
most 2 seconds. If the server cannot be reached the command still succeeds: the
change waits in the outbox and goes with the next sync. Items you created before
logging in are sent on the first sync; if two devices both created the default
notebook, the one the server got first is kept and the other device's items move
into it.

| Command | Does |
| --- | --- |
| `life login [<url>] [--code c] [--name n] [--print-token]` | Pair this device and sync. `--name` defaults to the host name |
| `life sync [--full] [--json]` | Sync now. `--full` reloads the whole server state (local changes are kept) |
| `life sync status [--json]` | Server, device, last sync, last error, waiting and rejected changes, open conflicts |
| `life conflicts [--all] [--json]` | Field conflicts and conflict copies (also `life conflicts list`) |
| `life conflicts show <id>` | The value that was kept and the one that was replaced, per field; for an event, task, journal entry or contact, the properties both devices changed and this device's whole version |
| `life conflicts resolve <id>` | Mark a field conflict handled |
| `life logout` | Forget the server and token. Local data and waiting changes stay |

Conflicts never overwrite your data silently:

- When two devices change different fields, or different lines of a body, both
  changes are kept.
- When both change the same field, the version the server got first wins on
  every device, and the other value is recorded: `life conflicts show <id>` shows
  both. Edit the item if you want the other value back, then
  `life conflicts resolve <id>`.
- When both change the same lines of a body, the item keeps the first version,
  and the other text goes into a new item titled
  `<title> (conflict <device> <date>)`, tagged `conflict` and linked to the
  original. Keep what you want in one of them and delete the other.
- An edit always beats a delete: an item deleted on one device and edited on
  another comes back.

`life sync status` lists changes the server rejected (for example a body over
the server's size limit). They stay on the device and are sent again once you
edit the item.

`life doctor` checks that the server answers, that it accepts this device's
token, and that the two clocks agree.
- Events, tasks, journal entries and contacts merge property by property (the
  title, the location, each attendee, each e-mail address…). When both devices
  changed the same property, the version the server got first wins and the
  other device's whole entry is recorded in `life conflicts`.
