# 0113 — Importing bookmarks from browsers

2026-12-18 · v0.10.0 (bookmarks and feeds), phase B · Spec section 11

## Context

Bookmarks are items (decision 0112). The user wants them to come from the
browser: Firefox and the Chromium family (Chrome, Chromium, Brave, Edge,
Vivaldi), on Linux and Windows.

Each family keeps bookmarks its own way:

- **Firefox** keeps them in `places.sqlite`, an SQLite database that a
  running Firefox holds open in WAL mode. The root folders are named in the
  user's language, and tags are folders under a hidden root.
- **The Chromium family** keeps a JSON file, `Bookmarks`, in each profile
  folder. `Local State` names the profiles.
- **Every browser** exports and imports Netscape HTML, a loose format with
  marks for the toolbar and the other bookmarks.

Browsers also come as packages, Flatpaks and Snaps, each with its own
folders.

## Decision

- **A new package, `core/bookmarks`**, with three readers:
  - `ReadFirefox` copies `places.sqlite` and its `-wal`/`-shm` files to a
    temporary folder and reads the copy with the pure-Go SQLite driver (D10).
    It never opens the browser's own file, so the browser can stay open.
  - `ReadChromium` reads `Bookmarks`.
  - `ReadHTML` reads Netscape HTML.

  `ReadFile` tells the three apart by their first bytes. Firefox's `place:`
  queries and separators are left out. `javascript:` bookmarklets are kept.
- **Roots have one name everywhere**, and a bookmark's category starts with
  its root:
  - `Toolbar`: Firefox's Bookmarks Toolbar, Chromium's Bookmarks bar;
  - `Menu`: Firefox's Bookmarks Menu;
  - `Other`: Other Bookmarks in both;
  - `Mobile`: Mobile Bookmarks in both.

  The roots are found by Firefox's GUIDs and Chromium's keys, not by their
  translated titles. Folders below a root are levels of the category. A `/`
  in a folder name becomes `-`. A category longer than 200 bytes loses its
  deepest levels.
- **HTML** follows what browsers write. A top-level folder marked
  `PERSONAL_TOOLBAR_FOLDER` is `Toolbar`, one marked
  `UNFILED_BOOKMARKS_FOLDER` is `Other`. When either mark is present, the
  file is a browser export and everything else at its top level is `Menu`:
  Firefox writes its menu there, Chrome its other bookmarks. A file with no
  marks keeps its own folders, without a root. `WriteHTML` follows the same
  rules, so its output reads back the same for the three roots. `Mobile` and
  categories without a root come back under `Menu`.
- **Firefox tags become tags.** HTML `TAGS` attributes also become tags, and
  a `<DD>` becomes the item's body.
- **Finding profiles** (`Profiles(Env)`):
  - Firefox: `profiles.ini`. An `[Install…]` section's `Default` beats
    `Default=1`.
  - Chromium family: the profile folders that hold a `Bookmarks` file, named
    by `Local State`; its `last_used` profile is the default.

  The folders searched are the Linux package, XDG, Flatpak and Snap ones,
  and `%APPDATA%`/`%LOCALAPPDATA%` on Windows. A profile reached through a
  symlink is listed once. `Env` carries the home and app-data folders, so
  tests use a fake home and the CLI takes them from its own environment.
- **The default browser** is found with `xdg-settings get
  default-web-browser`, else the `x-scheme-handler/http` entry in
  `mimeapps.list`; on Windows, the http `UserChoice` ProgId in the registry.
  Pure functions map desktop IDs and ProgIds to browser IDs. macOS is not
  searched, since it has no app; a file can be imported by its path.
- **One rule for duplicates, `items.URLKey`.** For http(s) URLs, these do
  not count:
  - the scheme (http and https are the same);
  - a `www.` before the host, and the host's case;
  - a default port;
  - a trailing slash, an empty query or an empty fragment;
  - tracking parameters (`utm_*`, `fbclid`, `gclid`, `msclkid`, `mc_cid`,
    `mc_eid`, `igshid`, `yclid`, `_ga`).

  Other parameters are sorted. The path's case and the fragment count.
  Other schemes are compared as written. `SameURL`, `life bookmark|feed add`
  and the MCP create tools use the same key.
- **Import** (`bookmarks.Import`) plans first, as a pure function with table
  tests. Each bookmark gets one action:
  - `exists`: a bookmark item already has the URL, archived ones included;
  - `duplicate`: the source has it twice, and the first one counts;
  - `failed`: the model refuses it, and the entry says why;
  - `add`.

  Then it writes every addition in one transaction, each with its outbox
  row, into the notebook `bookmarks` (`--notebook`), which is made when
  missing. A bookmark keeps the date its browser added it, as `created` and
  as its ULID's time. An import never changes or removes an item, so running
  it again adds only new URLs.
- **CLI:**
  - `life bookmark browsers` lists the profiles with counts and defaults;
  - `life bookmark import [browser|file]` takes `--profile`, `--notebook`
    and `--dry-run`, and with no source reads the default browser;
  - `life bookmark export [file]` writes HTML.

  A source that is neither a browser nor a file is a usage error (2). A
  browser or profile not found is exit code 3. An unreadable file is a
  validation error (5).

## Why

Reading a copy is the only safe way to read a live Firefox database. The
browser's lock and its WAL file stay untouched, and the copy's WAL brings in
the newest changes.

Fixed root names make a category mean the same in every browser, which
two-way sync (decision 0114) needs: Toolbar is the toolbar wherever the
bookmark goes.

## Consequences

- A real browser profile of about 4,000 bookmarks reads in a third of a
  second, about 5% of it duplicates. Exporting it to HTML and importing that
  file into an empty database gives the same categories and counts.
- An import adds and never updates, so renaming a folder in the browser
  does not move bookmarks that are already imported. Keeping the two in step
  is the job of browser sync (decision 0114).
- `items.SameURL` now treats `http://www.x/` and `https://x` as the same
  URL. That is stricter for `life article add`, which still allows
  duplicates, and for the MCP create tools, which refuse them.
