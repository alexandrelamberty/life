# Life Suite — Project Specification

2026-11-23 · Status: Draft v0.1

## How to use this spec

You don't need to read this spec front to back. Sections 1–2 give the purpose and the fixed decisions, sections 3–16 describe each part of the system, section 17 gives the build order, and section 18 lists what is still undecided. Section 17 also has a table of the sections each milestone needs.

**Building with Claude Code:**

1. Export this doc as Markdown and save it in the repository as `docs/SPEC.md`.
2. Add a `CLAUDE.md` at the repository root. It should point to `docs/SPEC.md`, say that the decisions in section 2 are fixed, and name the current milestone.
3. Work on one milestone per session. Start by asking for a plan based on that milestone's sections only (for example: "Read sections 4, 5 and 6 of docs/SPEC.md and plan milestone M0"). Review the plan, then let it write code.
4. A milestone is finished when its "Done when" criteria pass. Then update the current milestone in `CLAUDE.md` and start a fresh session.
5. When an implementation choice changes the spec, update `docs/SPEC.md` in the same change. From then on, the repository copy is the master.

## 1. Overview

Life Suite (working name) is a self-hosted, single-user system for personal data: calendar, tasks, journal, contacts, memos, notes, projects, ideas and articles. A Go server replaces Radicale and is the hub; a CLI, a desktop app and an Android app all work fully offline and sync through it.

### Goals

- **G1. Replace Radicale.** Standard CalDAV/CardDAV so DAVx⁵ and Thunderbird keep working (decision 0024).
- **G2. Offline-first everywhere.** CLI, desktop and mobile read and write with no network; changes sync later without loss.
- **G3. CLI first.** Every operation (CRUD, list, search) exists in the CLI before any GUI.
- **G4. Edit in Vim.** Document items open in `$EDITOR` as Markdown + YAML frontmatter and are parsed back on save.
- **G5. One Go core.** Model, storage, sync and DAV logic are written once and shared by every client.
- **G6. Never lose data.** Conflicts are merged or kept as copies, never silently overwritten; lossless export always available.

### Non-goals (v1)

- Multi-user sharing, permissions or ACLs (one user, several devices).
- Meeting invitations by email (iTIP/iMIP scheduling), free/busy.
- Real-time collaborative editing.
- A public internet-facing service (access via VPN/Tailscale is assumed).
- End-to-end encryption (server is trusted; revisit later).

### Glossary

| Term | Meaning |
| --- | --- |
| Item | A Markdown document object: memo, note, project, idea, article, page, news, work, gallery, bookmark, feed |
| DAV object | A raw iCalendar (VEVENT, VTODO, VJOURNAL) or vCard resource in a collection |
| Collection | A DAV calendar or address book, or an item notebook |
| Revision (`rev`) | Server-wide, monotonically increasing integer assigned to every change |
| Cursor | The last `rev` a client has pulled |
| Outbox | Client-side queue of local changes not yet acknowledged by the server |
| Base version | The last server version a client saw for an object; used for 3-way merges |
| Projection | A file rendered from the database (edit buffer or export); never a source of truth |

## 2. Key decisions

These decisions are fixed for v1; changing one means revisiting most of this spec.

| # | Decision | Rationale |
| --- | --- | --- |
| D1 | **The database is the single source of truth.** Files are projections (edit buffers, exports). | Structured queries, clean sync, schema migrations instead of mass file rewrites. |
| D2 | **DAV objects are stored as raw iCalendar/vCard text**, plus extracted index columns. | Third-party clients add properties (alarms, `X-` props); they must survive every round trip. |
| D3 | **Items are stored as structured columns + `meta`/`extra` JSON + Markdown `body`.** Frontmatter is generated on output and parsed on input. | Fields are queryable and mergeable one by one; unknown keys are never lost. |
| D4 | **One server-wide change log** (`rev`) for all data. The DAV `sync-token` and the app sync cursor are the same number. | One ordering mechanism, no clock-based ordering. |
| D5 | **Own clients sync everything through `/api/sync`**, including calendar and contacts. `/dav/` exists only for third-party clients. | One offline protocol with batching, outbox and merging instead of a CalDAV client per device. |
| D6 | **Every client is offline-first** with a local SQLite database and an outbox. | Requirement G2. |
| D7 | **IDs are generated on the client** (ULID for items, UUID for DAV `UID`s). Every mutation carries an idempotency key. | Offline creation, safe retries. |
| D8 | **Conflicts never overwrite silently.** Field-level merge, 3-way text merge, otherwise a conflict copy. | Goal G6. |
| D9 | **Journal stays in CalDAV as VJOURNAL**, with a Markdown body in `DESCRIPTION`. The CLI edits it like an item. | Matches the requirement and stays interoperable (jtx Board); the Markdown makes it pleasant to edit. |
| D10 | **Pure-Go SQLite** (`modernc.org/sqlite`) on server and clients. | No CGO for the core; one database engine everywhere; simple cross-compiling. |
| D11 | **One shared web frontend** for Wails desktop and Wails Android (iOS dropped, decision 0020). | Write the UI once; platform differences behind build tags and CSS. |

## 3. Architecture

```text
+---------------- Your devices (offline-first) -----------------+   +-- Third-party DAV apps --+
|  CLI `life`        Desktop (Wails)      Android (Wails)       |   | DAVx5 (Android),         |
|  SQLite + outbox   SQLite + outbox      SQLite + outbox       |   | Thunderbird              |
|  shared core/ (Go): model, merge, sync, iCal, search          |   +------------+-------------+
+------------------------------+-------------------------------+                |
                               | HTTPS, device token                            | HTTPS, app passwords
                               v                                                v
+--------------------------- lifed (Go server, the only hub) -------------------------------+
|   /api/v1/sync  (pull, push, compare-and-swap on rev)       /dav/  CalDAV + CardDAV       |
|                               |                                     |                     |
|                               v                                     v                     |
|   SQLite = single source of truth: collections, items, dav_objects (raw iCal/vCard),      |
|   changes (global rev), blobs                                                             |
+---------------------------------------------+---------------------------------------------+
                                              | replicate, export
                                              v
                 Backups: Litestream (continuous), nightly snapshot, git export
```

Your own clients never speak CalDAV: they sync everything through `/api/v1/sync`, and `/dav/` serves only third-party apps. Both paths write to the same database and the same change log, so one revision number orders every change.

## 4. Tech stack and repository layout

One Go module in a monorepo, three binaries (`life`, `lifed`, desktop app) plus the mobile builds. Library choices below are starting points to validate in the first spike, not commitments.

### Stack

| Concern | Choice | Notes |
| --- | --- | --- |
| Language | Go (latest stable) | One language for server, CLI and app back ends |
| Database | SQLite via `modernc.org/sqlite` | Server and clients; WAL mode; FTS5 for search |
| Migrations | Embedded SQL files + own small runner in `core/store` | Same runner on server and clients; version in `PRAGMA user_version`, role in `PRAGMA application_id` (decision 0001) |
| DAV server | Own handler in `server/dav` | go-webdav was checked and rejected: it re-encodes objects and lacks sync-collection and PROPPATCH (decision 0021) |
| iCalendar / vCard | `emersion/go-ical`, `emersion/go-vcard` | Parsing only, never to re-serialise (D2). Recurrence: `teambition/rrule-go`, wrapped in `core/ical` |
| HTTP | `net/http` + `chi` (or stdlib mux) | JSON API, DAV mounted under `/dav/` |
| CLI | `spf13/cobra` | Optional TUI later with `charmbracelet/bubbletea` |
| Markdown | `yuin/goldmark` (Go), rendered to HTML in `core/render` for every client | Frontmatter with `gopkg.in/yaml.v3`; code highlighting with `goldmark-highlighting` (chroma, CSS classes); sanitising with `microcosm-cc/bluemonday` |
| Config files | `pelletier/go-toml/v2` | `config.toml` (client) and `lifed.toml` (server), decision 0005 |
| Text merge | diff3 implementation (e.g. port of `diff3` / `sergi/go-diff` based) | Used for item bodies |
| IDs | `oklog/ulid/v2`, `google/uuid` |  |
| QR codes | `rsc.io/qr` (make), `makiuchi-d/gozxing` (read) | Pairing links (decision 0071); pure Go, so the same on Android |
| Desktop / mobile | Wails v3 | Shared frontend in `app/wails/frontend` |
| Frontend | TypeScript + Svelte 5, CodeMirror 6; Vite, Vitest | Decision 0028 |
| Build and release | `Taskfile` (as Wails uses), `goreleaser` for CLI/server; desktop and Android apps on native GitHub Actions runners | One GitHub release per version with every part, install scripts and `SHA256SUMS`; `lifed` also as deb/rpm and an image on ghcr.io (decision 0050); versions follow the roadmap, the release text is the version's section of `CHANGELOG.md` (decision 0069), and `scripts/release/release.sh` checks and tags each one (decision 0140) |

### Repository layout

```
life/
├─ core/                 # shared library, no UI, no HTTP server
│  ├─ model/             # Item, DavObject, Collection, types & schemas
│  ├─ store/             # SQLite access, migrations (client + server)
│  ├─ doc/               # frontmatter render/parse, validation
│  ├─ items/             # item service used by CLI and app (decision 0011)
│  ├─ editflow/          # edit buffers, editor launch, recover (decision 0011)
│  ├─ ical/              # iCalendar/vCard parsing, zones, recurrence expansion, query filters, index extraction
│  ├─ merge/             # field merge, diff3, iCal property merge
│  ├─ sync/              # client sync engine: outbox, pull/push, resync, lock, keyring
│  ├─ syncapi/           # wire types of /api/v1, shared by server and client (decision 0013)
│  ├─ search/            # FTS queries
│  ├─ render/            # Markdown → sanitised HTML for the apps (section 12)
│  ├─ attachfiles/       # removes attachment files nothing needs any more (decision 0144)
│  ├─ blobs/             # content-addressed attachment files, client and server (decision 0032)
│  ├─ exportfmt/         # export/import of the archive format
│  ├─ config/            # client paths and config.toml
│  ├─ collections/       # default collections, create/update/delete rules (decision 0033)
│  ├─ mcp/               # MCP tools in toolsets per domain, served by `life mcp` (decision 0044)
│  ├─ secrets/           # finds and hides credentials in text (decision 0144)
│  └─ client/            # opens a client: config, database, services, sync session (decision 0029)
├─ server/               # lifed: API, DAV, auth, change log
│  ├─ api/               # /api/v1/*
│  ├─ auth/              # device tokens, pairing codes, auth rate limiter
│  ├─ dav/               # CalDAV/CardDAV handler over store (decision 0021)
│  ├─ config/            # lifed.toml + LIFED_* environment
│  └─ importers/radicale/ # `lifed import radicale` (decision 0023)
├─ cmd/
│  ├─ life/              # CLI
│  └─ lifed/             # server binary
├─ internal/buildinfo/   # version string for both binaries
├─ internal/synctest/    # server + clients in one process: sync scenario and simulation tests
├─ spikes/mobile/        # M2 mobile spike: Go half, and app/ (Wails, own module) (decision 0019)
├─ app/services/         # the app's Go services, plain Go without Wails (decision 0029)
├─ app/wails/            # Wails v3 program (desktop + mobile), own Go module
│  └─ frontend/          # shared frontend: Svelte 5 + TypeScript (decision 0028)
├─ migrations/{server,client}/ # + embed.go (package migrations), imported by core/store
├─ testdata/             # .ics/.vcf corpora, export fixtures
├─ .forgejo/workflows/   # CI (Forgejo Actions)
└─ docs/
```

Rule: `core/` never imports `server/`, `cmd/` or `app/`. Everything a client does offline lives in `core/`.

## 5. Domain model

There are two families of objects: **items** (Markdown documents owned by Life Suite) and **DAV objects** (raw iCalendar/vCard owned by the DAV standards). Both live in **collections** and share the same change log.

### Common item fields

Every item has these fields, rendered first in frontmatter, in this order.

| Field | Type | Editable | Notes |
| --- | --- | --- | --- |
| `id` | ULID | no | Generated on the client |
| `type` | enum | no (use `life <type> convert`) | memo, note, project, idea, article, page, news, work, gallery, bookmark, feed (decisions 0112, 0129–0132) |
| `title` | string | yes | Optional for memos (derived from first line) |
| `collection` | string | yes | Notebook slug; default `inbox` (created on first use). An unknown notebook is a validation error (decision 0012) |
| `tags` | string\[\] | yes | Lowercase, `/` for hierarchy (`dev/go`) |
| `links` | ID\[\] | yes | Explicit links; `[[id]]` in the body are links too |
| `pinned` | bool | yes |  |
| `archived` | bool | yes | Hidden from default lists |
| `created` | timestamp | no | UTC, `2006-01-02T15:04:05.000Z` (decision 0002) |
| `updated` | timestamp | no | Set on every local change |
| `rev` | int | no | Server revision of the base version; `0` = never synced |

Any other frontmatter key is kept in `extra` and written back unchanged. `board: true` on a note makes it a whiteboard (decision 0089); `board_text` holds the words written on it, which search reads (decision 0108). `lang: fr` names the language the desktop app checks the item's spelling in (decision 0094).

### Type-specific fields (`meta`)

| Type | Fields | Purpose |
| --- | --- | --- |
| memo | `due` (date, optional) | Quick capture; short; usually no title |
| note | `source` (URL, optional); `category` (levels joined by ` / `, e.g. `Software / Go`; optional; decision 0041) | Long-lived reference material |
| idea | `status`: seed · growing · ready · done · dropped; `promoted_to` (project ID) | Ideas with a lifecycle; `life idea promote` creates a project |
| project | `status`: planned · active · paused · done · cancelled; `start`, `due` (dates); `area` (string); `category` (as a note's, decision 0080); `sources`, `websites` (lists of http(s) URLs: source code and sites, decision 0065) | Groups notes and ideas; no tasks (decision 0077) |
| article | The website fields (below); `url` (the canonical address when the piece first appeared elsewhere), `author`, `category` (as a note's, decision 0080) | Your own writing for the website (decision 0127); body holds the text. Before schema 2 an article was a saved page with `read_status`, `rating` and `site`: those keys are dropped when an old article is read |
| news | The website fields; `url` (http(s), optional: where to read more) | A short announcement on the website (decision 0130) |
| work | The website fields; `project` (a project's ID, checked when it changes; the work links to it), `role`, `client` (at most 200 bytes, no control characters), `start`, `end` (dates, end not before start), `url` (http(s): the work online), `sources` (http(s) URLs, at most 20), `category` (as a note's) | A piece of the website's portfolio, which may show a project (decision 0131); `life project make-work` makes one from a project |
| gallery | The website fields | Photos on the website (decision 0132). The body is the photo list: one line `![caption](attachment:<id>)` per photo, in order, with any text between; it merges as any body. An image attached to a gallery always gets its line at the end of the list |
| page | The website fields; `section` (a section name; empty = the site's home), `path` (empty = the section's own page; else up to 4 levels of `[a-z0-9][a-z0-9_-]*` joined with `/`), `menu`: true · false, `weight` (−10000 to 10000) | A page of the website you write in Life: home, about, a CV (decision 0129) |
| bookmark | `url` (absolute, any scheme: http(s), `file:`, a `javascript:` bookmarklet; at most 64 KiB); `site` (http(s)); `category` (as a note's: the browser folder, e.g. `Toolbar / Dev`); `read_status`: empty · unread · reading · read (unread = on the read-later list); `added_via` (how it came in: `app`, `share`, `browser`, `cli`, `mcp`, `feed`, `import:<browser>` or `import:file`; at most 40 characters of `[a-z0-9:_-]`, decision 0119) | A web link; body holds your notes. `life bookmark add` refuses a URL another bookmark has (decision 0112) and saves in the notebook `bookmarks` unless told otherwise (decision 0114) |
| feed | `url` (the feed, http(s)); `kind`: rss · atom · json · youtube (empty until known); `site` (http(s)); `category` (as a note's); `refresh` (minutes between reads, 15–10080; empty = the server's default); `open`: reader · original (the view its entries open in; empty = reader); `muted`: true · false (left out of the unread views and counts); `hide` (up to 50 rules of up to 200 characters: a new entry whose title contains one, case ignored, arrives read) (decision 0118) | A feed the server reads; body holds your notes. Its entries are not items (decision 0112) |

**Website types** (`model.WebTypes`: article, page, news, work, gallery; decision 0127) share `status`: draft · published (empty reads as draft), `published` (the publish date), `summary` (at most 1000 characters; newlines allowed, no other control characters) and `cover` (an attachment ID of the item). One is on the website when its status is published and its date is today or earlier; a published item with a later date is *scheduled*, which is derived, never stored. They are not marked with `publish: true`. The own types (memo, note, idea, project, whiteboard) are, and personal types (tasks, events, journal, contacts, bookmarks, feeds) never go on the site.

Schemas live in code (`core/model`) with a version number (`model.SchemaVersion`, 2 since v0.11) so a client can validate and migrate frontmatter. A schema-1 item still decodes: an article's old keys are dropped and an empty status reads as draft, in memory; stored rows are not rewritten until the item is next saved. Keys a type no longer has are never kept as extra keys: `set` refuses them, the Markdown import renames them `imported_<key>`, convert keeps them as `<oldtype>_<key>`.

### DAV objects

| Kind | Component | Collection type | Notes |
| --- | --- | --- | --- |
| Event | VEVENT | calendar | Recurrence, overrides (`RECURRENCE-ID`), alarms |
| Task | VTODO | calendar (task list) | `STATUS`, `DUE`, `PRIORITY`, `PERCENT-COMPLETE`, `RELATED-TO` for subtasks |
| Journal | VJOURNAL | calendar (journal) | `DTSTART` = entry date; `DESCRIPTION` = Markdown body; `X-LIFE-MOOD` = mood (`rough`, `meh`, `okay`, `good`, `great`) and `CATEGORIES` = tags (decision 0101) |
| Contact | VCARD (3.0/4.0) | address book | Store as received; write 4.0 for new contacts unless the collection is 3.0; `TEL`/`EMAIL` types and preference (`TYPE`, `PREF`, an Apple `X-ABLabel`) are read, `URL` = websites, the category `starred` stars a contact (decision 0102) |

A calendar collection declares its supported components (`VEVENT`, `VTODO`, `VJOURNAL`), as Radicale does today.

### Relations between the two families

- **Project ↔ tasks:** none. Tasks are plain CalDAV: a `project:<project-id>` category left by an older version is an ordinary category, and a project's old `task_list` is read but not shown (decision 0077).
- **Item ↔ event, task, contact:** an item's `links` may hold DAV references written `dav:calendars/<slug>/<uid>` or `dav:addressbooks/<slug>/<uid>` (the kind is needed because slugs are unique per kind, decision 0004).
- **Journal ↔ items:** `[[id]]` links in a journal's Markdown are indexed like item links.

## 6. Database schema

Server and clients use the same core tables. Only the server owns the `changes` log, and only clients have an outbox and base snapshots. All timestamps are stored as UTC RFC 3339 strings in one fixed-width format, `2006-01-02T15:04:05.000Z`, so text order equals time order (decision 0002); JSON columns hold arrays or objects.

Migrations live in `migrations/server/` and `migrations/client/`. Each set is self-contained, so the shared tables appear in both; a test checks the copies are identical (decision 0001).

### Shared tables (server and client)

```sql
CREATE TABLE collections (
  id            TEXT PRIMARY KEY,          -- ULID
  kind          TEXT NOT NULL CHECK (kind IN ('calendar','addressbook','notebook')),
  slug          TEXT NOT NULL,             -- URL segment under /dav/<kind>s/me/
  display_name  TEXT NOT NULL,
  description   TEXT,
  color         TEXT,                      -- #RRGGBB or #RRGGBBAA (decision 0022)
  components    TEXT,                      -- JSON: ["VEVENT","VTODO","VJOURNAL"] for calendars
  props         TEXT NOT NULL DEFAULT '{}',-- other DAV properties, kept verbatim
  created       TEXT NOT NULL,
  updated       TEXT NOT NULL,
  rev           INTEGER NOT NULL DEFAULT 0,
  deleted       INTEGER NOT NULL DEFAULT 0,
  UNIQUE (kind, slug)                      -- unique per kind (decision 0004)
);

CREATE TABLE items (
  id            TEXT PRIMARY KEY,          -- ULID
  collection_id TEXT NOT NULL REFERENCES collections(id),
  type          TEXT NOT NULL CHECK (type IN ('memo','note','project','idea','article','bookmark','feed','page','news','work','gallery')), -- bookmark, feed: migration 0007 (decision 0112); page, news, work, gallery: client 0011, server 0009 (decision 0127)
  title         TEXT NOT NULL DEFAULT '',
  tags          TEXT NOT NULL DEFAULT '[]',
  links         TEXT NOT NULL DEFAULT '[]',
  pinned        INTEGER NOT NULL DEFAULT 0,
  archived      INTEGER NOT NULL DEFAULT 0,
  meta          TEXT NOT NULL DEFAULT '{}', -- type-specific fields
  extra         TEXT NOT NULL DEFAULT '{}', -- unknown frontmatter keys
  body          TEXT NOT NULL DEFAULT '',   -- Markdown, no frontmatter
  schema_ver    INTEGER NOT NULL DEFAULT 1,
  created       TEXT NOT NULL,
  updated       TEXT NOT NULL,
  rev           INTEGER NOT NULL DEFAULT 0,
  deleted       INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX items_type ON items(type, archived, updated);

CREATE TABLE dav_objects (
  id            TEXT PRIMARY KEY,          -- internal ULID
  collection_id TEXT NOT NULL REFERENCES collections(id),
  href          TEXT NOT NULL,             -- resource name, e.g. <uid>.ics
  uid           TEXT NOT NULL,
  component     TEXT NOT NULL,             -- VEVENT | VTODO | VJOURNAL | VCARD
  raw           TEXT NOT NULL,             -- source of truth (D2)
  etag          TEXT NOT NULL,             -- sha256 of raw, quoted
  -- index columns, re-extracted from raw on every write
  summary       TEXT,                      -- SUMMARY or FN
  dtstart_utc   TEXT, dtend_utc TEXT, all_day INTEGER,
  has_rrule     INTEGER NOT NULL DEFAULT 0,
  rrule_until_utc TEXT,                    -- end of last instance; NULL = infinite or > 50,000 (decision 0022)
  due_utc       TEXT, status TEXT, priority INTEGER, completed_utc TEXT,
  categories    TEXT NOT NULL DEFAULT '[]',
  emails        TEXT, phones TEXT,         -- contacts, JSON arrays
  created       TEXT NOT NULL,
  updated       TEXT NOT NULL,
  rev           INTEGER NOT NULL DEFAULT 0,
  deleted       INTEGER NOT NULL DEFAULT 0,
  UNIQUE (collection_id, href),
  UNIQUE (collection_id, uid)
);
CREATE INDEX dav_time ON dav_objects(collection_id, dtstart_utc, dtend_utc);

CREATE TABLE attachments (
  id TEXT PRIMARY KEY, owner_id TEXT NOT NULL, filename TEXT NOT NULL,
  mime TEXT NOT NULL, size INTEGER NOT NULL, sha256 TEXT NOT NULL,
  created TEXT NOT NULL, rev INTEGER NOT NULL DEFAULT 0, deleted INTEGER NOT NULL DEFAULT 0
);  -- bytes live on disk, content-addressed: blobs/ab/cd/<sha256>

CREATE TABLE links (                       -- derived, rebuilt on write
  src_id TEXT NOT NULL, dst_ref TEXT NOT NULL, kind TEXT NOT NULL, -- 'explicit' | 'wikilink' ('project' until migration 0006, decision 0077)
  PRIMARY KEY (src_id, dst_ref, kind)
);
CREATE INDEX links_dst ON links(dst_ref);            -- backlinks (migration 0002)
CREATE INDEX items_collection ON items(collection_id); -- migration 0002

CREATE VIRTUAL TABLE search_fts USING fts5(
  ref UNINDEXED, kind UNINDEXED, title, body, tags, tokenize = 'unicode61 remove_diacritics 2'
);

-- Feed entries (server migration 0008, client migration 0009; decision 0116): synced
-- as the entity "entry". The server writes them from the feeds it reads; devices
-- change only read and starred. Clients keep no entry tombstones.
CREATE TABLE feed_entries (
  id TEXT PRIMARY KEY, feed_id TEXT NOT NULL, key TEXT NOT NULL,  -- key: the feed's own ID for it
  url TEXT NOT NULL DEFAULT '', title TEXT NOT NULL DEFAULT '', author TEXT NOT NULL DEFAULT '',
  published TEXT NOT NULL, updated TEXT NOT NULL,                  -- published: the feed's date, else first read
  summary TEXT NOT NULL DEFAULT '', content TEXT NOT NULL DEFAULT '', image TEXT NOT NULL DEFAULT '',
  enclosure TEXT NOT NULL DEFAULT '',                              -- JSON {url, type, length}, or ''
  read INTEGER NOT NULL DEFAULT 0, starred INTEGER NOT NULL DEFAULT 0,
  created TEXT NOT NULL, rev INTEGER NOT NULL DEFAULT 0, deleted INTEGER NOT NULL DEFAULT 0,
  UNIQUE (feed_id, key)
);
CREATE INDEX feed_entries_feed ON feed_entries(feed_id, deleted, published);
CREATE INDEX feed_entries_unread ON feed_entries(deleted, read, published);
CREATE INDEX feed_entries_rev ON feed_entries(rev);
```

### Server-only tables

```sql
CREATE TABLE changes (
  rev        INTEGER PRIMARY KEY AUTOINCREMENT, -- the global revision (D4)
  entity     TEXT NOT NULL,                     -- 'collection' | 'item' | 'dav' | 'attachment' | 'entry'
  entity_id  TEXT NOT NULL,
  collection_id TEXT,
  op         TEXT NOT NULL CHECK (op IN ('put','delete')),
  device_id  TEXT,                              -- NULL = third-party DAV client
  op_id      TEXT,                              -- idempotency key from the client
  at         TEXT NOT NULL
);
CREATE INDEX changes_coll ON changes(collection_id, rev);

CREATE TABLE applied_ops (op_id TEXT PRIMARY KEY, device_id TEXT NOT NULL, result TEXT NOT NULL, at TEXT NOT NULL);

CREATE TABLE devices (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, token_hash TEXT NOT NULL,
  scope TEXT NOT NULL,                 -- 'app' | 'dav'
  created TEXT NOT NULL, last_seen TEXT, last_cursor INTEGER, revoked INTEGER NOT NULL DEFAULT 0,
  admin INTEGER NOT NULL DEFAULT 0     -- may use /api/v1/admin (decision 0070)
);

CREATE TABLE conflicts (
  id TEXT PRIMARY KEY, entity TEXT NOT NULL, entity_id TEXT NOT NULL,
  losing_version TEXT NOT NULL,        -- full JSON or raw text of the version that lost
  device_id TEXT, created TEXT NOT NULL, resolved INTEGER NOT NULL DEFAULT 0, rev INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE server_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
-- keys: epoch (ULID, set on creation and regenerated after a restore; decision 0003),
--       purge_horizon (newest purged tombstone rev; decision 0013)

CREATE TABLE feed_state (               -- how each feed was last read (migration 0008, decision 0116)
  feed_id TEXT PRIMARY KEY, url TEXT NOT NULL,          -- url: the address the validators belong to
  etag TEXT NOT NULL DEFAULT '', last_modified TEXT NOT NULL DEFAULT '',
  last_fetch TEXT NOT NULL DEFAULT '', last_ok TEXT NOT NULL DEFAULT '', next_fetch TEXT NOT NULL DEFAULT '',
  last_error TEXT NOT NULL DEFAULT '', errors INTEGER NOT NULL DEFAULT 0, gone INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE pairing_codes (            -- one-time codes from `lifed pair` (decision 0017)
  code_hash TEXT PRIMARY KEY, created TEXT NOT NULL, expires TEXT NOT NULL,
  admin INTEGER NOT NULL DEFAULT 0     -- the device it pairs is an admin (decision 0070)
);
```

The `conflicts` table is also created on clients (migration 0003), with the same definition, so it is a shared table: the client that merges records the losing values there (decision 0014).

**Writing rule (server):** every data mutation runs in one transaction: insert into `changes`, take the new `rev`, write the object with that `rev`, update FTS and links. SQLite's single writer makes `rev` strictly ordered.

On clients the same rule applies with the `outbox` in place of `changes`: every local data mutation writes its outbox row in the same transaction, and `rev` stays at the base revision until the server confirms it.

**Tombstones:** deletes set `deleted = 1` and keep the row. Purge after 180 days (configurable). A client whose cursor is older than the oldest retained tombstone must do a full resync.

### Client-only tables

```sql
CREATE TABLE outbox (
  seq        INTEGER PRIMARY KEY AUTOINCREMENT,
  op_id      TEXT NOT NULL UNIQUE,     -- ULID, idempotency key
  entity     TEXT NOT NULL, entity_id TEXT NOT NULL,
  op         TEXT NOT NULL,            -- 'put' | 'delete'
  base_rev   INTEGER NOT NULL,         -- rev this change was made on top of
  payload    TEXT NOT NULL,            -- full object JSON; for DAV objects with raw, href and collection (decision 0025)
  created    TEXT NOT NULL, attempts INTEGER NOT NULL DEFAULT 0, last_error TEXT,
  rejected   INTEGER NOT NULL DEFAULT 0 -- rejected as invalid; not resent until the object changes, `life sync retry` or the server's version changes (migration 0003, decision 0121)
);

CREATE TABLE bases (                   -- last server version seen, for 3-way merge
  entity TEXT NOT NULL, entity_id TEXT NOT NULL, rev INTEGER NOT NULL,
  snapshot TEXT NOT NULL, PRIMARY KEY (entity, entity_id)
);

CREATE TABLE sync_state (key TEXT PRIMARY KEY, value TEXT NOT NULL);
-- keys: server_url, device_id, device_name, cursor, server_epoch, schema_version, last_sync_at,
--       last_error, last_error_at, dav_synced ("1" once a snapshot brought DAV objects; decision 0025),
--       server_version (the server's version when rejected changes last waited; decision 0121)
-- schema_version is the item schema (model.SchemaVersion), not the DB schema (PRAGMA user_version)

CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);  -- migration 0005, decision 0033
-- keys: default.notebook, default.event, default.task, default.journal, default.contact
--       (a collection ID: this device's default collections; local, never synced, no outbox row);
--       categories.empty.<type> (JSON list of empty note/project/article categories; decision 0081)

-- Browser sync (migration 0008, decision 0115): each browser profile with the Life
-- extension, and the pairs of its bookmarks with bookmark items, with what both
-- sides had when they last agreed (the base of the three-way merge).
CREATE TABLE browser_targets (
  id TEXT PRIMARY KEY,                 -- the extension's install ID, one per browser profile
  browser TEXT NOT NULL DEFAULT '', label TEXT NOT NULL DEFAULT '',
  roots TEXT NOT NULL DEFAULT '[]',    -- its root folders: toolbar, menu, other, mobile
  created TEXT NOT NULL, last_sync TEXT NOT NULL DEFAULT '', last_error TEXT NOT NULL DEFAULT '',
  stats TEXT NOT NULL DEFAULT '{}',    -- what the last sync did
  paused INTEGER NOT NULL DEFAULT 0, held TEXT NOT NULL DEFAULT '', allow_once INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE browser_pairs (
  target TEXT NOT NULL REFERENCES browser_targets(id) ON DELETE CASCADE,
  node TEXT NOT NULL, item TEXT NOT NULL,
  l_title TEXT NOT NULL, l_url TEXT NOT NULL, l_category TEXT NOT NULL,
  b_title TEXT NOT NULL, b_url TEXT NOT NULL, b_category TEXT NOT NULL,
  PRIMARY KEY (target, node), UNIQUE (target, item)
);

-- Bookmark state (migration 0010, decision 0119): what this device knows of each
-- bookmarked address, keyed by items.URLKey. A cache: not synced, no outbox rows.
CREATE TABLE bookmark_state (
  url_key TEXT PRIMARY KEY,
  status TEXT NOT NULL DEFAULT '',     -- ok, moved, gone, error, restricted, skipped; '' = never checked
  code INTEGER NOT NULL DEFAULT 0, final_url TEXT NOT NULL DEFAULT '', error TEXT NOT NULL DEFAULT '',
  fails INTEGER NOT NULL DEFAULT 0,    -- failed checks in a row; broken from 2
  description TEXT NOT NULL DEFAULT '', image TEXT NOT NULL DEFAULT '',  -- the page's, from the last check
  checked TEXT NOT NULL DEFAULT '', opened TEXT NOT NULL DEFAULT ''      -- last check; last opened from Life
);
CREATE INDEX bookmark_state_checked ON bookmark_state(checked);
```

The outbox holds the **whole object** after each change (several changes to one object collapse into the latest), not a list of operations. That keeps push simple and merging deterministic.

## 7. CalDAV/CardDAV server

`lifed` must be a drop-in replacement for Radicale for DAVx⁵ and Thunderbird (decision 0024; iOS is not a target, decision 0020). Other standard clients (macOS, jtx Board) are expected to work but are not tested. It implements RFC 4791 (CalDAV), RFC 6352 (CardDAV) and RFC 6578 (sync-collection) on top of the database, with its own handler in `server/dav` (decision 0021). What it leaves out (`expand`, partial `calendar-data`, `THISANDFUTURE`, VALARM time ranges) is listed in decision 0022.

### URL layout

| Path | Purpose |
| --- | --- |
| `/.well-known/caldav`, `/.well-known/carddav` | 301 redirect to `/dav/` |
| `/dav/principals/me/` | The single principal |
| `/dav/calendars/me/` | Calendar home set |
| `/dav/calendars/me/<slug>/<href>.ics` | Calendar object resource |
| `/dav/addressbooks/me/` | Address book home set |
| `/dav/addressbooks/me/<slug>/<href>.vcf` | Contact resource |

### Methods and reports

| Method / report | Required behaviour |
| --- | --- |
| `OPTIONS` | `DAV: 1, 3, extended-mkcol, calendar-access, addressbook` |
| `PROPFIND` (Depth 0/1; infinity is answered as 1) | Principal, home sets, collections, resources |
| `PROPPATCH` | `displayname`, calendar color (Apple namespace), description; unknown props stored in `collections.props` |
| `MKCALENDAR`, extended `MKCOL` | Create calendars and address books |
| `GET` / `PUT` / `DELETE` / `MOVE` | Honour `If-Match` and `If-None-Match`; return `ETag`; `MOVE` within one collection or between collections of the same kind |
| `REPORT calendar-query` | Component, property and `time-range` filters, with recurrence expansion |
| `REPORT calendar-multiget`, `addressbook-multiget` | Batch fetch by href |
| `REPORT addressbook-query` | Text match on FN, EMAIL, TEL |
| `REPORT sync-collection` | Changes since a `sync-token`, including deletions (404 entries) |

### Properties

At minimum: `resourcetype`, `displayname`, `current-user-principal`, `current-user-privilege-set` (all privileges), `calendar-home-set`, `addressbook-home-set`, `supported-calendar-component-set`, `supported-report-set`, `getetag`, `getcontenttype`, `sync-token`, and `CS:getctag` (CalendarServer namespace, still used by some clients).

- `sync-token` = `https://life.local/sync/<epoch>/<rev>`, where `rev` is the collection's latest change. An unknown or purged token returns `403` with `DAV:valid-sync-token`, forcing a full resync.
- `getctag` = the same `rev` as a string.
- Dead properties set with `PROPPATCH` are kept in `collections.props` as `{namespace}name` → XML fragment (decision 0022).

### Write rules

1. Parse the body; reject invalid iCalendar/vCard with `400` (or `403` + CalDAV precondition `valid-calendar-data`).
2. A calendar resource must hold exactly one `UID` (with its overrides). A `UID` already used by another href in the collection returns `403` `no-uid-conflict`.
3. The component must be allowed by the collection's `components`, except for an object the collection already holds with the same component: a calendar that stopped taking a component keeps its objects of that kind editable (decision 0033).
4. Store the body **byte for byte** in `raw`. Never re-serialise it. Extract the index columns separately.
5. `etag` = quoted SHA-256 of `raw`. Write the `changes` row in the same transaction (`device_id` NULL).

### Time-range queries and recurrence

This is the riskiest server component. Approach for v1:

1. Coarse SQL filter on index columns, which are conservative bounds (floating times widened by 14 hours; decision 0022): `(dtstart_utc IS NULL OR dtstart_utc <= :end) AND (dtend_utc IS NULL OR dtend_utc >= :start OR (has_rrule = 1 AND (rrule_until_utc IS NULL OR rrule_until_utc >= :start)))`.
2. Exact check in Go: expand `RRULE`/`RDATE`/`EXDATE`, apply `RECURRENCE-ID` overrides, resolve `VTIMEZONE` or IANA `TZID`, then test overlap following RFC 4791 §9.9 (including the VTODO rules).
3. If profiling shows a need, add a materialized `occurrences` table for a rolling window (for example two years back, five forward).

The same expansion code in `core/ical` powers offline agenda views on every client.

### Authentication

HTTP Basic over TLS with **per-device app passwords** (`devices.scope = 'dav'`). Each phone or client gets its own password, which can be revoked on its own. `lifed devices add-dav <name>` creates one and prints it once; the Basic user name is ignored (decision 0022).

### Compatibility matrix (must pass before Radicale is switched off)

| Client | Events | Tasks | Journal | Contacts |
| --- | --- | --- | --- | --- |
| DAVx⁵ + Android calendar, contacts, Tasks.org | required | required (Tasks.org) | server-side only (curl, automated tests) | required |
| Thunderbird | required | required | n/a | required |
| `life` CLI (via `/api/sync`) | required | required | required | required |

## 8. Sync protocol

The server is a simple compare-and-swap store; **all merging happens on the client** in `core/merge`. A push succeeds only when its `base_rev` equals the object's current `rev`. Otherwise the client pulls, merges and pushes again.

### General rules

- JSON over HTTPS, gzip allowed. Base path `/api/v1`. Header `Life-Protocol: 1`; the server answers `426 Upgrade Required` to a version it no longer supports.
- Auth: `Authorization: Bearer <device token>` (`devices.scope = 'app'`).
- `epoch`: a random ID generated when the server database is created or restored from backup. If the epoch a client knows differs from the server's, the client does a full resync (and keeps its outbox).
- Every push operation carries an `op_id` (ULID). Replaying a known `op_id` returns the stored result without applying it again. Only `applied` results are stored; the others wrote nothing and are evaluated again (decision 0013).
- Errors: `401` unknown or revoked token, `429` after repeated authentication failures, `426` unsupported protocol, `410` cursor older than the tombstone retention, `413` more than 200 ops. Bodies are `{"error": "…"}`.

### Endpoints

| Method & path | Purpose |
| --- | --- |
| `POST /api/v1/devices/pair` | Exchange a one-time pairing code (shown by `lifed`) for a device token |
| `GET /api/v1/sync/pull?since=<rev>&limit=500` | Changes after a cursor |
| `POST /api/v1/sync/push` | Up to 200 operations per request |
| `GET /api/v1/sync/snapshot` | Full state as NDJSON stream, for first sync and resync: one change per line (collections first, then items, attachments, then DAV objects; tombstones included; then the live feed entries, decision 0116), then a trailer `{"epoch", "cursor"}` (decision 0013) |
| `PUT /api/v1/blobs/<sha256>` / `GET` / `HEAD` | Attachment files, content-addressed and idempotent: `PUT` answers `204` (also when the file exists, which refreshes its age), `400` when the digest differs, `413` over the size limit; `GET` answers `404` for an unknown file (decision 0032) |
| `GET /api/v1/health` | Version, epoch, protocol range |
| `GET /api/v1/feeds` | Every feed item with how the server last read it (last attempt, last success, next read, last error, failures in a row, gone) and its entry counts; `enabled` says whether the server reads feeds (decision 0116) |
| `POST /api/v1/feeds/refresh` `{"feed_id"}` | Make a feed (or every feed, without `feed_id`) due now and wake the reader; `404` for an unknown feed |
| `GET /api/v1/devices/self` | This device: name, admin or not (decision 0070) |
| `POST /api/v1/admin/pair-codes` | A one-time pairing code (`{"admin": true}`: for an admin device), for the QR code an admin device shows (decision 0071) |
| `GET /api/v1/admin/devices`, `POST …/{id}/revoke`, `PUT …/{id}/admin` | Admin devices only (`403` for the others): list devices, revoke another device, give or take the admin right; not for the device asking (`409`) (decision 0070) |
| `GET /api/v1/admin/backups`, `POST` (back up now), `PUT …/settings` (`422` for a bad one), `GET …/{name}/download` (a tar) | Admin devices only: the server's backups, their settings and the last restore (decisions 0072, 0073) |
| `POST /api/v1/admin/backups/{name}/restore` `{"confirm": "<name>"}` | Admin devices only: restore a backup while the server runs; answers `202` and goes on in the background (`409` while one runs); the server answers `503` with `Retry-After` only while it swaps the database (decision 0073) |

### Pull

```json
GET /api/v1/sync/pull?since=1840&limit=500

{
  "epoch": "01JD7Q…",
  "changes": [
    { "rev": 1841, "entity": "item", "id": "01JD8K…", "op": "put",
      "object": { "type": "idea", "title": "…", "meta": {}, "body": "…", "rev": 1841, "...": "..." } },
    { "rev": 1842, "entity": "dav", "id": "01JD8M…", "op": "put",
      "object": { "collection_id": "…", "href": "….ics", "uid": "…", "raw": "BEGIN:VCALENDAR…", "etag": "…" } },
    { "rev": 1843, "entity": "item", "id": "01JD5A…", "op": "delete" }
  ],
  "cursor": 1843,
  "has_more": false
}
```

Only the latest state of each object is returned (if an object changed five times since the cursor, it appears once, at its latest `rev`). A cursor older than the tombstone retention returns `410 Gone`, meaning a snapshot resync is needed. Each change also carries the `op_id` of the push that produced it, so a client recognises its own push whose answer was lost (decision 0013).

### Push

```json
POST /api/v1/sync/push
{ "ops": [
  { "op_id": "01JD9A…", "entity": "item", "id": "01JD8K…", "op": "put",
    "base_rev": 1841, "object": { "...": "full item" } }
]}

{ "results": [
  { "op_id": "01JD9A…", "status": "applied", "rev": 1850 }
]}
```

| Status | Meaning | Client action |
| --- | --- | --- |
| `applied` | Written; new `rev` returned | Drop outbox entry; update base snapshot |
| `stale` | `base_rev` ≠ current `rev`; current object returned | Merge (section 9), rewrite outbox entry with the new `base_rev`, push again |
| `gone` | Object was deleted on the server | Apply the delete-vs-edit rule (section 9) |
| `rejected` | Validation failed (bad schema, unknown collection); `code` says why | Keep entry, mark error, surface to the user (`life sync status`); some codes are repaired by pulling first (decision 0015). While rejected rows wait, the client reads `GET /api/v1/health` before pushing: when the server's version differs from the one it last saw (sync state `server_version`), it clears the rejected marks once, so an updated server gets them again (decision 0121) |

New objects are pushed with `base_rev: 0`. A `base_rev: 0` put on an ID that already exists is `stale`. A put whose `base_rev` is a tombstone's rev revives the object; any other op on a deleted or purged object is `gone` (decision 0013).

Feed entries (entity `entry`, decision 0116) are made, changed and removed by the server alone. A device pushes a `put` whose object is the state only, `{"id", "feed_id", "read", "starred"}`, on top of the entry's rev; a `delete` is rejected (`invalid`), and an entry the server does not have is `gone`. Older clients skip the entity.

Reject codes: `invalid`, `collection` (notebook, calendar or address book missing or deleted), `not_empty` (deleting a collection that has items or DAV objects on the server), `slug_taken`, `uid_taken` (another live object of the calendar or address book has the UID or href), `component` (the calendar does not take this component), `entity` (not stored by this server version), `blob` (an attachment whose file the server does not have, or of another size: upload it, then push again; decision 0032). DAV objects pushed by clients follow the write rules of section 7 (decision 0025).

### Sync cycle (client)

0. If outbox entries were sent before without an answer, push them first (after checking the epoch): their replay settles them (decision 0013).
1. `pull` until `has_more = false`, then apply all pages in one transaction. For each incoming change: if the outbox has no entry for that object, apply it and store it as the new base. If it does, merge now and rewrite the outbox entry. On the first sync, after `410`, with `--full` or when the epoch changed, a snapshot replaces the pull (decision 0016).
2. `push` the outbox in `seq` order (collections before their contents, one op per object per request), in batches. The file of an attachment is uploaded before its row (`HEAD`, then `PUT` when missing); a row whose file is not on this device waits (decision 0032).
3. For `stale` results, merge and push again. Stop after a few rounds and report the remaining items as needing attention.
4. Save the cursor only after the changes it covers are committed locally (same transaction).

Only one process syncs a database at a time: an OS file lock on `<database>.lock` (decision 0018).

### When clients sync

| Client | Trigger |
| --- | --- |
| CLI | After every command that wrote something, with a 2-second deadline and silent on failure (config `sync.auto`, decision 0018), and on `life sync` |
| Desktop | On start, after local changes (debounced 3 s), every 5 minutes |
| Mobile | On launch and resume, after local changes (debounced 3 s; at once when the app is off the screen), every 5 minutes while on the screen, after a network change that follows a failed sync, and every 15 minutes in a WorkManager job (decision 0034) |
| Server push hint (later) | Optional SSE `GET /api/v1/sync/events` that sends "new rev available" |

Sync failures never block local work: the outbox simply grows until the next success.

## 9. Conflict resolution

A merge takes three versions: **base** (last server version the client saw), **local** (outbox) and **remote** (current server version). Each data type merges at the finest level it can; when two sides changed the same thing differently, the remote wins and the local version is saved as a conflict, never dropped.

| Data | Merge unit | Same unit changed on both sides |
| --- | --- | --- |
| Item scalar fields (`title`, `collection`, `pinned`, `archived`, `meta.*`, `extra.*`) | Each field | Remote wins; local value recorded in a conflict |
| Item set fields (`tags`, `links`) | Set merge: base + additions − removals from both sides | Never conflicts |
| Item `body` | diff3 line merge | Overlapping hunks: keep a **conflict copy** (see below) |
| DAV object (events, tasks, journal) | Each property of each component, matched by `UID` + `RECURRENCE-ID`; `VALARM`s by `UID` or content | Remote wins for that property; whole local `raw` saved in `conflicts` |
| Contact (vCard) | Each property; multi-value properties (`EMAIL`, `TEL`, `ADR`) merged as sets | Remote wins for that property; local `raw` saved |
| Collection properties | Each property | Remote wins; local value recorded in a conflict |
| Feed entry (`read`, `starred`; decision 0116) | Each flag, against the base; the rest of the entry is always the server's | Cannot differ (a flag changed on both sides changed the same way). Without a base, `read` on either side stays read and `starred` is the server's |

### Body conflict copy

When diff3 cannot merge an item body:

1. The item keeps the **remote** body, so all devices converge.
2. A new item is created: same type and fields, title `<title> (conflict <device> <date>)`, tag `conflict`, a link to the original, and the local body.
3. `life conflicts` lists open conflicts; the GUI shows a banner. Resolving means editing one version and deleting the copy.

Conflict markers (`<<<<<<<`) are never written into a body: they would sync to every device and break rendering.

### Delete versus edit

| Situation | Result |
| --- | --- |
| Local edit, remote delete | Edit wins: the object is recreated with the local content (new `rev`), and the user is notified. |
| Local delete, remote edit | Edit wins: the delete is dropped and the remote version kept; user notified. |
| Both deleted | No-op. |

Rationale: losing an edit is worse than seeing an item come back.

Notebooks: new or edited items in a notebook count as an edit of it, so a notebook deleted on one device while another adds items to it is kept. A notebook created offline on two devices with the same slug (the default `inbox`) merges into the one the server has first (decision 0015).

### Third-party DAV clients

They use `If-Match`. A stale ETag gets `412 Precondition Failed` and the client resolves it itself, as with any CalDAV server. The server never merges on their behalf.

### Rules that keep merging correct

- Merge functions are pure, deterministic and symmetric where possible; they live in `core/merge` and have table-driven and fuzz tests.
- Never compare wall clocks across devices to choose a winner. Only the server's `rev` orders changes.
- iCalendar merge works on the parsed tree but re-serialises **only changed properties**; untouched lines are copied from the remote `raw` verbatim. The matching rules (repeated properties as sets, attendees by address, metadata that never conflicts) are in decision 0025.

## 10. Document format, editing and export

One text format, **Life Markdown**, is used for the Vim buffer, `show` output and the export archive: YAML frontmatter between `---` lines, then the Markdown body. Rendering and parsing are deterministic, so the same object always produces the same bytes.

### Item example

```markdown
---
id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1C
type: idea
title: Self-hosted read-later
collection: inbox
tags: [reading, selfhost]
links: [01JD7P3A0B1C2D3E4F5G6H7J8K]
pinned: false
archived: false
status: growing            # type-specific fields follow the common ones
promoted_to: null
mood: curious              # unknown key -> kept in `extra`
created: 2026-11-23T19:20:00+01:00
updated: 2026-11-23T19:41:12+01:00
rev: 1841
---
Body in **Markdown**, linking to [[01JD7P3A0B1C2D3E4F5G6H7J8K]].
```

### Rendering rules

- Key order: common fields, then type fields (schema order), then `extra` keys sorted alphabetically, then `created`, `updated`, `rev`.
- Times rendered in the local time zone with offset and milliseconds (`2026-11-23T19:20:00.000+01:00`); stored in UTC. The export archive renders them in UTC (decision 0007).
- Empty optional type fields are rendered as `null` so the user sees they exist.
- Lists use flow style (`[a, b]`) when the line fits in 80 characters, block style otherwise (decision 0012).
- The body is stored without a trailing newline; the renderer ends the document with exactly one. Line endings are normalised to LF on parse.

### DAV objects in the editor

Events, tasks, journal entries and contacts can also be edited as Life Markdown. Frontmatter maps to a fixed set of properties; the body maps to `DESCRIPTION` (or `NOTE` for contacts). On save, **only the mapped properties are changed** in the raw object; everything else is kept as is.

| Kind | Frontmatter fields |
| --- | --- |
| Event | `summary`, `start`, `end`, `all_day`, `location`, `rrule` (text), `categories`, `status`, `task` (the UID of the task it blocks time for, decision 0103) |
| Task | `summary`, `due`, `start`, `status`, `priority`, `percent`, `categories`, `parent` (UID) |
| Journal | `summary`, `date`, `mood` (`X-LIFE-MOOD`, decision 0101), `categories` |
| Contact | `name` (FN), `given`, `family`, `org`, `title`, `emails`, `phones`, `urls` (decision 0102), `addresses`, `birthday`, `categories` |

Recurring event overrides and alarms are not editable in the buffer in v1; `life event edit` warns when they exist.

```markdown
---
id: 01JD8K2Q7XG4M9T3V5W8Y0ZB1D
kind: event
calendar: personal
uid: 5f1c2a90-3c11-4f7e-9d0a-2b9c1e4b7a10
summary: Dentist
start: 2026-12-01 14:00 Europe/Brussels
end: 2026-12-01 15:00 Europe/Brussels
all_day: false
location: null
rrule: null
categories: []
status: confirmed
task: null
updated: 2026-11-23T19:41:12.000+01:00
rev: 1842
---
Bring the referral letter.
```

- `id`, `kind`, `uid`, `updated` and `rev` are read-only; an unknown key is an error.
- Times are wall-clock time plus the IANA zone of the `TZID` (`UTC`, nothing for floating, a date alone for all-day). A time typed without a zone keeps the field's zone, else the local one. An all-day `end` is the inclusive last day. Moving `start` alone moves `end` with it.
- A `VTIMEZONE` the object has is reused; a missing one is generated from Go's tz database. Saving sets `DTSTAMP`/`LAST-MODIFIED` and bumps `SEQUENCE` when times, rule or status change. See decision 0026.

### Edit flow (`life <type> edit <ref>`)

1. Resolve `<ref>` (ID, ID prefix or fuzzy title) to one object.
2. Render to `$XDG_STATE_HOME/life/edits/<id>.md` (kept until the edit finishes, so crashes are recoverable). Record the rendered hash and `rev`.
3. Run `$VISUAL`, else `$EDITOR`, else `vi`, and wait.
4. Unchanged hash: delete the file and exit with "no changes".
5. Parse and validate. On error, put the error at the top as a `# life: …` comment block and reopen the editor. If the user saves an empty file, abort.
6. Read-only fields that were changed (`id`, `type`, `created`, `updated`, `rev`; for DAV objects `id`, `uid`, `updated`, `rev`) are restored, with a warning. A changed DAV `kind` is a validation error.
7. If the object changed during the edit (a sync ran, or another command saved it), do a 3-way merge with the rendered version as base (for DAV objects: `merge.Dav` on the raw text as rendered, the edit applied to it, and the current text). Fields changed on both sides keep the current value and are recorded as conflicts; an unmergeable body becomes a conflict copy. An object deleted during the edit is restored with the edit (decision 0018).
8. Write to the local database in one transaction, add to the outbox, delete the edit file, trigger sync.

`life recover` lists leftover edit files and offers to resume, apply or discard each one. Each buffer records the process that has it open; `life recover` leaves alone a buffer whose process still runs (decision 0031).

The desktop app's own editor uses the same buffers and steps 5–8: it shows the rendered document, submits the edited text, and shows a validation error next to the text instead of reopening an editor (decision 0031).

`life <type> new` follows the same flow, starting from a template with every field present. Templates can be overridden in `~/.config/life/templates/<type>.md`.

### Export archive

```
life-export-2026-11-23/
├─ manifest.json                    # format version, export time, server epoch, cursor, counts
├─ items/<type>/<yyyy>/<id>--<slug>.md
├─ notebooks/<slug>/collection.json  # display name, description, color (decision 0009)
├─ calendars/<slug>/collection.json  # display name, color, components, props
├─ calendars/<slug>/<href>.ics       # raw, byte for byte
├─ addressbooks/<slug>/collection.json
├─ addressbooks/<slug>/<href>.vcf
├─ attachments/attachments.json     # live attachment rows (decision 0032)
├─ attachments/<sha256>              # each file once, named by its digest
└─ conflicts/                        # open conflicts, if any
```

- `life export <dir>` writes a full export. `--git` commits the result in that directory, giving a readable history.
- Export is **one-way**. The folder is not watched or synced.
- `life import <dir>` is explicit. Objects are matched by `id`; an object that exists with different content is reported and skipped, never silently overwritten (exit code 1). `--dry-run` prints the plan. Import into an empty database restores everything (decision 0009).
- `life import --markdown <dir> [--notebook n] [--dry-run]` imports a folder of plain Markdown files as notes (`core/mdimport`, decision 0041): frontmatter gives title, category, tags, source and times (invalid YAML is read leniently), other keys become extra keys; the folders give the category and win over the frontmatter (a differing frontmatter value is kept as `frontmatter_category`); linked files become attachments, the others are listed as left out, and a linked file that may hold credentials is reported (decision 0144); links between the files become wikilinks. Each note records its path in the extra key `imported_from`, so a file is imported once. The desktop app does the same from Settings → Import.
- `--type memo|note|project|idea|article` (default `note`; the app's "Import as") imports the files as that item type (decision 0084): frontmatter keys named as a field of the type fill it (a project's `status`, `start`, `due`, `area`; an article's `url`, `author`, `status`, `published`, `summary` (an old file's `read_status`, `rating` and `site` become `imported_read_status` and so on); an idea's `status`; a memo's `due`), and a value the field refuses stays an extra key; the folder category goes to the category of notes, projects and articles and to one tag on memos and ideas (`Home / Garden` → `home/garden`); `source` is an extra key except on notes; a memo's title becomes the first line of its body.
- `manifest.json` has `"format": 2` (format 2 added attachments) and lists in `missing_files` the files the export could not include. Importers support all earlier formats. Import checks each attachment file's size and digest; a row whose file is missing or wrong is skipped and reported.
- Round-trip guarantee (tested in CI): database → export → import into an empty database → export again gives identical files, apart from `exported_at` in `manifest.json`.

### Website (Hugo)

Website items that are published (section 5) and own items marked with the extra key `publish: true` (`life <type> publish <ref>`) can become a static website built by Hugo (`core/site`, decisions 0042, 0127). Like an export, the site is a one-way projection. Bookmarks and feeds are not published: they get no section and cannot be marked (decision 0112).

- A site is a folder: `site.toml` lists sections (`[[section]]` with `name`, `title`, `types`, `notebooks`, `include_archived`); `hugo.toml`, `themes/` and your own pages are Hugo's. A section at `/<name>/` takes the marked items of its types and notebooks (an empty list takes all); an item goes to the first section it matches; marked items no section takes are reported, not published. A new site's section of a type is named for it in the plural (`notes`), news `news`, work `work` and galleries `galleries`. A section's `types` take item types and `whiteboard` (a note with `board: true`; `note` takes whiteboards too unless an earlier section took them). A new site has one section per type, whiteboards before notes; a section with nothing published is left out.
- `life site build <dir>` writes one page bundle per item (`content/<section>/<slug>/index.md` plus the attachments its body uses), then runs `hugo` into `public/`. Wikilinks to published items become relative links; other wikilinks become their label. Attachment links point at the copies; Life shortcodes stay the app's shortcodes (`image`, `audio`, `video`, `pdf`, `sheet`, `text`, `model`, `file`), which the build writes into the site's `layouts/` with the partial they share; a sheet's table is read at build time into JSON next to it; other shortcode syntax is escaped.
- A page's frontmatter holds the item's title, dates, tags, category and type fields; of its extra keys only `description` (the page's description), `cover` (`params.cover`) and `announce` (`true`: `params.announce`) go on the site. A website item's page has its publish date as `date`, its summary as `description`, its cover attachment (copied into the bundle) as `params.cover` and an article's `url` as `params.canonical`; a work's `project` is `params.project` (`title`, `url`) when that project is published and left out otherwise; a gallery's runs of photo lines become the `life-gallery` shortcode (a grid of thumbnails Hugo resizes, a lightbox) with one `life-photo` each, and a whiteboard's picture the `life-board` shortcode (pan, zoom, full screen); a gallery's first photo and a whiteboard's picture are `params.cover` when no cover is chosen, and a section that takes only galleries and whiteboards starts with the `life-thumbs` shortcode, its pages as thumbnails (decision 0132); the copies of JPEG, PNG and WebP pictures in a bundle have their GPS data removed (the EXIF GPS IFD emptied in place, an XMP packet naming GPS dropped), the attachments themselves unchanged; `status`, `summary` and `cover` are not written as params. The build day decides what is scheduled; a build lists the scheduled items and the first build on their day publishes them.
- With a site per section and a `home` section, the build writes `sections/home/data/feed.yaml`: every published item of all sections, newest first (`title`, `url`, `date`, `updated`, `section`, `summary`, `image`, `tags`, `announce`), for the home site's feed (decision 0139).
- `.life-site/generated.json` records what the build wrote: the next build removes pages no longer published and never overwrites a file it did not write.
- `life site theme <dir> <source>` installs a theme from a git URL, a `.zip`/`.tar.gz` (path or URL) or a folder. `life site serve <dir>` runs `hugo server` locally.
- A page section (`kind = "page"`) takes no items: its `_index.md` is written once and is the user's; it is always built. Each build generates a Hugo config with the menu (`params.navigation` and `menus.main`) from the sections it builds, leaving out a section with `menu = false` (still built), and with layout domains `params.mainURL`, the `home` section's address (decision 0133); it is read before the user's Hugo config, which can replace it. A page item's `layout` and `type` extra keys (as a page file names its theme template) are written to its frontmatter. The site's name, slogan and license are the user's Hugo config's `title`, `params.description` and `params.license` (decision 0051); `life site init` writes them there, and a build moves them there once from an older `site.toml`.
- A page item (decision 0129) goes where its `section` and `path` say, not where its type matches: the section's own page (`_index.md`; no section = the site's home, or the `home` section's with a site per section) or `<path>/index.md` under it. The oldest page keeps a place two want; a page with an unknown section or a lost place is reported with the items no section takes; an item slug a page's first level takes gets the ID suffix. A page in the menu writes Hugo's `menu: {main: {name, weight}}` in its frontmatter. A page item never replaces a section page the user wrote or changed: the build stops (`ErrPageFile`). `life site import-pages <dir> [--dry-run] [--notebook n]` (and Settings → Website) makes a published page item of each page file the user wrote: frontmatter `title`, `description`, `date`, `draft`, `weight`, `menu`, `tags` fill its fields, other keys become extra keys, the bundle's files become attachments with the body's links to them rewritten, and the file is removed once the item is saved. Links between pages are relative from each page's folder.
- `layout = "domains"` makes every section a Hugo site of its own (`sections/<name>/`, built into `public/<name>/`, previewed on its own port): its `config.yaml` (`baseURL`, `params.content: <name>`) is merged over the shared Hugo config (the folder's, `config.yaml` for a new site). `life site layout <dir> single|domains` switches an existing site between the layouts, moving pages and files and never overwriting (decision 0053). Links between items of different sections use the target section's `baseURL`. The page section `home` is the main domain's site: always present and first (decision 0052).
- `life site github <dir> [<owner>/<repo>]` makes the site folder a Git repository of its own and writes a GitHub Actions workflow, a Dockerfile, a `compose.yaml` and a systemd timer; `life site push <dir>` builds, commits and pushes. Each build records its Hugo sites in `.life-site/sites.json`, from which the workflow builds, without Life, one image per site: `public/`, or each `public/<section>/`. The server pulls them (decision 0143).

## 11. CLI specification (`life`)

The CLI uses one grammar, `life <noun> <verb> [args] [flags]`, and works entirely against the local database. Sync happens around commands, never inside them.

### Item commands

The same verbs apply to `memo`, `note`, `project`, `idea`, `article`, `bookmark` and `feed`; `publish` and `unpublish` not to bookmarks and feeds (decision 0112). For a website type `publish <ref> [--on <day>]` sets the status to published (on a later day: scheduled) and `unpublish` makes it a draft, keeping its date; `--status draft|scheduled|published` filters its lists (decision 0127).

| Command | Behaviour |
| --- | --- |
| `life <type> new [title] [--tag t] [--collection c] [--no-edit]` | Create; opens the editor unless `--no-edit` or text is piped on stdin |
| `life <type> list [--tag] [--status] [--archived\|--all] [--sort updated\|updated-asc\|created\|created-asc\|title\|title-desc] [--pinned-first] [--limit n] [--collection c]` | Table output. `--archived` lists only archived items, `--all` both (decision 0012). `--pinned-first` lists pinned items first (decision 0061). Notes also take `--category c`, which includes its lower levels (decision 0041). Bookmarks take `--view unsorted\|later\|week\|duplicates\|broken\|archived` (decision 0119; broken as checked on this device; an unknown view is exit code 2) |
| `life note\|project\|article\|bookmark\|feed categories` | Categories of that type with counts (decisions 0041, 0080) |
| `life note\|project\|article\|bookmark\|feed categories tree` | The categories as a tree, each with the items in it and below it; empty categories marked (decision 0081) |
| `life note\|project\|article\|bookmark\|feed categories add <category>` | Make an empty category: kept in this device's `settings` table (key `categories.empty.<type>`), not synced, until an item has it |
| `life note\|project\|article\|bookmark\|feed categories mv <category> <new>` | Rename or move a category with its lower levels (`Home` to `House` makes `Home / Garden` `House / Garden`); merges into an existing one; refuses a target inside itself. Rewrites each item's `category` with its outbox row, all in one transaction |
| `life note\|project\|article\|bookmark\|feed categories rm <category> [--to c \| --none]` | Remove a category: its items go to the category above (default), to `--to`, or to none, and its lower levels move up with them. No item is deleted |
| `life <type> show <ref> [--raw\|--render]` | Life Markdown to stdout; `--raw` = body only; `--render` = formatted for the terminal |
| `life <type> edit <ref>` | Editor flow (section 10) |
| `life <type> set <ref> key=value…` | Change fields without opening the editor (`status=active`, `tags+=go`, `sources+=https://…`; `+=`/`-=` on tags, links and list fields) |
| `life <type> rm <ref> [--yes]` | Soft delete |
| `life <type> archive <ref>` / `unarchive` |  |
| `life <type> convert <ref> <new-type>` | Change type; fields not valid for the new type move to `extra` (as `<oldtype>_<field>` when the new type has a field of that name), so converting back restores them (decision 0012) |
| `life memo "text"` | Shortcut: capture a memo in one line |
| `life idea promote <ref>` | Create a project from an idea and link both |
| `life bookmark\|feed add <url> [--title t] [--tag t]… [--collection c] [--later]` | Create one with `url`; the title defaults to the URL. They refuse a URL another item of their type has, archived ones included (exit code 5; `items.URLKey`: http and https, `www.`, a trailing slash, tracking parameters and spaces do not count, decisions 0112, 0113). Bookmarks go to the notebook `bookmarks`, feeds to `feeds`, unless `--collection` (decisions 0114, 0116). `--later` (bookmarks) saves it with `read_status: unread`. `life article add` is gone since v0.11 and says to use `life bookmark add --later` (decision 0127) |
| `life feed add <url> [--no-fetch]` | A feed is found first (`feeds.Discover`) and its url, kind, site and title set from it; no feed on a page that was read is exit code 5, an unreachable site a warning (added as given) (decision 0116) |
| `life feed discover <url>` | The feeds of a page or site: the address itself if it is a feed; YouTube channel and playlist addresses mapped to `/feeds/videos.xml`; the page's `<link rel="alternate">` feeds (comment feeds last; YouTube's markup for the channel ID when it has none); else `/feed`, `/rss`, `/feed.xml`, `/rss.xml`, `/atom.xml`, `/index.xml`, `/feed.json`. Each is read to check it |
| `life feed import <file.opml> [--notebook n] [--dry-run]`, `life feed export [file] [--archived]` | OPML in and out: folders ↔ categories, one item per URL key, notebook `feeds` |
| `life feed status`, `life feed refresh [ref]` | The server's state of each feed (`GET /api/v1/feeds`); a read now (`POST /api/v1/feeds/refresh`) (decision 0116) |
| `life feed play <entry> [--keep-unread] [--print]` | The entry's video or audio attachment, else its YouTube video, in the player of `[player]` (mpv through yt-dlp), started detached and marked read; `--print` prints the command line. Not a video, or the player off: exit code 5 (decision 0120) |
| `life feed entries [feed]... [--all\|--starred] [--category c] [-n 50]`, `life feed read <entry> [--keep-unread]`, `life feed mark read\|unread\|star\|unstar <entry>...`, `life feed mark read --all [--feed f]... [--category c] [--older-than 7d]` | The synced entries, newest first (unread by default); one as text (`render.FeedText`), marked read; their state. Entry refs are 4+ characters from the start or end of the ID (`store.EntryByRef`); tables show the last 10, as one read's IDs share their start (decision 0117). Without a feed named, `entries` and `mark --all` leave muted feeds out (decision 0118) |
| `life bookmark browsers` | Browser profiles with bookmarks (`core/bookmarks`: Firefox, Chrome, Chromium, Brave, Edge, Vivaldi; Linux packages, Flatpak, Snap and Windows), the default browser and each browser's default profile marked, with bookmark counts (decision 0113) |
| `life bookmark import [browser\|file] [--profile p] [--notebook n] [--dry-run]` | Import from a browser profile (default: the system's default browser, its default profile) or a file (Netscape HTML, `places.sqlite`, Chromium `Bookmarks`), read-only and from a copy. Folders become categories under the roots `Toolbar`, `Menu`, `Other`, `Mobile`; Firefox tags become tags; a URL any bookmark has (by `URLKey`) is skipped, and one the source has twice comes in once. One transaction; new bookmarks go to the notebook `bookmarks` (made when missing); `created` and the ID's time are the date the browser added it |
| `life bookmark export [file] [--archived]` | Write bookmarks as Netscape HTML: `Toolbar` and `Other` as the marked folders, `Menu` at the top level, tags in `TAGS`, the body as `<DD>` |
| `life bookmark check [ref]... [--all] [--category c]` | Check whether links still work (decision 0119): the bookmarks named, those of a category (with its lower levels), or with neither the addresses due (never checked, or last checked 30 days ago, a failed one after a day); `--all` every address. One GET per address following redirects, one site at a time; progress on stderr, then `checked N: …` and the broken and moved links (JSON with `--json`). Results go to this device's `bookmark_state`, as the app's background checks do; exit code 1 when no site answered (offline, nothing stored) |
| `life bookmark merge <keep> <ref>...` | Merge copies of one address into `keep` (decision 0119): tags and links joined, notes appended after `---`, the furthest read status, category and `added_via` when `keep` has none; the others deleted; one transaction. A bookmark with another address is exit code 5 |
| `life bookmark sync install\|uninstall [browser]...` | Register (or remove) `life` as the native messaging host `org.lifesuite.bookmarks` with the browsers named or found (Firefox, Chrome, Chromium, Brave, Edge, Vivaldi; Linux and Windows: manifest files, and registry keys on Windows), and write the extension to `browser-extension/` in the data folder (decision 0115) |
| `life bookmark sync status\|pause\|resume\|allow\|forget` | The browsers and the synced browser profiles; refuse or take a profile's syncs, let a held-back sync go ahead once, forget a profile and its pairs |
| `life bookmark sync extension <dir\|file.zip>` | Write the extension, unpacked (Chromium) or zipped (Firefox) |
| (host) | A browser starts `life <chrome-extension://…/>` or `life <manifest> bookmarks@lifesuite.org`: `life` runs as the host, `browsersync.Session` on stdin and stdout (decision 0115) |
| `life <type> attach <ref> <file>… [--insert]` | Attach files (50 MB each); prints a Markdown reference per file, or with `--insert` adds them to the end of the body (decision 0032) |
| `life <type> attachments <ref>` | The item's attachments: ID, name, size, type, and whether the file is on this device |

`<ref>` accepts a full ID, a unique ID prefix (4+ characters) or a title query. Several matches open a fuzzy picker (built-in, or `fzf` when installed); without a terminal, the command fails with exit code 4.

### Calendar, tasks, journal, contacts

| Command | Behaviour |
| --- | --- |
| `life cal agenda [--from] [--to] [--days 7] [--calendar c]` | Expanded occurrences, offline |
| `life reminders [--from] [--days 1]` | The reminders to come (`core/remind`): event and task alarms, tasks and memos due, the morning's count of what is past due, per `[notify]`; sends nothing (decision 0091) |
| `life cal add "Dentist" --start "2026-12-01 14:00" [--end\|--duration 1h] [--rrule "FREQ=WEEKLY"]` | Natural forms like `tomorrow 9:00` accepted |
| `life cal show\|edit\|rm <ref>` |  |
| `life cal\|task\|journal\|contact mv <ref>… --to <slug>` | Move to another collection of the kind; raw text kept, all or none (decision 0078) |
| `life task add "Call bank" [--due fri] [--priority 1-9] [--category c]… [--list l]` |  |
| `life task list [--today\|--overdue\|--all] [--category c] [--list l]…` / `done <ref>` / `edit` / `rm` |  |
| `life journal today` | Open (or create) today's entry in the editor |
| `life journal new [--date] \| list \| show \| edit \| rm` |  |
| `life contact list\|find <query>\|show\|new\|edit\|rm` | `find` searches name, email, phone, company (names and companies without accents) |
| `life collections list\|new\|rename\|rm` | Calendars, address books, notebooks; `list` shows what each holds and what it is the default for. `rename` changes the slug, which is part of the DAV URL |
| `life collections default [<slug>] [--for event\|task\|journal\|contact\|notebook] [--clear]` | Show or set this device's default collections (stored in the database, decision 0033). A calendar needs `--for` |
| `life attachment get <id> [-o path\|-] [--force]` | Save an attached file (downloading it first when it is not on this device) |
| `life attachment open <id>` / `rm <id> [--yes]` | Open in the default program; delete (references in bodies then show it as missing) |

### Cross-cutting commands

| Command | Behaviour |
| --- | --- |
| `life search <query> [--type] [--tag] [--limit]` | FTS across items, journal, events, tasks, contacts |
| `life links <ref>` | Outgoing links and backlinks |
| `life tags` | Tag list with counts |
| `life sync [--full]` | Run a sync now; `--full` = snapshot resync |
| `life sync status` | Cursor, last sync, last error, outbox size, rejected ops, open conflicts |
| `life sync retry` | Clear the rejected mark of outbox rows so the next sync sends them again (after a server update; decision 0041). The engine does it by itself when the server's version changes, and the app's Conflicts screen has Send again (`SyncService.RetryRejected`, decision 0121) |
| `life conflicts [list\|show\|resolve <ref>]` | Field conflicts recorded by merges, and conflict copies |
| `life recover [list\|apply\|resume\|discard <id>]` | Leftover edit buffers; without a subcommand, asks per buffer on a terminal |
| `life export <dir> [--git]` / `life import <dir> [--dry-run]` / `life import --markdown <dir> [--type t] [--notebook n] [--dry-run]` | Section 10 |
| `life <type> publish\|unpublish <ref>` / `life site init\|theme\|build\|serve\|layout\|import-pages\|github\|push <dir>` | Website, section 10 (decisions 0042, 0129, 0143) |
| `life login [<server-url> \| <pairing-link>] [--code] [--name] [--print-token]` | Pairing flow (a pairing link carries the code, decision 0071); stores the device token in the OS keyring (or prints it for `LIFE_TOKEN`; decision 0017), then syncs |
| `life logout` | Forget the server and token; local data and outbox stay |
| `life devices [list]\|revoke\|admin\|unadmin <id>` | The server's devices, for an admin device (decision 0070) |
| `life devices pair [--admin] [--qr]` | A pairing code for another device, with its link and QR code (decision 0071) |
| `life server backups [list]\|now\|schedule\|download <name>\|restore <name>` | The server's backups from an admin device; a restore runs while the server does (decision 0073) |
| `life backups [list]\|now [--due]\|schedule` / `life restore <backup> [--yes] [--force]` | This device's own backups (database, `config.toml`, attachment files), daily or on demand, copied to a network share if set; restore refused on a paired device; `<share>:<name>` restores from the share (decisions 0074, 0075) |
| `life shares [list]\|add\|test\|ls\|hide\|show\|rm` | Network shares: SMB, WebDAV, SFTP, local folders; passwords in the OS keyring (decision 0075); hide keeps one out of the apps' Files (decision 0123) |
| `life config get\|path\|edit` | `set` is *later* (decision 0012) |
| `life doctor` | Checks database, server reach, clock skew, editor, attachments of deleted items, items naming deleted attachments |
| `life mcp [--toolsets a,b] [--read-only]` / `life mcp tools` | MCP server on stdio for an AI assistant; lists its tools (decision 0044) |

### Global flags and output

- `--json` on every read command: stable, documented JSON for scripts. `--format table|plain|json`.
- `--no-sync` skips automatic sync for this command; `--offline` is an alias.
- `LIFE_TOKEN` supplies the device token instead of the OS keyring (headless machines).
- `--db <path>` and `LIFE_DB` override the database location (useful for tests).
- Colour follows `NO_COLOR` and TTY detection.

### Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | General error |
| 2 | Usage error |
| 3 | Not found |
| 4 | Ambiguous reference, no TTY to choose |
| 5 | Validation error; also several collections fit a new object and none is the default (the message lists them, decision 0033) |
| 6 | Sync or network error (local change still saved); from `life sync` and `life login`, never from an automatic sync |

### Files and configuration

| Path | Content |
| --- | --- |
| `~/.config/life/config.toml` | Server URL, default collections, editor, sync mode, date format, week start |
| `~/.config/life/templates/` | Item templates |
| `~/.local/share/life/life.db` | Local database |
| `~/.local/share/life/blobs/` | Attachment files, next to the database (`--db` moves both) |
| `~/.local/state/life/edits/` | Edit buffers in progress |
| `~/.local/state/life/open/` | Copies of attachments opened in other programs |
| OS keyring | Device token |

Paths follow XDG on Linux and the platform conventions on macOS and Windows (decision 0005):

| Platform | Config | Data (`life.db`, `blobs/`) | State (`edits/`) |
| --- | --- | --- | --- |
| Linux, BSD | `$XDG_CONFIG_HOME/life` (`~/.config/life`) | `$XDG_DATA_HOME/life` (`~/.local/share/life`) | `$XDG_STATE_HOME/life` (`~/.local/state/life`) |
| macOS | `~/Library/Application Support/life` | same | `…/life/state` |
| Windows | `%APPDATA%\life` | `%LOCALAPPDATA%\life` | `%LOCALAPPDATA%\life\state` |

`XDG_*_HOME`, when set to an absolute path, wins on every platform. The database path is `--db`, else `LIFE_DB`, else the default. The editor is `editor` in `config.toml`, else `$VISUAL`, else `$EDITOR`, else `vi` (`notepad` on Windows).

`config.toml` keys: `server_url` (https only), `editor`, `date_format` (Go layout, default `2006-01-02`), `week_start` (`monday`…`sunday`), `timezone` (IANA name; default: detected, decision 0026), `[sync] auto` (default true), `attachments` (`lazy`, the default: download a file when it is needed; `all`: after each sync), `[defaults] notebook` (default `inbox`), `calendar`, `task_list`, `journal`, `addressbook`: a key set here wins over the device's defaults (`life collections default`, decision 0033). Without either, the only collection that fits is used, and with several the command asks for one. Unknown keys produce a warning, not an error, so an older `life` can read a newer file. `[app] editor` and `[app.run]` are for the desktop app (decision 0039); `[app.calendar] hours` (`06:00-22:00`, default the whole day) is the part of the day the apps' day and week views show (decision 0064). The app's Configuration page changes the keys in the file, one at a time, keeping its comments (decision 0040). `[mcp] toolsets` (empty = all) and `read_only` choose what `life mcp` offers (decision 0044). `[player]` is the local video player of `life feed play` and the desktop app's Feeds screen: `enabled` (default `true`), `command` (default `["mpv"]`, the address last), and for mpv `quality` (`best`, `2160` … `360`, `audio`), `ytdl_format`, `ytdl_path` and `config_dir` (decision 0120). `[notify]` chooses the reminders of this device: `events`, `tasks`, `memos`, `overdue`, `sync` (all `true`), `event_before` (a reminder before events without an alarm, at most `168h`; default none) and `day_time` (when date-only reminders come, default `09:00`) (decision 0091).

### MCP server (`life mcp`)

`life mcp` serves MCP tools on stdin/stdout so an AI assistant can read and change the user's data (decision 0044). It is a client: it works on the local database through the core services, offline, and its changes sync like any other. The tools live in `core/mcp`, grouped in toolsets, one per domain (`notes`, `articles`, `pages`, `news`, `work`, `galleries`, `memos`, `ideas`, `projects`, `bookmarks`, `feeds`, `tasks`, `calendar`, `journal`, `contacts`, `attachments`; decisions 0049, 0112, 0144; the `feeds` toolset also lists, reads and marks entries: `feed_entries_list`, `feed_entry_get`, `feed_entries_mark`, decision 0117); each tool declares whether it reads, writes or may remove data, which becomes its MCP annotations. `[mcp]` in `config.toml` (or `--toolsets`, `--read-only`) chooses the toolsets and can leave out every tool that writes. Events, tasks, journal entries and contacts are read and written with the editor's fields (section 10), through `davdoc`, so only the properties that changed are rewritten. Updates carry the `updated` value the model read and are refused when the item changed since. The `attachments` toolset (decision 0144) lists, reads, searches, creates, changes and deletes attached files; values that look like credentials are hidden behind placeholders (`core/secrets`) unless asked for, and a change may name a placeholder. It has the only delete tool, marked destructive as its update is. An HTTP transport for remote assistants is *later*.

### Shell integration

Completions for bash, zsh and fish (`life completion <shell>`), including dynamic completion of refs and tags from the local database.

## 12. Desktop and mobile apps (Wails v3)

One Wails v3 project (`app/wails`) builds the desktop app (Linux first; macOS and Windows) and the Android app from the same Go services (`app/services`) and the same frontend (`app/wails/frontend`). The Go side only wraps `core`; it adds no business logic.

### Go services exposed to the frontend

| Service | Main methods |
| --- | --- |
| `ItemService` | `List(filter)`, `Get(id)`, `Create(input)` (quick capture), `Set(id, exprs)` (the rules of `life <type> set`), `Convert`, `Promote(id)` (`life idea promote`), `Link(id, target)` and `Unlink(id, ref)` (the `links` field; a DAV object's ID is stored as its `dav:` ref), `Delete(id)`, `Render(id)` and `Preview(text)` (HTML from Markdown), `Backlinks(ref)` (an item ID, a `dav:` ref or a DAV object's ID), `Outgoing(id)`, `Locate(ref)` (the object a wikilink names, to open it), `Complete(text)` (`[[` completion), `Notebooks`, `Tags`, `Categories` (of notes, with counts; `List` filters by `category` too, decision 0041); `Counts(filters)` (the menu's counts: all items, each type, each notebook, open tasks, today, contacts, and each saved filter; `List` also filters by `no_category`, `pinned` and `updated_from`/`updated_before`, decision 0099, and by `text`: every word in the title or the body, decision 0107); the category tree (decision 0081): `CategoryTree(type)`, `AddCategory`, `MoveCategory`, `RemoveCategory`; the selection (decision 0082): `SetMany(ids, exprs)` (`set` expressions on several items, all or none) and `DeleteMany(ids)`; the editor: `Edit(id)`, `New(type)`, `Draft`, `Keep`, `Submit`, `Discard`, `Drafts`, `OpenExternal(id)` (decision 0031); attachments: `Attachments(id)`, `Attach(id, path, insert)`, `AttachData(id, name, base64, insert)` (paste and drop; the phone's file picker, decision 0034), `OpenAttachment`, `SaveAttachment`, `RemoveAttachment` (decision 0032) |
| `CalendarService` | `Calendars`, `Agenda(from, to, calendars)`, `GetEvent`, `SaveEvent`, `DeleteEvent`, `EditEvent`; time blocks (decision 0103): an occurrence and `GetEvent` carry the linked `task` (ID, summary, list, done), `SaveEvent` with `task` (a task ID) links a new or edited event to it |
| `TaskService` | `Lists`, `List(filter)`, `Get`, `Save` (a changed list moves the task), `Move(id, list)` (the board's drag and drop), `Columns`, `SetColumns(ids)` (the board's columns on this device, decision 0043), `Complete`, `Reopen`, `Reschedule(ids, date)` (Today's move to today and snooze: the due date moves, a due time stays unless already past, all or none; decision 0106), `Delete`, `Edit`; subtasks (decision 0100): `Save` with `parent` makes a subtask, `Get` lists its subtasks and parent, `List` with `top_level` leaves subtasks out and counts them on their parent; rows carry tags, notes and subtask progress, `Save` takes `tags` |
| `JournalService` | `ForDate(date)`, `Get`, `List(from, to)`, `Search(text)` (every word in the summary, text or tags), `Save` (mood and tags kept unless given), `Day(date)` ("This day": tasks done, items created or last changed, memos and events of the day, entries of earlier years on that day, the last entry before it), `Delete`, `Edit`, `New(date, journal)` (decision 0101) |
| `ContactService` | `Books`, `List`, `Search` (name, e-mail, phone or company, accents ignored), `Get` (typed and preferred values, websites, tags, the star, the vCard version, the contact's duplicates and the people at the same company), `Save` (typed values), `Star(id, on)`, `VCard(id)` and `SaveVCard(id, file)` (byte for byte), `Move`, `Delete`, `Edit` (decision 0102) |
| `CollectionService` | `List`, `Defaults`, `SetDefault(purpose, id)`, `Create`, `Update(id, input)` (name, description, colour, what a calendar holds; no slug rename), `Delete(id)` (decision 0033). Creating an object with several fitting collections and no default fails with `ChooseCollectionError` (code `choose_collection`, candidates); the frontend asks with a dialog and retries |
| `SearchService` | `Query(text)` (the query syntax of section 13) |
| `SyncService` | `Status()`, `SyncNow(full)`, events `sync:started`, `sync:finished`, `sync:conflict`, `data:changed` |
| `ConflictService` | `List(all)`, `Resolve(id)` |
| `ImportService` | `Preview(dir, notebook)` (the dry run) and `Import(dir, notebook)` of a folder of Markdown notes, with `import:progress` events; desktop only (decision 0041). `UIService.ChooseFolder(title)` opens the folder picker |
| `BookmarkService` | Bookmarks (decision 0114): `Add({url, title, category, notebook, read_later})` (a bare host gets `https://`; no title: the page's own, `bookmarks.PageInfo`, else the URL; a URL saved already, by `items.URLKey`, adds nothing and returns that bookmark with `existing`; no notebook given: `bookmarks`, as for imports, also for `life bookmark add` and MCP), `SameURL(url)` (the Add dialog's "saved already"), `Browsers()` and `Import(source, dryRun)` (decision 0113; desktop only, `Platform.browsers`), `Export(archived)` (the HTML bookmark file, saved with `shell.SaveData`); browser sync (decision 0115, desktop only): `BrowserSync()` (the browsers found and whether `life` is their host, the synced profiles, the `life` program found next to the app or on `PATH`), `SetUpBrowserSync(browsers)` (as `life bookmark sync install`), `SetBrowser(id, pause|resume|allow|forget)`. Site icons: `/favicon/<host>` (`App.FaviconHandler`), fetched once per host (the page's icon links, else `/favicon.ico`, at most 256 KiB), kept 30 days in the state directory's `favicons/` (a miss 7 days), off with `app.favicons`. The library (decision 0119): `Overview()` (view counts, top tags, link-check state), `Library({view, folder, exact, tag, site, status, added, query, notebook, sort, desc, offset, limit})` (a page of rows with what this device knows of each link and whether `/preview/<id>` may have a picture, the total, the folders the rows are in), `Detail(id)` (description, note, links, backlinks, copies of the address), `Triage(id)` (the card: three suggested folders, tags, a filed bookmark of the same site, up to 8 similar unsorted ones), `TriageGroups()` (the unsorted ones by suggested folder), `Opened(ids)`, `Merge(keep, ids)`, `FixURL(id)` (a moved bookmark's URL set to where it leads), `CheckLinks(query)` and `LinkChecks()`; event `bookmarks:checks`. Link checks run in the desktop app's background (`Platform.link_checks`; off with `app.link_checks`): 40 addresses a run, two minutes after start, 30 s apart while some are due. Page pictures: `/preview/<id>` (`App.PreviewHandler`, the page's `og:image`, at most 1 MiB, kept 30 days in the state directory's `previews/`, fetched only with link checks on; a page never checked is checked then, four at a time, and triage checks the next three cards ahead; a miss is a 404 that is not cached) |
| `FeedService` | The Feeds screen (decision 0117): `Feeds()` (every feed with its total and unread entries, `core/feeds.Subscriptions`; all unread; starred), `Entries({feed, category, view, state, query, sort, since, until, before, limit})` (a page, newest or oldest first, with excerpts and the total; `next` pages on; muted feeds left out of the views), `Entry(id)` (the content, else the summary, as `render.FeedHTML`, with the reading time), `MarkEntries(ids, {read?, starred?})`, `MarkAllRead(query)`, `Refresh(id)` (`POST /api/v1/feeds/refresh`; not paired: an error), `Discover(url)` (each feed with posts a month, last post and latest titles), `Add({candidate, category})` (notebook `feeds`; a URL saved already is refused), `ImportOPML(file, dryRun)` (desktop only) and `ExportOPML()`; for Manage feeds (decision 0118) `Health()` (`GET /api/v1/feeds`; says when the server could not be asked), `Stats()` (entries a week over 8 weeks; the oldest unread), `SetFeed(id, {url, category, refresh, open, muted, hide})` (a URL another feed has is refused); `SetLater(id, on)` (a bookmark marked unread), `SaveBookmark(id)`, `SaveNote(id)`; `Play(id)` (the entry's video or audio in the local player of `[player]`, marked read; `FeedsView.player` says whether entries play here and `EntryRow.play` is the address, desktop only, decision 0120) |
| `SiteService` | The website of this device (decision 0042), desktop only: `State` (folder, sections, theme, hugo, warnings, the pages a build writes, the scheduled website items), `SetDir`, `Create(title, baseURL, notebooks)` (none = a section per type), `SaveSections`, `InstallTheme(source)`, `Build`, `SetupGitHub(repo)`, `Push` (build, commit and push to GitHub, decision 0143), `OpenServerFiles`, `Serve(port)` / `Refresh` / `StopServe` (hugo server on 127.0.0.1, event `site:server`), `OpenFolder` |
| `SettingsService` | `Get` (server, device, editor, config file, every `config.toml` key and which ones the file sets, and the platform: what works on this device, decision 0034), `SetConfig(changes)` (writes keys of `config.toml`, changing only their lines, and applies them at once; decision 0040), `About` (version, commit, Go and Wails versions, this device, counts of its data), `Pair(url, code, name)`, `Unpair`, `SetPrefs` (theme, language; the site folder is kept, `SiteService.SetDir` changes it), `SetSystemLanguages` (the web view's languages, for what Go writes while no page runs), `SetSavedFilters(list)` (the menu's saved filters on this device, decision 0099) |

Saving a form changes only the fields it changed: DAV objects through `davdoc` (only touched properties are rewritten, D2), items through the `set` rules. `data:changed` fires after every write, by the app or by another process on the same database.

Bindings are generated by Wails into TypeScript. Every method works offline.

### Screens

| Screen | Desktop | Mobile |
| --- | --- | --- |
| Home / Today | The day at a glance (late tasks, events, to buy, last journal entry; the late tasks open the Tasks screen's Overdue tab with the one due longest ago selected); quick capture of a memo, task, idea or note (Tab switches the type); unsaved edits as banners (Resume, Discard); three columns that fill the window: tasks (Overdue / Today / Upcoming tabs, move to today, snooze, Move all to today, add a task for today), the agenda as a timeline of the day's hours with a now line and tomorrow, the journal (the week's days, today's entry written in place, prompts), shopping lists (together, duplicates merged, or one; decision 0066; the "to buy" chip and a button in the panel's header open the Shopping screen, decision 0124) and pinned items (decision 0106) | Same, single column |
| Whiteboards | A screen of its own, `#/boards/<id>` (decision 0108; older `#/items/board` links redirect): a gallery of whiteboards (notes with `board: true`, left out of Notes; `ItemFilter.Boards`) with each one's picture (`ItemSummary.picture`), date and notebook, + to make one, and a search that also reads the words on the boards (`board_text`); the board beside it: title, notebook and tags edited in place, the save state (autosave 1.5 s after a change, on hide, on leaving, Ctrl+S), ⋯ (Open as a note, Fit, Delete), ⓘ Details (properties, links, attachments), the links count, Export (SVG with the scene, PNG at twice the size, PDF with a page per frame; `shell.SaveData`) and Present (frame by frame over the whole window, arrows and Esc). Excalidraw in the app's style on a dotted grid, clean lines and Nunito by default, properties on the right, Fit in its footer; the board's tools: sticky notes, *Add files* (attached, placed as a preview for pictures, downscaled to 1600 px, or as a card), the board's files, *Card or preview*, *Link to a note…* (`item:<id>` links, also added to `links`); a placed file's link opens it in the viewer over the board. A save stores `board.svg` with the scene, referenced at the top of the body, and the words in `board_text`, in one transaction (`ItemService.NewBoard`, `BoardPicture`, `SaveBoard`; decisions 0089, 0108). Minimap *later* | Same, one pane at a time; Export attaches the file to the board |
| Bookmarks | In the menu between Contacts and Files (decisions 0114, 0119): `#/bookmarks?view=…\|folder=…&exact=1&tag=…&site=…&status=…&added=…&q=…&sort=…&desc=1&open=…`; `#/items/bookmark` without an item leads there. Left: the views (All, Unsorted, Read later, Added this week, Duplicates, Broken links, with counts), the folder tree without the browser roots (the subfolders of `Toolbar`, `Menu` and `Other` at the top with the folders outside them, a faint root beside two of one name; a root itself listed only for bookmarks directly in it; names typed in Move, Rename and New folder go under `Toolbar`, then `Menu`, then `Other`; categories keep the roots), `Mobile` left out of the tree, views, counts, search and triage; ⋯ → View options, per device (`settings` keys `bookmarks.hidden_roots`, `bookmarks.root_folders`): each source (the roots, folders outside them, no folder) with its counts and a switch per root, and roots merged at the top or shown as folders (fold, drop rows on a folder, new folder; right-click: open, rename or move, new folder inside, check links), top tags; ⋯ has View options, Import, Export, Browser sync and Check links, + adds. The library: the folder's path and "n bookmarks in m folders", one search (a pasted URL offers Add this link), chips for subfolders, tag, site, status (archived there) and date added, a sort; three layouts kept per device (table, cards with the page's picture, folders); 200 rows at a time as it scrolls. A row opens in the reader, a column of the screen beside the library while a bookmark is open (desktop; Hide the reader in its bar closes it, Hide the list in the library's header hides the folders; the website live at its top when the site allows frames, else its picture), or on the phone in place (the page's picture and description, URL, read status, note, links; a moved link with Fix URL, a broken one, copies with Merge; Open, Edit, Move, Delete); Ctrl and Shift select, and a bar moves (M), tags (T), keeps to read later (L), opens (O), archives (A) and deletes (Del). J/K, Enter opens, Space shows, X selects, E edits, / searches. `#/bookmarks/triage?mode=one\|batch`: the unsorted ones oldest first with the page, where it came from, three suggested folders (1–3, F), tags, up to 8 similar ones to file with it; File (Enter), Read later (L), Archive (A), Delete (D), Skip (S), Ctrl+Z; batch: groups by suggested folder with File all. The Add dialog, import, export and browser sync are those of decision 0113–0115. Folders drag onto one another, or to the top level; a merge asks first (decision 0137). | One pane at a time (views and folders, library, triage) with a link back; details open in place; triage's actions in a bar at the bottom; no link checks, no import or export. A link shared from another app (`ACTION_SEND`, text) opens Add bookmark with the first `http(s)` URL of the text |
| Feeds | In the menu between Bookmarks and Files, with the unread count of the feeds not muted (decisions 0117, 0118): `#/feeds?feed=…\|category=…\|view=today\|later&show=unread\|all\|starred&sort=oldest&q=…&entry=…`. Columns: the feeds (Today, All unread, Starred, Read later, then the folders with unread counts, empty ones too; fold, drag feeds onto a folder to move them, new folder, rename, remove (its feeds to the folder above or none); a warning on failing feeds; right-click: mark all read, read now, open the site, settings; Manage feeds at the foot), the entries (grouped by day with Mark read; Unread / All / Starred, newest or oldest first, search; star, read later and read on hover; a paywall chip; paged as it scrolls) and the entry (progress bar, n of total, reading time; Reader or Original — the page in a sandboxed frame; star, read later, save as note, bookmark, open; the next entry as a card; `render.FeedHTML`: sanitised, links and images absolute, images lazy without a referrer; a YouTube video as its picture linking to it; an enclosure as a link). Three layouts kept per device: list with reader, cards, reader alone. Opening an entry marks it read; entries read there stay listed until another feed is picked. J/K, M, S, L, V, O, Shift+A. `#/feeds/manage`: cards (healthy, failing, silent 60 days, unread with Mark older than 7 days read) and a sortable table (folder, unread, posts a week, last fetch) whose rows open the feed's settings (fetch interval, open in, hide rules, rename, move, mute, read now, unsubscribe, Find new URL when failing), with bulk actions; Add feed (discover, preview, folder) and OPML import and export (desktop). A feed opened elsewhere (`#/items/feed`, a notebook, search) opens its settings in Manage feeds (decision 0122). Ctrl+B or a button in the entries' header hides the feeds column. In the list and the cards the reader shows only while an entry is open (none when the screen opens); a button in its bar closes it. Folders drag onto one another, or to the top level; a merge asks first (decision 0137). Folders nest by their levels, with unread counts that include those below; every tree of the app is one component (decision 0138). | One pane at a time (feeds, entries, entry, Manage feeds) with a link back; Original opens the browser; no OPML |
| Item list per type | Three panes: list (a filter field over title and text, where `#word` picks the tag; chips for notebook, tag, category (or none) for notes, projects and articles, status for ideas, projects and articles, the period it changed in, archived, pinned only; a Sort menu and "pinned on top", remembered per type on the device, decision 0061; *Save this filter in the menu*, decision 0099; rows grouped by date (this week, this month, each month, each year) with an excerpt and a meta line of category, status and tags, decision 0107), the selected item's view, its details; every item link opens here | List with the same filters and order; tap to open |
| Categories (notes, projects, articles) | A view of the list (the List / Tree switch, decisions 0082, 0109, 0110): the list's header, filter field, chips and order stay; the list's items (all its filters) under their categories, an open category showing its lower categories then its items, *No category* last; counts that include the levels below, no count and greyed when nothing is in it; while the list is filtered empties are left out and a text filter opens what matches; hide empty (per type on the device) folds the empties into "N empty categories · Show", listed by path; one button that collapses all, or expands all when nothing is open; new category; List / Tree as one segmented control; indent guides, the open item a tint with a bar; hover + (new subcategory) and ⋯; a right-click menu with shortcuts: new subcategory N, rename F2, move M, merge into (an existing category: `MoveCategory`), show its items (the list with that category), pin to sidebar (a saved filter, decision 0099), delete Del (`RemoveCategory`: items kept); an item's own menu on its row; drag a category onto another to nest it, onto the empty space for the top level; drag items (the selection) onto a category, an item in one, or *No category* / the empty space to file them there (decision 0135); arrows move and fold (a WAI-ARIA tree), Enter opens an item or folds a category, Home, End; a hint line at the bottom | The tree with its items; a tap folds a category or opens an item; no menu, dragging or hover actions |
| Item view | On top, staying there while the text scrolls under it: a breadcrumb (notebook, a menu that moves the item › category, a menu of the type's categories that takes a new one too), Read / Edit, pin, publish (decision 0042), external editor, ⋯ (promote, archive, delete); the title with a meta line (type, a menu that converts it, updated, created, words, read time) and its tags; the rendered Markdown. The Details column: Properties (a grid of the type's fields; a whiteboard's also type, notebook, category, dates, pinned, archived), Outline (the headings, the one being read marked; while editing, those of the text being typed, decision 0134), Links (links and backlinks in one list, with direction), Attachments (drop files on it) (decision 0107) | Rendered view; the same details in a sheet |
| Item editor | In the item list, in place of the item's text, properties column kept; the body in a Markdown editor (CodeMirror 6), title field above it, frontmatter behind "Metadata"; Markdown, Split or Preview view; optional "open in external editor" (decision 0036); spell checking: Hunspell in WebAssembly in a worker, unknown words underlined in the visible text, suggestions and *Add to your words* on right-click, the item's `lang` or `app.spell.language`, Settings → Editor (decision 0094); Vim keys when `app.vim` (`:w`, `:q`, `:q!`) and word completion with Ctrl+N/Ctrl+P from the text and the dictionary (decision 0095) | Plain Markdown editor with toolbar; Text/Preview; the keyboard checks spelling |
| Calendar | Day / week / month / agenda; a resizable side column with a mini month, the calendars (hidden or shown on the device, event counts), the task due date layer, the next events and the tasks to schedule; the week with day headers (today filled, overdue and due counts, weekends tinted), an all-day lane where events span their days and due tasks show as chips, a now line, drag on the hours to create, an event popover, and tasks dragged onto the week as time blocks (decision 0103); day and week show the hours of `app.calendar.hours` fitted to the window, with the events outside counted at the edges and "Whole day" for the rest (decision 0064); a new event (New, a free slot, a drag) opens its form in a dialog over the calendar, an existing one its page | Day / agenda; month overview; Day as on the desktop |
| Tasks | The header and tabs full width, the content centred on wide screens (the board as wide as its columns, the list 58rem); tabs with counts (Open, Due today, Overdue, Upcoming, No date, Done), filters by text, priority and tag; a board, one column per task list chosen in Settings → Tasks (all by default), or a list (kept on the device); drag a card to another column to move it to that list, a placeholder shows where (decision 0043); cards with priority ring and flag, due date with how late, subtask progress, notes mark; "N done this week" folded under each column; quick add at a column's top; the selected task in a drawer that saves each change: list, title (wrapped over as many lines as it needs), priority, due date with quick picks, repeat (shown), tags, subtasks with progress, notes, linked from; Space completes, Enter opens in full (decision 0100) | One list of the chosen lists' tasks with the same tabs, each naming its list when there are several (decision 0064); swipe to complete; the drawer full screen |
| Shopping | `#/shopping`, reached only from Today (the "to buy" chip, a button in the Shopping panel; not in the menu; decision 0124): one column per shopping list in the order of Settings → Tasks, each with its open items by name, a field to add one and "n bought this week" folded at the foot (untick to bring one back); tick to complete; drag an item to another column to move it to that list (`TaskService.Move`); *New shopping list* in the header; none yet: a hint to Settings → Tasks | Same screen, columns side by side, swiped across; in the Today tab |
| Journal | Search by text, a month with the days that have an entry, stats (entries this year, best streak, days since the last), entries by month; the day's entry written in place and saved as you type (no "write one" step), with ‹ › Today, Write / Read, mood, tags, a formatting bar with `[[` completion and section prompts; "This day" beside it: the day's activity (Insert writes it into the entry), links both ways, on this day in earlier years, the last entry (decision 0101) | The entry first, then the month and the list; This day in a sheet |
| Contacts | The title with the count and New; search by name, e-mail, phone or company; All, Starred and address book chips; letter headers, avatars and an A–Z rail; one line under each name. The contact: avatar, name and star, role and company, address book and tags; Call, Message, E-mail, Directions, Share vCard; a duplicate banner with Compare and Not the same; fields by kind with their type and the primary one, copy on hover; birthday with age and countdown; beside it Linked, Upcoming (the birthday) and Same company (decision 0102; the map preview is *later*); the contact centred on wide screens; New opens the form in a dialog over the contact shown, Edit changes it in place | List + detail; tap to call/email |
| Search | Global, `Ctrl/Cmd+K`: the palette, commands and search (decision 0048); a found item opens in this window or in the quick viewer, as Settings → Appearance says, Shift+Enter the other way (decision 0062); `life-desktop --palette` in a window of its own; on Linux with `app.palette_apps`, the desktop's applications (their `.desktop` files) too, opened detached (decision 0096) | Search tab |
| Menu | Search; Today (with its count), Tasks, Calendar, Journal, Contacts, Bookmarks (decisions 0114, 0119), Feeds (unread entries, decision 0117), Files; then, after a line, Ideas, Memos, Notes, Projects and Whiteboards with counts (no heading, no All since v0.10); a Website group: its overview and the website types (Articles, Pages, News, Work, Galleries; decisions 0128–0132); Saved filters with counts (right-click: rename, move, delete); the sync state, conflicts and settings at the bottom (decision 0099). No notebooks since v0.10: the Notebook chip of the lists and Settings → Collections have them | More sheet |
| Website | `#/website` (decision 0128): a card per website type (drafts, scheduled, published, New), the scheduled items soonest first, the latest drafts; on the desktop the site panel: Build, Preview, Update, Stop, Show files, the pages a build publishes and the published items no section takes. An item's publish button and its Status field set draft or published (a later date: scheduled); its details edit the summary and pick the cover from its pictures. Settings → Website in three tabs: Site (folder, new site, Hugo, theme), Sections (a table of name or path, what it takes and its page count; move up and down, edit in a dialog, remove; the introduction or a page section's files open below the row; each change saves `site.toml` at once), Advanced (the Hugo configs, the layout switch). The config stays a text field; a YAML/TOML editor and drag and drop are *later* | The overview without the site panel; Settings → Website is desktop only |
| Sync & conflicts | Sync state at the bottom of the menu, conflicts view | Status in settings, conflict banner |
| Notifications | While the app runs, reminders (`core/remind`, decision 0091) and sync problems (new conflicts, sync failing for an hour, a failed backup) as notifications through Wails' notifications service (D-Bus, Windows toasts; only with a session bus): a click opens what it is about, *Snooze 10 min*, *Done* on a task. Settings → Notifications: the `[notify]` keys, a test notification, what is coming in two days (`NotifyService`, decision 0092) | The same reminders, also while the app is closed: Go plans them (`App.NotificationPlan`), `AlarmManager` alarms post them at their minute, after a reboot too; *Snooze 10 min* and *Done* without opening the app; a tap opens the page (decision 0093) |
| Logs | Settings → Logs: the app's log (`app.log` in the state directory, capped), newest first, with a level filter, Copy and Open the file (decision 0067) | Same, without Open |
| Devices | Settings → Sync pairs by scanning a QR code (camera) or with a code; Settings → Devices shows whether this device is an admin, and on an admin device lists the server's devices (revoke, admin) and pairs another one with a QR code (decisions 0070, 0071) | Same; the phone is the usual scanner |
| Backup | Settings → Backup: this device's backups (back up now, daily time, days kept, folder, the share each is copied to) and, when not paired, restoring one, here or on the share, after typing its name; made daily while the app runs; Settings → Sync → Use this device only (decisions 0074, 0075) | Same; also made by the background job |
| Network shares | Settings → Network shares: add, test, edit and forget SMB, WebDAV, SFTP and folder shares; an SFTP host key is shown to trust (decision 0075); Hide in Files / Show in Files keeps a share (the backups', say) out of Files, which also leaves out its pinned folders (decision 0123) | Same; passwords in the Keystore |
| Files | In the menu: a tree of the shares' folders, a folder's contents, a file in the attachment viewer of its kind (served at `/sharefile/<share>/<path>`; sheets, documents and rendered files read by `FileService`; Markdown rendered as an item's text), open in its program, pop out, save a copy, attach to an item, upload (dialog or drop), new folder, rename, delete (decision 0076); move inside the share: Move to… (a folder chooser), Ctrl/Shift+click selection, dragging onto a folder of the list, the tree or the path (`FileService.Move`, a rename on the share; nothing replaced; decision 0086), the tree's folders dragged too (decision 0137). Redesigned (decisions 0104, 0105): Locations (each share's protocol and a dot when it answers, `FileService.Status`; the tree without system folders until Show), Pinned folders and Storage (used of total per share, amber from 70 %, red from 90 %; `shares.UsageOf`: statfs, SMB FileFsFullSizeInformation, SFTP statvfs, WebDAV RFC 4331 quota); the path as the title; search in the folder (name or tag); a list sortable by name, kind, size or date (folders first) or a grid; check boxes and a bar for the selection (Download into a folder, Move, Link to…, Delete); the file beside: Open, Download, Link to…, Rename, ⋯; a PDF with thumbnails, the page and zoom; details; Linked to (items, events, tasks, journal entries, contacts) and tags, kept per device in the settings table (`FileService.Info`, `SetTags`, `Link`, `Unlink`), carried along by rename, move and delete | Folder, then file; upload with the picker; no open, pop out or save; Move to… without selection or dragging; no locations pane, grid or thumbnails |
| Server | Settings → Server, on an admin device: the server's backups (back up now, download as a tar), its daily time, days kept and backup folder, and restoring a backup after typing its name; the app syncs when it is done (decision 0073) | Same, without download |
| Collections | A page of Settings (Sync, Appearance, Collections, Import and Website on the desktop, Configuration, About): create, edit, delete notebooks, calendars, address books; defaults of this device; "choose a collection" dialog when a new object has no default | Same |

### Desktop specifics

- No system tray (decision 0142). Closing the main window hides it and the app keeps syncing and reminding; starting it again shows the window; Quit Life in the palette, or Ctrl+Q, ends it. Quick capture is `life-desktop --capture`, which the user binds to a key in the desktop's shortcut settings; when the app runs, the second launch hands the request over and exits. `life-desktop --open <page>` (e.g. `calendar`, `item/<id>`) opens a page the same way (decision 0030).
- Attachments pop out: beside each attachment link of the rendered text, Open (the default program) and Pop out; a viewer's frame has Pop out too. Pop out shows the file with the app's viewer (Go renders its `{{< attachment <id> >}}` shortcode, `ItemService.FileView`) in a floating window of its own, one per file, made when asked and closed for good (`UIService.OpenFile`, decision 0063). In the window the viewer fills it edge to edge, and a status bar under it holds the file's name, size and facts, the viewer's tools, Open, Save… (a copy) and Print (pictures, PDFs, sheets, documents, text; a PDF prints as its pages drawn again as images, its frame staying sandboxed), and "Esc closes"; the same for a file of a share (decision 0085).
- Quick list and quick viewer: `life-desktop --list <type>` opens a small window with the items of one type (filter, keyboard selection), `--view <id>` a read-only viewer of one item; Enter in the list opens the viewer. The viewers' pin keeps them open: while it is on, each item opens in a viewer of its own instead of replacing one (decision 0068). Every window opens where Wails and the system put it: the app has no code about screens (decision 0141). On X11, quick capture, the quick list and the viewer are dialogs to the window manager, so tiling window managers float them (decision 0047).
- Side columns: the list of Items, Journal and Contacts, the Calendar's left column, an item's details column and the task form are resized by dragging their inner edge (arrow keys on a focused edge, double-click for the default); Ctrl+B hides or shows the list column, Ctrl+Alt+B the details column, also from buttons in the toolbars and the palette. A list hides only while something is open beside it. Widths and hidden sides are kept on the device (localStorage), not synced (decision 0060).
- "Edit in $EDITOR" uses the same edit-buffer code as the CLI; so does the app's own editor (decision 0031).
- The app notices writes by the CLI (SQLite `PRAGMA data_version`), refreshes what it shows and schedules a sync (decision 0029).
- The CLI and desktop app share the **same local database** on one machine. SQLite WAL mode plus short write transactions make that safe; both run sync with a lock file so only one syncs at a time.

### Languages

The desktop and Android apps speak English and French (decision 0097); `life` and `lifed` stay in English, since scripts read their output.

- One JSON catalogue per language in `app/locales/` (`en.json` the source), read by the Go services (`locales.T`: notifications, window titles, errors the user sees) and by the frontend (`t('key', vars)`, keys typed from `en.json`). Values are texts with `{name}` placeholders, or CLDR plural forms for counts. A key a language lacks shows in English. Errors from `core/` stay in English.
- The language is the one chosen in Settings → Appearance (kept per device in `desktop.json`), else the system's: `LC_ALL`, `LC_MESSAGES` or `LANG`, then the web view's languages; else English. Dates and numbers follow the language's locale.
- Tests check every language against English (keys, plural forms, placeholders), that each key is used and each used key exists. `go run ./app/locales/i18n new|missing|fmt` helps translators (`docs/translating.md`).

### Mobile specifics

- Database and blobs in the app's private storage; device token in the Android Keystore.
- Sync on launch, on resume, after changes, and in OS background tasks when the OS allows.
- A link shared from another app opens Add bookmark (decision 0114). Quick capture of other shared text (text → memo) is *later*.
- Platform code behind `//go:build android`. iOS is not a target (decision 0020).
- **Risk:** Wails v3 mobile is younger than desktop. M2 includes a spike that builds a minimal app with SQLite and one sync call on Android. If it fails, the fallback is the same `core` compiled with `gomobile bind` inside a thin native shell. Result: the spike passed on Android, so M6 uses Wails (decision 0019).

### Rendering Markdown

- Go renders Markdown to sanitised HTML (goldmark + an HTML sanitiser, `core/render`) so all clients render the same. Raw HTML in a body is kept and then sanitised; the allow-list has no `id` except on footnote anchors, so a body cannot clobber the app's elements.
- Wikilinks become `<a class="wikilink" href="life:<ref>" data-ref="<ref>">`, with the class `broken` when the target is missing; the app opens the target itself. `attachment:<id>` URLs become `/attachment/<id>`, served by the app.
- Attachment shortcodes become `<div class="life-embed" data-kind data-id data-mime data-args data-size>` placeholders around a link; the app mounts the viewer registered for the kind (decision 0037). Links to attachments become `<a class="life-file" data-mime data-size>` (`class="life-file missing"` when the attachment does not exist), which the app shows as chips with the file's icon.
- A fenced block marked `<language> run` becomes `<div class="life-run" data-lang data-block>` around the highlighted code. The desktop app adds a Run bar when `[app.run]` in `config.toml` turns running on (off by default); it runs the block taken again from the saved body and shows the output below without saving it (decision 0039).
- Alerts, GitHub's syntax as Hugo reads it (a block quote whose first line is `[!TYPE]`, optionally a title after it), become `<div class="markdown-alert markdown-alert-<type>">` with `<p class="markdown-alert-title">`; the website writes a Hugo render hook with the same classes. Code blocks are framed in `<div class="life-code" data-lang>` (runnable ones keep their own frame); the app adds the language and a Copy button. Headings get the id `h-<slug>` (goldmark's slug; the prefix keeps a body's ids apart from the app's, and the sanitiser allows only these on headings); a `#<slug>` link scrolls to it (decision 0055).
- Drawings: the app's drawing pad is Excalidraw (MIT, loaded when opened, fonts bundled without Xiaolai); it saves an SVG attachment that draws the drawing and embeds its scene (`exportEmbedScene`, fonts inlined with `font-display: swap`), so it shows as an image everywhere (the `render` kind) and opens again for editing (decision 0088). Sketches of the earlier pad (paths, with the strokes as JSON in `<metadata id="life-sketch">`, validated when read) open as Excalidraw freehand lines and are saved as drawings. An edited sketch replaces the old attachment (`items.ReplaceAttachment`: new attachment, ID swapped in the body, old one deleted, in one transaction) (decision 0059).
- Photos and recordings: the editor's camera and microphone buttons open a dialog that takes a photo (JPEG, the back camera first, up to 2048 pixels on its longest side) or records sound (Ogg/Opus, else WebM/Opus saved as `.weba`, else MP4; named by the container the engine wrote) with `getUserMedia` in the app on every platform, shows it to check, and attaches it with its reference inserted at the cursor. Android grants the page the camera and the microphone after `CAMERA` and `RECORD_AUDIO` (with `MODIFY_AUDIO_SETTINGS`, which the WebView needs to record) (decision 0087).
- Render blocks: a fenced block marked `<language> render` (markdown or md, html, svg) is framed in `<div class="life-rendered" data-lang>` with its code and `<div class="life-rendered-output">`, rendered by Go when the body is: Markdown as a nested body (no run bars, task numbers or render blocks, so nothing in it acts on the outer body), HTML through the sanitiser and re-balanced (`golang.org/x/net/html`), SVG as an `<img>` from a `data:` URL. The `render` shortcode kind does the same for an attached file (`ItemService.RenderFile`); HTML and SVG attachments get it by type. The sanitiser allows `data:` URLs of images (decision 0058).
- Diagrams: fenced ` ```mermaid `, ` ```dot ` and ` ```graphviz ` blocks are framed in `<div class="life-diagram" data-kind="mermaid|dot">` around their highlighted source; the app draws them (mermaid, viz.js) to SVG shown as an `<img>` from a `data:` URL, so a diagram cannot run script. Math: `$…$`, `$$…$$` in a line, `$$` blocks and ` ```math ` become `<span class="life-math">` / `<div class="life-math life-math-display">` holding the escaped TeX; the app typesets it with KaTeX (trust off). The website gets the same: Hugo typesets math as MathML through a `life-math` shortcode, and a script copied into the site draws diagrams (decision 0056).
- Task-list boxes become `<input data-task="<n>" disabled type="checkbox">`, numbered in document order. The app enables them in an item's text and the editor's preview: ticking box n changes the one character between its brackets (`x`, or a space to untick), found again in the saved body (`ItemService.SetTask`, refused when the item changed since it was shown) or in the editor's text (`ItemService.PreviewTask`) with the same parser (`render.ToggleTask`), so the numbers always match (decision 0054).
- Extensions: GFM tables, task lists, footnotes, `[[id]]` wikilinks (resolved to titles), syntax highlighting. Highlighting uses CSS classes; the app serves one stylesheet for both themes at `/highlight.css` (`render.ThemedCSS`).
- Frontmatter is never shown as text; it becomes the properties panel.
- Feed entries (decision 0117) are HTML or text written for another site: `render.FeedHTML` keeps text, lists, tables, quotes, code, figures and images; makes links and images absolute against the entry's address; adds `loading="lazy"` and `referrerpolicy="no-referrer"` to images and `rel="noreferrer"` to links; drops classes, ids, styles, scripts, frames, forms and every URL scheme but http, https and mailto. Plain text (YouTube descriptions) becomes paragraphs with its addresses as links. `render.FeedText` gives the same as text for the CLI and MCP (links as `<url>`, images as `[image: alt]`), `render.FeedWords` the words alone for excerpts.

## 13. Search, links and attachments

Search runs locally on every client with SQLite FTS5, so it works offline. The server keeps the same index only for its own API needs.

### Search

- Indexed: item titles, bodies and tags (a whiteboard's body with the words on it, its `board_text`, decision 0108); journal summary and body; event and task summary, description, location; contact name, organisation, emails, phones.
- Tokeniser `unicode61` with diacritics removed (so `ete` finds `été`). Prefix queries (`proj*`) and phrases supported.
- Query syntax in CLI and GUI: free text plus filters `type:idea tag:go status:active is:archived is:pinned before:2026-01-01 after:2025-06-01 in:<collection>`; filters become SQL conditions, text goes to FTS. `before:`/`after:` compare the creation date; `tag:` also matches child tags; archived items are left out unless `is:archived` (decision 0012).
- Results ranked by `bm25`, with a small boost for title matches and recent updates.
- Index updated in the same transaction as each write; `life doctor --reindex` rebuilds it.

### Links

- Sources: the `links` field, `[[<id>]]` or `[[<id>|label]]` in Markdown bodies (items and journal). Task categories are no links (decision 0077).
- The `links` table is derived and rebuilt on each write; backlinks are a query on `dst_ref`.
- When a link target is missing (deleted, or not synced yet), it renders as a broken link, never an error.
- Editors offer `[[` completion by title, inserting the ID.

### Attachments

- Files attached to items (images, PDFs, any file). Referenced in Markdown as `![name](attachment:<id>)` for images, `{{< attachment <id> >}}` for files the apps show (audio, video, PDF, CSV/XLSX/ODS/XLS, DOCX/ODT, text, STL) and `[name](attachment:<id>)` for other files.
- Shortcodes `{{< kind <id> key=value… >}}` (kinds: attachment, image, audio, video, pdf, sheet, text, model; `stl` = model), alone on a line, embed an attachment with a viewer; `core/render` emits a placeholder the app mounts the viewer into (decision 0037).
- An attachment never changes: it is attached, then deleted. Deleting an item keeps its attachments (`life doctor` lists them). Deleting an attachment in the app takes its references out of its item's body in the same transaction, and out of the text being edited (decision 0134); `life attachment rm` leaves them, and they show it as missing, as references in other items do (`life doctor` lists those items). Replacing one puts the new ID wherever an item names the old one, cover pictures included (decision 0144).
- Bytes stored content-addressed by SHA-256 in `blobs/ab/cd/<sha256>`, on disk next to the database; the `attachments` row syncs like any object, the bytes go through `/api/v1/blobs`, uploaded before the row is pushed.
- Clients download bytes lazily (on open, or when an image is shown) by default; `sync.attachments = "all"` downloads every file after each sync.
- Deleting an attachment deletes its bytes, unless a live attachment has the same content (decision 0144): at once on the device that does it, on the others when the delete reaches them, on the server with its daily cleanup, which removes files no live row names after 24 hours. Backups made before keep them.
- The app serves PNG, JPEG, GIF, WebP, PDF, audio and video inline; any other file is a download, and no attachment may run script. PDFs are drawn by pdf.js in a sandboxed iframe (decision 0037); STL models by three.js (decision 0038).
- In the desktop editor, pasting or dropping files attaches them and inserts their references; the item view lists attachments (open, save, delete, attach).
- Limit per file: 50 MB (configurable on the server).
- DAV `ATTACH` properties stay inside the raw iCalendar as they are; v1 does not extract them.

## 14. Security, deployment and backup

`lifed` is one static binary with one SQLite file and one blob folder, run behind a private network. That keeps operations as simple as Radicale's.

### Security

| Topic | Rule |
| --- | --- |
| Network | Reachable only over Tailscale/WireGuard or the LAN in v1. No public exposure is assumed. |
| TLS | Always on. Tailscale HTTPS certificates, a reverse proxy (Caddy), or a built-in ACME option. |
| Device tokens | 256-bit random, stored as SHA-256 hashes; one per device; revocable (`lifed devices revoke`). |
| DAV passwords | Per-device app passwords (Argon2id hashes), separate from app tokens. |
| Pairing | `lifed pair` prints a one-time code (`XXXXX-XXXXX`, 50 bits, stored hashed) valid for 10 minutes; `life login` exchanges it for a token. |
| QR pairing | The QR code holds `life://pair?server=<url>&code=<code>` with the same one-time code; shown by an admin device or `lifed pair --qr --url`, scanned in the app (decision 0071). |
| Admin devices | `lifed pair --admin` or `lifed devices admin <id>` marks a device admin; only admins use `/api/v1/admin` (devices, later pairing codes and backups) (decision 0070). |
| Rate limiting | On auth failures: 10 per IP per minute, then `429`. |
| Client secrets | OS keyring (Secret Service, macOS Keychain, Windows Credential Manager) / Android Keystore, never in the config file. |
| Data at rest | Relies on disk encryption on server and devices in v1. |
| Input | Strict parsing; size limits (1 MB per DAV object, 5 MB per item body, 50 MB per blob). HTML from Markdown is sanitised. |

### Deployment

- Binary `lifed` plus `lifed.toml` (listen address, data dir, TLS, retention, limits). Environment variables override the file (decision 0005):
  - File: `--config`, else `LIFED_CONFIG` (both must exist), else `/etc/lifed/lifed.toml` (optional).
  - Keys: `listen` (default `127.0.0.1:5232`), `data_dir` (default `/var/lib/lifed`; database `lifed.db`, blobs `blobs/`), `[tls] mode` (`off` | `files`), `cert_file`, `key_file`, `[retention] tombstone_days` (180), `[limits] dav_object_bytes`, `item_body_bytes`, `blob_bytes`, `[feeds] enabled` (true), `refresh_minutes` (60), `keep_days` (90), `workers` (4) (decision 0116), `metrics_listen`, `log_level`, `trusted_proxies` (reverse proxies whose `X-Forwarded-For` gives the client's address for the limit of failed logins, decision 0035).
  - Environment: `LIFED_<SECTION>_<KEY>`, e.g. `LIFED_DATA_DIR`, `LIFED_TLS_MODE`, `LIFED_LIMITS_BLOB_BYTES`.
  - `tls.mode = "off"` is only accepted on a loopback listen address, i.e. behind a local reverse proxy that terminates TLS. Tailscale certificates use `files`. Built-in ACME is not implemented yet.
  - Unknown keys are an error.
- Docker image and a systemd unit provided (`deploy/`, decision 0027).
- `lifed serve` runs the server; it migrates at start (`lifed migrate` does only that). Migrations are forward-only and tested on a copy of real data first. Expired tombstones are purged at start and daily; then attachment files no live row names, older than 24 hours, are deleted (decisions 0032, 0144). The feed reader (`server/feedreader`, decision 0116) looks once a minute for feeds that are due and removes expired entries hourly; a new entry whose title matches one of its feed's `hide` rules is saved read (decision 0118).
- Logs: structured JSON (`log/slog`). Metrics: optional `/metrics` (Prometheus) on a separate port.
- Admin commands: `lifed pair [--admin] [--qr --url <url>]`, `lifed devices list|revoke|add-dav|admin|unadmin` (M2, decisions 0017, 0070); `lifed collections list|new|rename|rm`, `lifed export <dir> [--git]`, `lifed check [--blobs]` (integrity check: SQLite, change log, DAV objects and etags, collections, FTS, attachment files; `--blobs` also checks each file's SHA-256), `lifed backup <file>` and `lifed restore <backup>` (a backup name, folder or database file; M4, decisions 0027, 0073); `lifed backups [list]|now|schedule` (decision 0072). They are top-level commands, not under `lifed admin`.
- `lifed serve` holds an exclusive lock on `<data_dir>/lifed.lock`; `lifed restore` refuses to run while it is held.
- `/metrics` is not implemented yet; `metrics_listen` is accepted and ignored with a warning.

### Backup

| Layer | How | Restores |
| --- | --- | --- |
| Continuous | Litestream replicating the SQLite file to a second disk or S3-compatible storage | Point in time |
| Daily | `lifed serve` at the scheduled time, or `lifed backups now`: a folder with the checked database copy, `lifed.toml` and the list of attachment files, which are shared by all backups in `<dir>/blobs/`; old ones removed after the days kept (decision 0072) | Whole server, attachments included |
| Nightly (script) | `lifed backup` (SQLite `VACUUM INTO`, checked with `lifed check`) + blob folder snapshot (restic/borg) | Whole server |
| Readable | Nightly `lifed export --git` to a separate repo | Any single object, by hand |
| Devices | Each client's full local copy | Last resort |
| Device backups | `life backups`, Settings → Backup: the client's database, `config.toml` and attachment files, in the same folder layout as the server's, daily or on demand, and a copy on a network share (SMB, WebDAV, SFTP) in the same layout (decisions 0074, 0075) | One device; the only backup of a device used without a server |

`lifed restore <backup> --yes` (server stopped) or an admin device (`life server backups restore`, the app; server running) checks the backup, keeps the current database as `lifed.db.before-restore-<time>`, swaps the backup in, and generates a **new epoch** (decision 0027). The restored server keeps the running server's devices, pairing codes and backup settings, not the backup's, and copies back the attachment files the backup has and the server lacks (decision 0073). Clients notice the new epoch, run a snapshot resync and re-push their outbox, so changes made after the backup are not lost.

A client restores its own backup only when it is not paired (`life restore`, Settings → Backup; decision 0074): a paired device's data is on the server, whose backup is the one to restore. The backup is staged and checked next to the database, the current one is kept as `life.db.before-restore-<time>`, and SQLite's backup API copies the backup into the open database, so a running app or CLI sees it at once. The device keeps its pairing identity, its backup settings and its network shares. A backup on the share (`<share>:<name>`) is first copied into the backup folder (decision 0075). `lifed` writes to a folder only: a NAS is mounted on the server (SMB, NFS) and named with `--dir`.

A restore drill (restore to a scratch machine, run `check`, sync a test client) is part of the M4 acceptance criteria.

## 15. Migration from Radicale

Migration reads Radicale's file storage directly, runs both servers side by side, and switches off Radicale only after the compatibility matrix passes and a few weeks of daily use.

### Importer: `lifed import radicale <collection-root>/<user>`

Radicale stores one folder per collection, one `.ics` or `.vcf` file per object, and a `.Radicale.props` JSON file per collection. Verify these details against your own instance before writing the importer.

| Radicale | Life Suite |
| --- | --- |
| Folder with `"tag": "VCALENDAR"` | `collections.kind = 'calendar'` |
| Folder with `"tag": "VADDRESSBOOK"` | `collections.kind = 'addressbook'` |
| `D:displayname`, `ICAL:calendar-color`, `C:calendar-description` | `display_name`, `color`, `description` |
| `C:supported-calendar-component-set` | `components` |
| Other props | `collections.props` (kept verbatim) |
| Folder name | `slug` |
| Object file name | `href` (kept, so client caches stay valid as far as possible) |
| File content | `raw`, byte for byte |
| `.Radicale.cache/`, lock files | Ignored |

Rules:

- Each object is validated. Invalid files are reported and copied with their reason to `<data_dir>/import-rejects/<time>/`, never silently dropped.
- One `changes` row per object, so every client receives it on first sync.
- The importer is idempotent: running it again skips objects whose `raw` is identical, replaces and lists those whose `raw` differs, and lists (never deletes) objects missing from Radicale. One transaction for the whole import (decision 0023).
- `--dry-run` prints counts per collection and any rejects, and writes nothing.

### Cut-over plan

1. Import a copy of Radicale's data into a test `lifed`. Compare counts and run `lifed check`.
2. Add `lifed` as a **second account** on one phone and in Thunderbird, read-only use for a week. Compare agenda views with Radicale's.
3. Run the compatibility matrix (section 7) on test collections, including writes.
4. Freeze Radicale (read-only), run a final import, then move all devices to `lifed`. Accounts must be re-added because URLs change.
5. Keep Radicale's data folder archived for at least three months.

## 16. Testing strategy

The riskiest code (merging, recurrence, sync, DAV compatibility) gets the heaviest testing, and every bug found becomes a fixture.

| Layer | What | How |
| --- | --- | --- |
| Unit | Frontmatter render/parse, schema validation, index extraction | Table-driven tests; golden files in `testdata/` |
| Round trip | Render → parse → render is identical; DB → export → import → export is identical | Property-based tests (`testing/quick` or `rapid`) |
| Merge | Field merge, set merge, diff3, iCalendar property merge | Table-driven cases + Go fuzzing; invariants: no data lost, deterministic result |
| Recurrence | RRULE expansion, EXDATE, overrides, time zones, DST changes, all-day events | Corpus of real `.ics` files (including your Radicale export) with expected occurrences |
| Sync | Outbox, stale pushes, idempotent replay, epoch change, tombstone expiry | Scenario tests and a simulation in `internal/synctest`: 1 real server + N clients in one process doing random offline edits, with lost requests and lost answers; after every sync no pending edit may be lost, and at the end all clients must converge. Seeded; a failure prints its seed |
| DAV protocol | Methods, reports, preconditions | HTTP-level tests with recorded requests from DAVx⁵ and Thunderbird; `scripts/dav-smoke.sh` against a running server; optionally the CalDAVTester suite |
| DAV clients | Real clients against a test server | Manual checklist per release (compatibility matrix, section 7) |
| CLI | Commands, exit codes, `--json` output, editor flow | Integration tests with `LIFE_DB` temp dirs and a fake `$EDITOR` script |
| GUI | Critical paths | Wails end-to-end tests on desktop; manual checklist on mobile |
| Migration | Radicale import | Fixture folder copied from a real Radicale instance (anonymised) |

**CI:** Forgejo Actions (`.forgejo/workflows/ci.yml`). `go test ./...` with `-race` on linux/amd64; for linux/amd64, linux/arm64, darwin/arm64 and windows/amd64 with `CGO_ENABLED=0`: `go vet`, link every test binary (`go test -exec true`) and build the CLI and server, on every commit. Fuzzing on a schedule (from M2): `.forgejo/workflows/nightly.yml` fuzzes `core/merge` and the `core/ical` parser and runs the sync simulation at full size (5 clients × 10,000 operations). A GitHub Actions workflow (`.github/workflows/ci.yml`, used when the repository is mirrored to GitHub) runs `go test -race ./...` natively on all four targets (decision 0006).

## 17. Roadmap

Seven milestones, each ending in something used every day. No dates yet: each milestone is done when its acceptance criteria pass, not when a deadline arrives.

1. **M0 — Foundations.** Monorepo, CI, `core/model`, `core/store` with migrations, ID generation, config loading.
   - Done when: `go test -race ./...` runs in Forgejo CI on linux/amd64, and every target builds and links its tests there; the GitHub workflow can run the tests on all four targets; a client and a server database can be created and migrated (decision 0006).
2. **M1 — CLI with local items.** All item commands, editor flow, templates, search, links, tags, `export`/`import`.
   - Done when: you use `life` daily for memos/notes/ideas for two weeks; the export round-trip test passes; `life recover` restores a killed edit.
3. **M2 — Server and item sync.** `lifed` with pairing, `/api/v1/sync`, outbox, merges, conflict copies. **Mobile spike:** minimal Wails app with SQLite and one sync call on Android.
   - Done when: two machines edit the same items offline and converge; the sync simulation test passes with 5 clients × 10,000 random operations; the mobile spike result is written down (go / fallback).
4. **M3 — DAV in the server.** DAV objects in `core`, index extraction, recurrence expansion, CalDAV/CardDAV endpoints, Radicale importer.
   - Done when: a full copy of your Radicale data imports with zero rejects (or explained ones); DAVx⁵ and Thunderbird pass the compatibility matrix against a test server (decision 0024).
5. **M4 — CLI for calendar, tasks, journal, contacts and the cut-over.** Agenda, tasks, journal, contacts commands offline; DAV objects through `/api/sync`; production deployment and backups.
   - Done when: restore drill passes; Radicale is frozen and all devices use `lifed`; four weeks without data loss.
6. **M5 — Desktop app.** Wails desktop with all screens in section 12, quick capture, external-editor integration.
   - Done when: daily use on your main computer; CLI and desktop share one database without problems.
7. **M6 — Android app.** Same frontend on Android, offline, background sync.
   - Done when: a week offline on the phone (flight mode) syncs back cleanly; conflicts appear and resolve in the UI.

### Sections each milestone needs

Section 2 (Key decisions) applies to every milestone. The table lists what else to read before planning each one.

| Milestone | Sections | Why |
| --- | --- | --- |
| M0 Foundations | 4, 5, 6 | Repository layout and libraries; Go types for the model; SQL tables and migrations |
| M1 CLI with local items | 5, 10, 11, 13 | Item fields; Life Markdown and the edit flow; CLI commands; search and links |
| M2 Server and item sync | 6, 8, 9, 14 (+ 12 for the mobile spike) | Change log and outbox tables; sync API; merge rules; auth, pairing and deployment |
| M3 DAV in the server | 5, 6, 7, 15 | DAV object kinds; `dav_objects` table; CalDAV/CardDAV behaviour; Radicale importer |
| M4 CLI for calendar, tasks, journal and contacts; cut-over | 7, 8, 10, 11, 14, 15 | Recurrence and DAV data; syncing it; editing DAV objects; commands; backups; cut-over plan |
| M5 Desktop app | 12, 13 | Services and screens; search, links and attachments in the UI |
| M6 Android app | 8, 12 | Background sync triggers; mobile specifics |

**Later (not in v1):** MCP delete tools for items and DAV objects, and an MCP HTTP transport (decisions 0044, 0049), server push (SSE), article fetching and readability extraction, share-sheet capture, a TUI, end-to-end encryption, sharing with another person.

## 18. Open questions

- [ ] Final name for the suite, the CLI (`life`?) and the server (`lifed`?).
- [x] Frontend framework: **Svelte 5** with TypeScript (decision 0028).
- [x] Does `go-webdav`'s server cover `sync-collection` and time-range filtering with recurrence? **No**: lifed has its own DAV handler (decision 0021).
- [ ] Should journal entries also be creatable as Markdown items for clients that ignore VJOURNAL, or stay CalDAV-only as decided in D9?
- [ ] Do memos need a `due` date at all, or should anything with a date be a task?
- [ ] Article content: store fetched page text in the body, or only notes plus the URL?
- [ ] Tombstone retention: is 180 days long enough for a phone left in a drawer?
- [x] Is end-to-end encryption a v2 requirement? **No** (decided before M2): the server reads items, for its search index and DAV. Data at rest relies on disk encryption (section 14).
- [ ] Postgres support on the server: needed at all, or is SQLite + Litestream enough for one user?
