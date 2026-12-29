# Development

How to work on Life Suite. The design is in [SPEC.md](SPEC.md). This page covers
the day-to-day mechanics.

## Prerequisites

- Go 1.26 or newer.
- A C compiler (gcc or clang) for `go test -race`. The code itself never uses cgo.
- Optional: [Task](https://taskfile.dev) for the shortcuts in `Taskfile.yml`.
- Optional: Hugo (extended), for the Hugo build tests in `core/site` and `app/services`.
- For the desktop app only: Node.js 20 or newer with npm, the `wails3` CLI
  (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0`), and on Linux the
  GTK 4 and WebKitGTK 6 development packages (`wails3 doctor` lists what is missing).
  This one needs cgo; `core` and `app/services` still do not.
- For the website and the pictures only: Node.js 20 or newer for `website/`; Inkscape 1.x,
  ImageMagick 7 and the Liberation Sans font for `docs/brand`; Xvfb, xdotool, maim,
  gnome-keyring and the Nimbus Sans font for `scripts/screenshots/run.sh`.

## Everyday commands

| Command | Does |
| --- | --- |
| `go test -race ./...` | All tests. Must pass before any change is done |
| `go vet ./...` | Static checks |
| `gofmt -l .` | Lists files that need formatting (CI fails if any) |
| `go mod tidy` | Keeps `go.mod`/`go.sum` clean (CI fails if it changes them) |
| `task test` | `go vet`, `go test -race`, and the browser extension's `node --test` |
| `task cross` | What the CI cross job does: vet, link tests and build for every release target; vet and link tests for android/arm64 (no binaries: `core` and `app/services` only go into the Android app) |
| `task sim` | The sync simulation at M2 acceptance size (5 clients × 10,000 operations, about an hour) |
| `task fuzz` | Fuzz the merge code (`FUZZTIME=10m task fuzz` for longer) |
| `task i18n:fmt`, `task i18n:missing CODE=fr` | Sort and indent the translations; list what a language still lacks (`go run ./app/locales/i18n`, see [translating.md](translating.md)) |

The desktop app is its own Go module in `app/wails` (outside `./...`):

| Command, in `app/wails` | Does |
| --- | --- |
| `wails3 build` | Bindings, frontend and `bin/life-desktop` (about a minute and a half) |
| `wails3 task common:generate:bindings` | Regenerates `frontend/bindings` after a service method or type changes; commit the result (CI fails when they are stale) |
| `go mod tidy` | Run it here too when `app/services` starts using a `core` package with new dependencies (gofeed came in with the Feeds screen); the bindings generator warns about missing `go.sum` entries |
| `go test ./...` | The program's own tests (argument parsing) |
| `npm test` (in `frontend/`) | Vitest: the TypeScript in `src/lib` |
| `npm run check` (in `frontend/`) | `svelte-check`: types of every component against the bindings; warnings fail |
| `npm run build` (in `frontend/`) + `go build -tags production -o bin/life-desktop .` | A quicker rebuild when the bindings did not change |
| `wails3 task phone`, `phone:install`, `phone:logs` | The Android app: build `bin/life-android.apk`, install it keeping its data, show its log (needs `ANDROID_HOME` and `JAVA_HOME`, see [setup.md](setup.md#android-app-life-android)) |
| `GOOS=android GOARCH=arm64 CGO_ENABLED=0 go vet -tags android .` | Checks the Android files without the NDK |

The website is a Node project of its own in `website/` (decision 0126):

| Command, in `website` | Does |
| --- | --- |
| `npm ci` | Installs Astro and Starlight |
| `npm run dev` | Copies the docs in (`npm run sync`) and serves the site at `http://localhost:4321/`, reloading on changes |
| `npm run build` | The site in `dist/`, with its search index; what the Pages workflow publishes |

## Repository layout

```
core/            shared library for every client and the server (no HTTP, no UI)
  model/         types, validation, IDs, timestamps, meta fields by name
  store/         SQLite open + migration runner; reads and writes for both roles (store.Tx)
  doc/           Life Markdown: render, parse, wikilinks, slugs, templates
  items/         item service used by the CLI and later the apps (decision 0011)
  dav/           the same for events, tasks, journal entries and contacts: collection
                 choice, refs, create/save/done/delete, agenda, task lists, local zone
  davdoc/        Life Markdown for DAV objects: extract fields, apply changed fields to
                 the raw text, generated VTIMEZONEs (decision 0026)
  when/          date and duration words for the CLI (today, fri, +3d, 2pm, 1h30m)
  editflow/      edit buffers, running the editor, recover, for items and DAV objects;
                 in-app drafts (inapp.go) and buffer owners (decisions 0011, 0026, 0031)
  search/        query syntax and FTS5 search
  bookmarks/     browser bookmarks: read Firefox places.sqlite (from a copy), Chromium
                 Bookmarks and Netscape HTML, write HTML, find profiles and the default
                 browser, import as bookmark items (decision 0113); the library
                 (decision 0119): views, duplicates, folder and tag suggestions
                 (Index), Merge, link checks (Check, Classify, Due, Checker) and
                 the page's description and og:image
  feeds/         web feeds (decision 0116): Parse (RSS, Atom, JSON Feed through gofeed;
                 YouTube's videos), Fetch (conditional GET, permanent redirects, 410),
                 Discover (page links, YouTube, usual addresses), OPML, import as feed
                 items; entries.go: subscriptions with counts, marking, excerpts
                 (decision 0117); testdata/ has a feed of each kind
  player/        feed videos and podcasts in a local player such as mpv (decision 0120):
                 which entries play (EntryURL), the detached start (Launcher)
  browsersync/   two-way sync with browsers (decision 0115): the pure three-way Merge,
                 the native messaging Session the extension talks to (host.go), host
                 manifests and registry keys per browser (install.go), the synced
                 browser profiles (targets.go)
  site/          Hugo website from published items: site.toml, page bundles, body
                 rewriting, theme install, running hugo (decision 0042); github.go and
                 githubfiles/: pushing it to GitHub, the workflow and server files
                 (decision 0143)
  render/        Markdown → sanitised HTML for the apps: wikilinks, attachment URLs,
                 shortcode placeholders (embed.go, decision 0037), highlighting, the
                 sanitiser policy; feed.go: feed entries' HTML as sanitised HTML, text
                 or plain words (decision 0117)
  sheet/         CSV, XLSX, ODS and XLS sheets as text cells for the apps' sheet viewer
                 (excelize; ODS, and XLS's compound file and BIFF8 records, by hand,
                 decision 0057); testdata/*.xls with their .xlsx twins
  office/        DOCX and ODT documents as simple HTML for the doc viewer and the website
                 (decision 0057); sanitised by render.SanitizeDocument
  blobs/         content-addressed file store for attachments (blobs/ab/cd/<sha256>), used
                 by clients and the server (decision 0032)
  attachfiles/   removes attachment files nothing needs any more, inside a write
                 transaction: after a delete, and a daily sweep (decision 0144)
  backups/       backup folders shared by lifed and the clients: make, list, prune,
                 look up, stage and check a backup, copy attachment files back; remote.go
                 copies them to and from a network share (decisions 0072, 0074, 0075)
  shares/        network shares: one FS interface over SMB (cloudsoda/go-smb2), WebDAV
                 (net/http), SFTP (pkg/sftp) and local folders; URL parsing, passwords
                 in the OS keyring (decision 0075)
  exportfmt/     export archive, import, git commit of an export
  mdimport/      a folder of plain Markdown files as notes: frontmatter (lenient when not
                 YAML), categories from folders, attachments, links, git dates (decision 0041)
  merge/         pure 3-way merge: fields, sets, diff3, delete versus edit, conflict copies,
                 iCalendar/vCard property merge (dav.go)
  ical/          iCalendar/vCard parsing and checks, time zones, recurrence expansion,
                 calendar-query and addressbook-query filters, index extraction;
                 lines.go is the only code that writes iCalendar/vCard text
  sync/          client sync engine, HTTP transport, sync lock, keyring tokens
  syncapi/       wire types of /api/v1, shared by server and client
  config/        client paths and config.toml; edit.go changes keys in the file
                 line by line, keeping comments (decision 0040)
  collections/   default collections (precedence, the device's settings, ChooseError),
                 create/update/delete rules shared by the CLI and the app (decision 0033)
  client/        opens a client: config, database, services, sync session, login/logout,
                 sync status, conflicts, database change watcher (decision 0029), this
                 device's backups and restore (backup.go, decision 0074), its network
                 shares (shares.go, decision 0075)
  mcp/           MCP tools for `life mcp`: toolset registry, access levels and
                 annotations, error messages; one file per toolset (decisions 0044, 0049)
  secrets/       finds what looks like a credential in a text and hides it behind
                 placeholders that can be put back (decision 0144): MCP, the importer
  internal/itemgen/  random valid items for property tests (rapid)
  arch_test.go   enforces the import rules below
server/          lifed only
  api/           /api/v1: health, pairing, pull, push, snapshot, blobs (attachment files),
                 the admin API: devices, pair codes, backups (decisions 0070, 0071, 0073)
  auth/          device tokens, DAV app passwords, pairing codes, auth-failure rate limiter
  backup/        the server's own backups and the steps of a restore, on core/backups
                 (decisions 0072, 0073)
  config/        lifed.toml and LIFED_* variables
  dav/           CalDAV/CardDAV handler: one file per method group, xml.go, props.go,
                 trace.go (decision 0021)
  feedreader/    the job that reads feeds into entries (decision 0116): due feeds,
                 conditional reads with backoff, entries within limits, hourly pruning
  importers/radicale/  `lifed import radicale` (decision 0023)
  live/          the handler lifed serves: /api/v1 and /dav/ over a database a restore
                 swaps while the server runs (decision 0073)
cmd/life/        CLI: one file per command group, output.go, picker.go, render.go
cmd/lifed/       server: serve, pair, devices, migrate, import, and maint.go: collections,
                 export, check, backup, restore (decision 0027)
app/locales/     the apps' translations (decision 0097): en.json (the source), fr.json, one
                 file per language, shared by the services (locales.T) and the frontend
                 (src/lib/i18n.svelte.ts); i18n/ is the translators' tool
app/services/    the Go side of the desktop and Android apps: the services the frontend
                 calls, as plain Go without Wails; sync scheduler, phone lifecycle,
                 platform, running code blocks in run.go, config.toml from Settings
                 in config.go, the Files screen over the shares and /sharefile/ in
                 files.go, the Feeds screen in feeds.go (decisions 0029, 0034, 0039,
                 0040, 0076, 0117)
app/wails/       Wails v3 program (own Go module), desktop and Android: main.go (events,
                 bound services), main_desktop.go (flags, windows, single instance),
                 main_android.go (storage, Keystore, zone, lifecycle; services once per
                 process), shell.go (UIService, declared once so both platforms
                 generate the same bindings) with shell_desktop.go (file
                 dialogs, window colours) and shell_android.go, quick_desktop.go (the small windows:
                 capture, quick list and viewer, palette; made hidden at start and
                 reused, decision 0047), handoff_linux.go (a second launch handed
                 over on D-Bus before anything starts), desktop_linux.go (cgo: the
                 small windows marked dialogs, for tiling window managers),
                 assets.go (/attachment/, /sharefile/, /favicon/,
                 /preview/); build/android
                 (Gradle project, app id org.lifesuite.android)
  frontend/      Svelte 5 + TypeScript (decision 0028): src/App.svelte (routes; the
                 desktop shell with the sidebar, or the phone shell with TabBar),
                 screens/ (one per page), components/ (editor, PlainEditor, Sheet,
                 TabBar, Markdown, Palette (commands and search, its commands in
                 lib/commands.ts), Dialog and ConfirmDialog…; bookmarks/ and
                 feeds/: the parts of those screens; embeds/: the
                 shortcode viewers, three.js for 3D models; ui/: the design
                 components of decision 0098), app.css (the theme's variables),
                 lib/ (plain TypeScript with Vitest tests next to it; embeds/: the
                 viewer registry, decision 0037), bindings/ (generated)
internal/buildinfo/  version string for both binaries
internal/synctest/   real server + clients in one process: sync scenarios and the simulation
spikes/mobile/   M2 mobile spike (decision 0019): Go half, and in app/ the Wails app
                 (a separate Go module, outside `./...`; see its README)
migrations/      SQL migrations per role + embed.go
website/         the website (decision 0126): Astro Starlight, a landing page in
                 src/content/docs/index.mdx with its hero and bands in src/components
                 (Hero.astro replaces Starlight's; landing/ holds Section, Icon and a Lucide
                 subset); src/styles/custom.css has the colours, Inter and JetBrains Mono, and
                 the centred frame every page sits in; scripts/sync-docs.mjs copies docs/*.md
                 and CHANGELOG.md in at each build (the docs stay the only copy)
extension/       the Life bookmarks browser extension (decision 0115): src/ (background.js,
                 sync.js with what the tests check, popup), manifest.firefox.json and
                 manifest.chromium.json (its "key" fixes the unpacked extension's ID,
                 browsersync.ChromiumID), extension.go embeds it for `life` to write
                 out; tests: `node --test extension/src/*.test.js`
testdata/radicale/  a small Radicale storage folder for the importer tests
scripts/         dav-smoke.sh: DAV checks against a running server (docs/dav-compat.md);
                 vendor-site-js.sh: copies mermaid and viz.js from the app's node_modules
                 into core/site/sitestatic/life, gzipped, for the website (decision 0056):
                 run it after `npm install` changes either, and commit the result;
                 install.sh, install.ps1 (attached to every release);
                 release/: release.sh and check.sh make a version tag (decision 0140);
                 version.sh, notes.sh, stamp.sh, desktop.sh for the release builds
                 screenshots/: run.sh takes the screenshots of docs/screenshots in a throwaway
                 profile with invented data (seed.sh), desktop and phone layout, light and dark
deploy/          systemd units, Dockerfile (from source), Dockerfile.release (GoReleaser),
                 compose.yaml, litestream.yml, nightly lifed-backup.sh, packaging/
                 (scripts of the lifed deb and rpm)
.goreleaser.yaml life and lifed archives, lifed deb/rpm and image (decision 0050)
docs/            spec, decisions, these docs
docs/brand/      the identity (decision 0125, docs/brand/README.md): build.py draws every icon
                 the builds use, compose.py the banner, hero, diagrams and social preview
docs/screenshots/ the screenshots of the desktop app and the phone layout, light and dark
                 (scripts/screenshots/run.sh; never from a real database)
CHANGELOG.md     what each release changed; its section is the release's text (decision 0069)
```

Parts planned for later milestones are listed in spec section 4.

### Where things go

- A client write goes through `store.DB.Update` and the `store.Tx` methods
  (`PutItem`, `DeleteItem`, `PutCollection`, …). They write the outbox row and
  rebuild links and the search entry in the same transaction; never write the
  `items` table directly.
- A server write goes through `store.DB.ServerUpdate` and the same `Tx` methods:
  there they insert the `changes` row first and give the object its new `rev`.
  `Tx.SetOrigin` records the device and op ID.
- State received from the server is written with `Tx.ApplyItem`,
  `ApplyCollection`, `ApplyDav` and `ApplyDelete`: no outbox row, and the
  object becomes the base for later merges. Only `core/sync` calls them.
- DAV objects are written with `Tx.PutDavObject` and `Tx.DeleteDav` (or
  `DeleteDavObject` by href), on both roles: on the server with a `changes`
  row, on a client with an outbox row (decision 0025). Without an ID,
  `PutDavObject` writes the resource at the href (DAV `PUT`, the importer);
  with one, that object. They parse the raw text with `core/ical`, store it
  unchanged, and rebuild the index columns, search entry and links.
  `Tx.Savepoint` lets a caller undo one write and keep the transaction (the
  importer does this per object).
- To change an iCalendar or vCard object, edit its content lines with
  `ical.ParseLines` and `Node.Set`/`SetProps`: untouched lines keep their
  bytes. Never re-encode an object with `go-ical` or `go-vcard` (D2).
- Merge rules live in `core/merge` as pure functions; `core/sync` and
  `core/editflow` decide what to write.
- Business rules (default notebook, ref resolution, `set`, convert, promote) live
  in `core/items`, not in `cmd/life`, so the apps can reuse them. Their DAV
  counterparts (default collection, ref resolution, `done`, agenda) live in
  `core/dav`, and edit raw text only through `core/davdoc`.
- `cmd/life` only parses arguments, calls `core` and formats output.
- An MCP toolset is a file in `core/mcp` that calls `register` from `init` with
  tools made by `mcp.NewTool`. Tools call the core services (`core/items`,
  `core/search`, `core/dav`) like `cmd/life` does, declare their `Access`, and
  are named `<domain>_<verb>`. An item type gets list, search, get, create,
  update and archive from `items.go` (`listTool`, `searchTool`, …; its own
  list filters come from an input type that embeds `listCommon`, see
  `notes.go`); a tool several toolsets offer is marked `Shared`. A DAV kind
  gets get, create and update from `dav.go` (`davGetTool`, …): fields are
  read with `davdoc.Parse` and written with `davdoc.Apply`, never by building
  iCalendar text. Test them through an in-memory MCP client
  (`connect` in `core/mcp/mcp_test.go`), and check that writes leave an outbox
  row.
- Dragging: a screen sets only the data of a drag. `lib/dragimage.ts` gives
  every drag its picture, at the pointer; in a wide row, mark the part to
  show with `data-drag-image` (decision 0136). WebKitGTK sends a pointer move
  with no button down just after every `dragstart`, and not always a
  `dragend`: test a drag by its drop, in the real app. What
  drops on a tree starts with `startDrag` (`lib/treedrag.ts`).
- Trees: there is one, `components/Tree.svelte` (decision 0138). A screen turns
  its data into rows (`lib/tree.ts`, flat and in order) and says what they
  show and what a move does; folding, keys, the menu and dragging are the
  component's. Never write another: add what is missing to it. Rows are many:
  keep `svelte:element`, `:has()` and gradients out of them, and pass data
  loaded again through `keepSame`.
- The desktop frontend calls `app/services` only through the generated bindings
  (re-exported by `src/lib/api.ts`). Logic that can be a pure function (dates,
  calendar layout, routes, `[[` detection, the phone editor's toolbar, swipe
  thresholds) goes in `src/lib/*.ts` with a test; components stay thin.
  Rendering Markdown is Go's job (`ItemService.Render` and `Preview`), never the
  frontend's.
- Colours, sizes and radii come from the variables at the top of `src/app.css`
  (decision 0098), which hold the light and the dark value: never write a colour
  in a component. Collections and item types take theirs from `src/lib/colors.ts`
  (`collectionColors` for a list of notebooks or calendars, `typeColor`).
  Before writing a new chip, count, tab bar, segmented control, switch,
  property list, titled section, popover, banner or empty state, use the one in
  `src/components/ui/`. Dev builds (any `--mode` but `production`, so
  `wails3 task dev` too) show them all at `#/ui` (`--open ui`), in both
  themes; production builds leave that page out.
- Ask the user with `confirmDialog` (`src/lib/state.svelte.ts`), never
  `window.confirm`, `alert` or `prompt`: it shows `ConfirmDialog` in the app's
  theme. Pass `danger: true` and a verb ("Delete") for anything that loses
  data. A new modal dialog is built on `Dialog.svelte` (decision 0045).
- One frontend, two layouts: `app.mobile` (from `Settings.platform`, decision
  0034) picks the phone shell and puts the `mobile` class on `<html>`. Screens
  keep one markup and adapt with `:global(html.mobile)` rules; they branch in
  markup only where the phone does something else (the plain editor, the
  Details sheet, the agenda). Hide what a device cannot do from
  `Settings.platform` (`external_editor`, `open_files`), not from the layout.
- On the phone, the web view can be inspected from the computer: with the app
  open, `adb forward tcp:9333 localabstract:$(adb shell cat /proc/net/unix |
  grep -o 'webview_devtools_remote_[0-9]*' | head -1)`, then
  `http://127.0.0.1:9333/json` lists the page for Chrome's DevTools (debug
  builds). Some phones (Xiaomi) return a black `adb screencap`; DevTools'
  `Page.captureScreenshot` works.

## Rules

These are also in `CLAUDE.md`, and the first three are enforced by tests or CI.

- `core/` never imports `server/`, `cmd/` or `app/` (`core/arch_test.go`).
- `app/services` wraps `core` and adds no business logic. It never imports Wails, so it
  builds without cgo and `go test ./...` covers it; its tests may use `server/api` to sync
  against a real server.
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
   `attachments`, `links`, `search_fts`, `conflicts`) must go into **both**
   directories with identical SQL. `TestSharedSchemaIdentical` fails otherwise.
3. Never edit a migration that has been committed. Add a new one instead.
4. Update the SQL in spec section 6 in the same commit.
5. Tests that check the schema version use `store.LatestVersion(role)`, so they
   need no change. Add a test that migrates a database of the previous version
   (see `TestMigration0002OnM0Database`; `firstMigrations` in
   `core/store/migrate_test.go` gives the set cut after any version).
6. SQLite cannot change a `CHECK` constraint (a new item type) in place: rebuild
   the table. Create `<table>_new` with the same columns in the same order, copy
   the rows, drop the old table, rename the new one, and create its indexes again
   (migration 0007, decision 0112; again in client 0011 and server 0009 for the
   website types, decision 0127). This works inside the runner's transaction
   with foreign keys on, as long as no table references the rebuilt one.
7. A table one role has alone (client: `outbox`, `bases`, `sync_state`,
   `settings`, `browser_targets`, `browser_pairs`, `bookmark_state`; server: `feed_state`) is named in
   `clientOnly` or `serverOnly` in `core/store/store_test.go`, its automatic indexes in
   `TestSharedSchemaIdentical`. Client and server numbering need not match
   (client 0008 has no server twin, so the shared `feed_entries` is client 0009 and
   server 0008).

To inspect a database, use any SQLite shell, for example
`sqlite3 ~/.local/share/life/life.db .schema`.

## Tests

- Tests are table-driven. Each validation rule, merge case and bug fix gets a row.
- Store tests use real database files in `t.TempDir()`, never `:memory:`. Opening
  `:memory:` is rejected.
- Code that depends on the platform takes `GOOS` and an environment function as
  parameters, so every platform can be tested on any host (see
  `core/config/paths.go`). A test that loads config over real `t.TempDir()`
  folders passes `runtime.GOOS`, not a fixed `"linux"`, and sets
  `APPDATA`/`LOCALAPPDATA` next to the XDG variables: a fixed GOOS refuses
  the `C:\` folders on Windows. Checks of Unix file modes or symlinks are
  skipped on Windows. GitHub's `ci` runs the tests on Linux and Windows (not
  macOS: no runner).
- Commands are tested in-process. `cmd/life` tests build an `env` with their own
  stdin, stdout, stderr and environment (a temporary `HOME` and XDG directories),
  see `newCLI` in `cmd/life/main_test.go`. `cmd/lifed` uses `run(...)`.
- Network shares are tested in-process: WebDAV against `golang.org/x/net/webdav`,
  SFTP against `pkg/sftp`'s server behind an in-process SSH server. SMB has no Go
  server, so `TestSMB` in `core/shares` runs only when `LIFE_TEST_SMB_URL`
  (`smb://me@127.0.0.1:14450/backup/life`, an empty folder) and
  `LIFE_TEST_SMB_PASSWORD` are set, for example against a Samba container
  (Debian with `samba`, a user added with `smbpasswd -a`, port 445 published).
- No test needs a real editor. The test binary itself acts as the editor when
  `LIFE_FAKE_EDITOR=1` is set (see `TestMain` in `cmd/life` and `core/editflow`),
  so editor tests run on every platform. With `LIFE_RUN_MAIN=1` it acts as `life`,
  which the killed-edit test (`TestRecoverKilledEdit`) uses to kill a real process.
- Golden files: `core/render/testdata/*.md` render to the `.html` next to them; after an
  intended change, rewrite them with `go test ./core/render -update` and review the diff.
- The browser extension's pure parts (`extension/src/sync.js`) are tested with
  `node --test extension/src/*.test.js` (`task test` and CI run it; Node 22 no longer takes a folder). The rest of browser sync
  is tested in Go: `core/browsersync` runs whole syncs against a fake browser that
  applies the changes as the extension does. A real browser is checked by hand: a
  throwaway profile (`--user-data-dir` under a temporary `HOME`) with
  `--load-extension`, and the host manifest's program a script that sets `LIFE_DB`
  to a scratch database.
- Frontend tests (Vitest) run with `TZ=Europe/Brussels` (set in `vite.config.ts`) so
  calendar layout is tested across DST changes. Components have no unit tests:
  `svelte-check` types them against the bindings, and behaviour lives in
  `app/services` (Go tests) and `src/lib` (Vitest). What only a person can check
  in the running app (windows, dialogs, paste and drop) is in
  [desktop-checklist.md](desktop-checklist.md); on Android (the lifecycle, the
  background job, gestures, the file picker, the week offline) in
  [android-checklist.md](android-checklist.md).
- `app/locales` checks the translations: every language has English's keys,
  plural forms and placeholders; every key is used in the code (`t('…')`, `T("…")`,
  `fail(…)`, or a `// i18n: prefix.*` comment for keys the code builds) and every
  key used exists; the files are in their sorted form (`task i18n:fmt`). A new text
  in the apps needs its key in every `app/locales/*.json`; see
  [translating.md](translating.md).
- `core/site` builds real Hugo sites in `TestHugoBuild` and `TestHugoDomainsBuild`
  (minimal themes made by the tests; the second checks the generated menu, `params.content`
  and config merging of a site per section), and `app/services` builds and previews
  sites in `TestSiteBuildAndServe` and `TestSiteDomains`, when `hugo` is on `PATH`;
  they skip otherwise, so install Hugo to run them.
- Golden files: `core/doc/testdata/*.md` hold the expected Life Markdown. After an
  intended rendering change, rewrite them with `go test ./core/doc -update` and
  review the diff.
- Sync is tested against the **real** server: `internal/synctest` runs
  `server/api` and several clients in one process, through an in-memory HTTP
  transport that can lose requests or answers. `core/` may not import `server/`,
  so these tests live outside `core/`. Scenario tests (`scenario_test.go`) cover
  each rule of spec sections 8 and 9, `attach_test.go` the attachment rules
  (upload before push, the `blob` reject, download, re-upload after a restore,
  a delete that removes the bytes everywhere),
  and `offline_test.go` M6's week offline (`TestLongOffline`: a phone offline
  for seven days of changes on both sides, failed syncs that leave its outbox
  alone, one reconnect, then the conflicts resolved as the Conflicts screen
  does); `cmd/life/sync_test.go` covers the CLI against a TLS test server.
- The sync simulation (`TestSimulation`) has clients make random edits and
  sync at random moments, and sometimes attach files; a fifth of the operations are on events (by the
  clients, and by a phone writing over `/dav/`). After every sync it checks that no pending local edit
  was lost (stored on the server, merged, recorded as a conflict, or in a
  conflict copy), and at the end that all clients match the server. Each run
  uses a new seed and logs it; replay a failure with `LIFE_SIM_SEED=<seed>`.
  Sizes: 5 × 300 operations by default, 5 × 60 under `-race`,
  5 × 10,000 with `LIFE_SIM_FULL=1` (`task sim`, nightly CI).
- The merge code has fuzz tests (`FuzzLCSMatch`, `FuzzText`, `FuzzDav`) and
  rapid property tests that check no local change is lost. Run fuzzing with
  `task fuzz` (also runs `FuzzParse` and `FuzzLines`); a failing input is saved in the
  package's `testdata/fuzz/`, and
  committing it makes it a regular test case.
- `core/ical` has the recurrence table (`recur_test.go`), whose expected
  instances are worked out by hand (DST changes, VTIMEZONE, Windows and vendor
  TZIDs, overrides, RDATE periods, floating and all-day times), the RFC 4791
  §9.9 time-range table (`match_test.go`), and `TestIndexBoundsAreConservative`,
  which checks that the SQL pre-filter never drops an object the exact check
  matches. `FuzzParse` fuzzes the parser and expansion; its saved crashers are
  in `core/ical/testdata/fuzz/`.
- `server/dav` is tested over HTTP with `httptest` (`dav_test.go`), and with
  client sessions replayed from `server/dav/testdata/sessions/*.txt`
  (`TestClientSessions`). The format is described in `replay_test.go`;
  [dav-compat.md](dav-compat.md) explains how to record a session from a real
  client.
- `.ics` and `.vcf` files are marked `-text` in `.gitattributes`, so git never
  changes their line endings: tests compare them byte for byte.
- The OS keyring is replaced by `sync.MockKeyring()` in tests.
- Property tests use [rapid](https://pkg.go.dev/pgregory.net/rapid) with the
  generators in `core/internal/itemgen`: render → parse → render
  (`core/doc`), convert and back (`core/items`), and export → import → export
  (`core/exportfmt`, the M1 round-trip guarantee). Run more cases with
  `-rapid.checks=10000`. Under `-race` the export test runs 20 cases (pure-Go
  SQLite is about ten times slower there); every run uses a new seed. A failing
  case is saved in `testdata/rapid/` (ignored by git) and printed with the flag
  that replays it.

## CI

| Workflow | Runs |
| --- | --- |
| `.forgejo/workflows/ci.yml` (main) | `test` on the `ci` runner: gofmt, tidy check, vet, `go test -race` on linux/amd64. `cross` on the `build` runner: vet, link all tests and build for linux/amd64, linux/arm64, darwin/arm64, windows/amd64 without cgo, and vet and link (no build) for android/arm64. `frontend` on the `ci` runner: `npm ci`, `svelte-check`, Vitest, `vite build` in `app/wails/frontend`, and `node --test` of the browser extension. `app` on the `ci` runner: installs gcc, pkg-config and the GTK 4 and WebKitGTK 6 dev packages with `apt-get` (the runner must allow it, as root or with sudo), checks that `frontend/bindings` match what `wails3 generate bindings` makes, builds the frontend, then `go vet`, `go test` and a production build of `app/wails` |
| `.github/workflows/ci.yml` | On every push of a branch other than `master` to GitHub, and called by `release.yml` (so on `master` it runs once, inside the edge build, which waits for it): `go test -race` natively on linux/amd64, linux/arm64 and windows/amd64; `svelte-check`, Vitest and the browser extension's `node --test`; `release-tooling`: shellcheck of the release and install scripts, `scripts/release/version_test.sh`, `scripts/release/notes_test.sh`, `scripts/release/check_test.sh`, that no two decisions share a number, `goreleaser check` |
| `.github/workflows/release.yml` | A `v*.*.*` tag: the release (next section). By hand (Actions → release → Run workflow): a dry run whose files stay as workflow artifacts |
| `.github/workflows/edge.yml` | Every push to `master` (not docs- or website-only): `release.yml` in edge mode, which replaces the `edge` pre-release and `ghcr.io/alexandrelamberty/lifed:edge` |
| `.github/workflows/pages.yml` | A push to `master` that changes `website/`, `docs/` or `CHANGELOG.md`, or by hand: builds the website and publishes it on GitHub Pages (life.alexandrelamberty.com; Settings → Pages must use GitHub Actions) |
| `.github/dependabot.yml` | Weekly updates of the pinned actions, the Go modules (both `go.mod`) and the npm packages of the app and the website, one grouped pull request each |
| `.forgejo/workflows/nightly.yml` | Every night (and on demand): 10 minutes of fuzzing per fuzz target (`core/merge`, `core/ical`), and the sync simulation at 5 × 10,000 operations |

See [decision 0006](decisions/0006-ci.md). Actions in `.github/workflows` are
pinned by commit (the tag is in a comment); Dependabot moves the pins.

## Releases

Releases are built on GitHub, which has the Windows and arm64 runners the
desktop app needs (no macOS build: GitHub often had no macOS runner free) ([decision 0050](decisions/0050-releases.md)). One version
covers the whole suite: server and clients speak one sync API.

**Versions follow the roadmap** (the Life Suite project, [decision
0069](decisions/0069-release-process.md)), one minor version per theme. Every
version goes through the same steps ([decision
0140](decisions/0140-one-way-to-release.md)):

1. **Build it on branches named `vX.Y-name`.** The name matters: the version
   cannot be tagged while such a branch is not merged. A branch is merged into
   `master` once and then deleted; more work, or a fix, takes a new branch.
   Every push to `master` makes an edge build.
2. **Write its section** in `CHANGELOG.md`, for users, headed
   `## vX.Y.0 — <theme> (unreleased)`. It becomes the text of the GitHub release
   (`scripts/release/notes.sh`). Say there what must be updated first.
3. **Tag a pre-release** on `master`:

   ```sh
   scripts/release/release.sh v0.12.0-rc.1      # or: task release -- v0.12.0-rc.1
   ```

4. **Try it**: install it on the server first, then the desktop, tablet and
   phone, and go through the version's checks. A fix goes into `master` and the
   next pre-release, `rc.2`.
5. **Release it**: replace `(unreleased)` with the date, `(YYYY-MM-DD)`, commit,
   and run `release.sh v0.12.0`. Nothing but docs may change after the last
   pre-release, so what is released is what was tried.

A fix for the version that is out is `vX.Y.1`, with its own section; it may skip
the pre-release. It is tagged on `master` too, so it comes before the next
version's work is merged there; after that the fix ships with the next version.

`release.sh` is the only way a version is tagged. It fetches, checks, shows what
it will tag, the newer branches that are not in it and the merged ones to
delete, asks, and pushes the tag and `master` together to GitHub, then to the
other remotes (Forgejo). With `--check` it stops before asking, with `--yes` it
does not ask. It refuses (`scripts/release/check.sh`):

- a commit that is not on `master`, uncommitted changes, or a `master` behind
  GitHub's;
- a version that does not follow the last one, a pre-release out of order or with
  nothing new, and a tag that exists;
- a `vX.Y-…` branch that is not merged;
- a `vX.Y.0` without a pre-release, or with more than docs changed since the last;
- a missing changelog section, or a heading with the wrong `(unreleased)` or date;
- a version that only ever had pre-releases, unless the section of the version
  that ships it names it.

The release build runs the same check first, so a tag made by hand that breaks a
rule builds nothing. A published version tag is never moved or used again: a bad
pre-release is followed by the next one.

Edge builds are named after the next version: `0.5.0-edge.N` after `v0.4.0`,
`0.5.0-rc.1.edge.N` after `v0.5.0-rc.1`, so they sort between the tags (semver,
dpkg, rpm). For a build outside CI (a device, a local package), take the same
fields with `dev` in place of `edge`:

```sh
set -a; eval "$(scripts/release/version.sh dev)"; set +a   # VERSION, LIFE_VERSION_* for the build
```

`release.yml` then runs, each job after `ci.yml` passed:

| Job | Does |
| --- | --- |
| `version` | On a tag, `scripts/release/check.sh --ci <tag>`, which stops an incoherent one; then `scripts/release/version.sh <tag>`: the version for every other job (`VERSION`, the Android version code) |
| `cli-server` | GoReleaser (`.goreleaser.yaml`): `life` and `lifed` archives for linux, darwin, windows × amd64, arm64; the `lifed` `.deb` and `.rpm` (`deploy/packaging/`); the multi-arch image to ghcr.io; a draft GitHub release whose text is the version's section of `CHANGELOG.md` |
| `desktop` | On ubuntu-24.04, ubuntu-24.04-arm and windows-latest: `scripts/release/desktop.sh`, which writes the version into the packaging files (`stamp.sh`) and runs the Wails package tasks |
| `android` | `wails3 task phone:release`, signed with the key from the repository secrets; prints the certificate's SHA-256 |
| `publish` | Adds `install.sh` and `install.ps1` (with the tag as their default version), writes `SHA256SUMS`, records build provenance for every file and the image, uploads everything and publishes the draft |
| `smoke` | On Linux (amd64, arm64) and Windows: installs `life` and `lifed` with the published scripts and checks their version |

A tag with a suffix (`-rc.1`, `-beta.2`) makes a pre-release: `releases/latest`
and the image's `latest` tag stay on the last real release. If a job fails, the
draft stays unpublished. When the runner was at fault, re-run the failed jobs.
Otherwise delete the draft, fix it on `master` and tag the next pre-release; for a
`vX.Y.0` that was never published, delete its tag on every remote first, and tag it
again after that pre-release.

Every file name is free of the version (`life_linux_amd64.tar.gz`), so
`releases/latest/download/<name>` always works once there is a full release;
a release's own text (the footer in `.goreleaser.yaml`) names its tag,
`releases/download/<tag>/install.sh`, as "latest" skips pre-releases; the workflow's own artifacts
(between jobs) carry the version. The Android version code is
10 × the commits on `HEAD`, + 2 for a release, + 1 for a pre-release, + 0 for an
edge build: it grows along `master`, so every build installs over the ones
before it. The checkout must have the full history (`fetch-depth: 0`).

**Secrets** (Settings → Secrets and variables → Actions), for the APK. Use the
key that signed the app on your devices, or Android refuses the update:

```sh
base64 -w0 path/to/release.keystore | gh secret set ANDROID_KEYSTORE_BASE64
gh secret set ANDROID_KEYSTORE_PASSWORD
gh secret set ANDROID_KEY_ALIAS
gh secret set ANDROID_KEY_PASSWORD
```

A dry run without them signs the APK with a throwaway key; a release fails.
The image goes to ghcr.io with the workflow's own token; after the first
release, make the package public (the repository's Packages → lifed → Package
settings) so `docker pull` works without logging in.

**Try it locally.** `goreleaser release --snapshot --clean` (with the variables
of `version.sh` exported) builds the `life` and `lifed` files and images into
`dist/` without publishing; `scripts/release/desktop.sh <dir>` builds the
desktop packages of the machine it runs on (it stamps the packaging files:
`git checkout -- app/wails/build` afterwards). `scripts/install.sh` installs
from a folder of such files with `LIFE_INSTALL_BASE=file:///path` (add a
`SHA256SUMS`: `sha256sum -- * > SHA256SUMS`).

## Changing the spec

The repository copy of `docs/SPEC.md` is the master version.

- If an implementation choice changes or fills in the spec, update `SPEC.md` in
  the same commit.
- Add a note `docs/decisions/NNNN-short-title.md` with the date, milestone and
  affected sections, a **Decision** section, and a **Why** or **Consequences**
  section. Take the number after the highest one on any branch; CI refuses two
  decisions with the same number.

## Milestones

Work happens one milestone at a time (spec section 17). For each one:

1. Read the sections that milestone needs (the table in section 17), then plan the
   files, order and tests.
2. Build it.
3. It is finished when its "Done when" criteria pass.
4. Then update "Current milestone" in `CLAUDE.md` and the status table below.

| Milestone | Content | State |
| --- | --- | --- |
| M0 Foundations | Data model, SQLite store and migrations, config loading, CI | **done** |
| M1 CLI with local items | Item commands, editor flow, search, links, export/import | **built**; in daily use until the two-week check |
| M2 Server and item sync | `lifed` sync API, pairing, merging; mobile spike | **done** (mobile spike: go for Wails on Android, [decision 0019](decisions/0019-mobile-spike.md)) |
| M3 DAV in the server | CalDAV/CardDAV, Radicale importer | **done** (real data imported with no rejects; DAVx⁵ and Thunderbird pass, [decision 0024](decisions/0024-dav-client-matrix.md)) |
| M4 CLI for calendar, tasks, journal, contacts; cut-over | DAV in `/api/sync`, `life cal/task/journal/contact`, `lifed check/backup/restore/export`, `deploy/` | **built**; cut-over and four-week check pending ([docs/cutover.md](cutover.md)) |
| M5 Desktop app | `core/client`, `core/render`, `app/services`, `life-desktop` (Wails v3, Svelte 5) | **built**; in daily use until the check (CLI and desktop on one database), see [docs/desktop-checklist.md](desktop-checklist.md) |
| M6 Android app | `life-android` (same frontend and services), sync that follows the phone's lifecycle | **built**; the week offline on the phone is next, see [docs/android-checklist.md](android-checklist.md) ([decision 0034](decisions/0034-android-app.md)) |

