# 0119 — Bookmarks redesign: library, triage and link checks

2026-12-18 · v0.10.0 (bookmarks and feeds), phase G · Spec sections 5, 7, 11, 12 · Supersedes in part 0114

## Context

Decision 0114 shows bookmarks as the item list of their type
(`#/items/bookmark`). That works for a few hundred links but not for the
thousands a browser import brings in. Imports leave hundreds unfiled in
`Other`, copies of one address pile up, links rot, and there is nowhere to
file them quickly or to act on many at once. The redesign mockups
(`docs/mockups/bookmarks-redesign/`) add a library with views and a folder
tree, three layouts, a bulk bar, a triage screen for the unfiled ones, and
link health.

## Decision

- **Own route.** Bookmarks gets its own screen, as Feeds did (0117):
  `#/bookmarks?view=…|folder=…&exact=1&tag=…&site=…&status=…&added=…&q=…&sort=…&desc=1&open=…`,
  and `#/bookmarks/triage?mode=one|batch&id=…`. The menu and the More sheet
  link there. `#/items/bookmark` without an item redirects to it, keeping
  `add=` (Android's shared links) and `notebook=`. The item view and editor
  (`#/items/bookmark?id=…`, `edit=…`) stay as they are.
- **Views** (`bookmarks.Views`): *All*; *Unsorted* (no category, or one
  directly in the root `Other` or `Mobile`, `bookmarks.Unsorted`);
  *Read later* (`read_status` unread, as in 0118); *Added this week*;
  *Duplicates* (live bookmarks sharing an `items.URLKey`); *Broken links*;
  *Archived* (from the Status filter). Every view except *Archived* leaves
  archived bookmarks out.
- **The library** shows the folder's path as its title and "n bookmarks in
  m folders". It has one search (titles, URLs, notes, `#tags`; a pasted URL
  offers *Add this link*) and filter chips: subfolders on or off (`exact`),
  Tag, Site, Status, Added. It sorts by folder, title, site, date added,
  tags, link or last opened. It pages 200 at a time as it scrolls. There
  are three layouts, kept per device: a table, cards (with the page's
  preview image, else the site icon) and folders (subfolder tiles over the
  folder's own bookmarks). On the desktop a click shows the bookmark in a
  **reader column** of the screen beside the library, under a preview of the
  website, until *Hide the reader* closes it (2026-12-19: it was a toggled
  details column inside the library, with the details in place when off;
  the phone keeps them in place):
  the page's picture and description, URL, read status, note, links, a moved or broken notice
  with *Fix URL*, copies with *Merge*, and *Open*, *Edit*, *Move*,
  *Delete*. Ctrl+click and Shift+click select, and a bar acts on the
  selection: Move (M), Tag (T), Read later (L), Open all (O), Archive (A),
  Delete (Del). Rows drag onto a folder in the tree or onto a folder tile.
  The folder menu has Open, Rename or move (`MoveCategory`), New folder
  inside and Check links.
- **No root folders.** Every browser keeps its bookmarks under root
  folders (`Toolbar`, `Menu`, `Other`, `Mobile`, decision 0113), which say
  nothing about the bookmarks. The library lifts them out of sight: the
  subfolders of `Toolbar`, `Menu` and `Other` show at the top of the tree
  with the categories outside every root, sorted by name, and titles,
  breadcrumbs and triage read `AI › Agents` for `Toolbar / AI / Agents`.
  Two top folders of one name (`Toolbar / Dev`, `Menu / Dev`) show their
  root beside them, faint. A root stays at the end of the tree, holding
  only its own bookmarks, when some sit directly in it. Only the display
  changes: categories keep the root, so imports, exports and browser sync
  are as before. A folder typed in Move, Rename or New folder is matched
  under `Toolbar`, then `Menu`, then `Other`, then as typed; a new one goes
  under the first of them the library has.
- **Mobile is left out.** The phone's own bookmarks (`Mobile`) have little
  use on a computer, so the library leaves them out on a new device: from
  the tree, *All*, the views and their counts, the menu's count, search,
  triage and its suggestions, and duplicates (a copy in `Mobile` does not
  mark one on the bar). They stay in the database, sync, export and open
  from a link (`#/bookmarks?open=<id>`).
- **View options** (⋯ → *View options*) are per device: which roots the
  library shows, and whether the roots shown merge at the top (the
  default) or show as folders, as in the browser. The dialog lists where
  the bookmarks come from: each root with what the browsers call it, the
  folders outside them, and bookmarks with no folder, each with how many
  bookmarks and folders, and what a hidden root leaves out. A change
  applies at once. The options are kept in the client's `settings` table
  (`bookmarks.hidden_roots`, a JSON list, unset meaning `["Mobile"]`;
  `bookmarks.root_folders`), so the CLI and the app on one database share
  them and they do not sync: a phone can show `Mobile` while the computer
  leaves it out. The CLI, the MCP server, export and browser sync ignore
  them.
- **Website preview.** Triage and the details column show the page as a
  small browser window: the site itself, live, laid out 1280 pixels wide
  and scaled down, when it lets another page frame it; otherwise the page's
  picture, else its icon and description. Whether it may be framed is asked
  of the site (`BookmarkService.Framable`: one GET, the body not read;
  `X-Frame-Options`, or a `Content-Security-Policy` with `frame-ancestors`
  but no `*`, says no), once a day at most per address, and only where
  links are checked (desktop, `app.link_checks`). Many large sites refuse
  (GitHub, Google's); they show their picture. The frame runs the page's
  scripts in a sandbox without its own origin, takes no clicks (a click
  opens the page in the browser) and sends no referrer. A button in
  triage's toolbar turns the live page off (pictures only), kept per device.
- **Triage** files the *Unsorted* ones. In *One by one* mode it shows the
  oldest first: the page (its preview), where it came from (`added_via`), a
  bookmark of the same site already filed, a saved copy of the same
  address, and three suggested folders (keys 1–3, F for another) with tags
  to accept. It also lists up to 8 bookmarks still in the queue that fit
  the same folder (`SimilarMax`: same site first, then the same best
  folder), ticked, with *File all*. The actions are File (Enter),
  Read later (L, which keeps the bookmark in the queue, at the end),
  Archive (A), Delete (D) and Skip (S); J/K, O and Ctrl+Z undo. *Batch*
  mode groups the queue by suggested folder, one *File all* per group.
  Suggestions come from the bookmarks already filed (`bookmarks.Index`):
  the site weighs 10, each title word 1, without stop words. Nothing is
  learned or stored.
- **Link checks** run in the desktop app's background, on by default, off
  with `app.link_checks` (Settings → Appearance). Each address
  (`items.URLKey`) is fetched with GET, following up to 10 redirects. It is
  *ok*, *moved* (the first hop a 301 or 308 to another address), *gone*
  (404 or 410), *restricted* (401, 403, 405, 406, 429, 999: the site
  refuses robots, which says nothing of the page), *error* (no answer) or
  *skipped* (not a web address). *Broken* means gone, or no answer twice in
  a row. Never-checked addresses come first, then the oldest; an address
  is checked again after 30 days, or the next day after an error. A run
  takes 40 addresses, two sites at once, one second apart within a site.
  Runs are 30 seconds apart while some are due. The first starts two
  minutes after the app, and the runner waits 10 minutes after a run that
  reached no site (offline: nothing is stored). The same check fetches the
  page's description and `og:image` for the details and the cards. The
  image is fetched only when shown (`/preview/<id>`, at most 1 MiB, kept
  30 days in the state directory's `previews/`). A bookmark shown before
  the background run reached it (a card, a triage card) has its page
  checked at once, four at a time, and triage checks the next three cards
  ahead; otherwise a big library would show no pictures for an hour. A
  bookmark without a picture is answered 404 and not cached, so a later
  check can still bring one. The phone does not check
  (`Platform.link_checks`). `life bookmark check` checks from the CLI.
- **Link state is device-local**: client table `bookmark_state`
  (migration `0010`, no outbox rows), keyed by URL key: status, code, final
  URL, error, failures in a row, description, image, when checked, when
  last opened. Each device checks for itself. What a link answers is not
  data the user wrote, and syncing it would rewrite every bookmark monthly.
- **`added_via`** is a new synced bookmark meta field: `app`, `share`,
  `browser` (browser sync), `cli`, `mcp`, `feed` (Read later and Bookmark in
  Feeds) or `import:<browser>`/`import:file`. Up to 40 characters of
  `[a-z0-9:_-]`. Triage and the details show it. Bookmarks from before have
  none.
- **Merge** keeps the oldest copy (`bookmarks.Merge`). It takes the others'
  tags and links, joins their notes with `---`, keeps the furthest read
  status, takes the others' category and `added_via` when the kept copy
  has none, and deletes the others, all in one transaction
  (`MergeInto`). Only copies of one address merge. *Fix URL* sets a moved
  bookmark's URL to where it now lives.

## Service, CLI

- `BookmarkService`: `Overview()` (view counts, top tags, link-check
  state), `Library(query)` (a page of rows, the total, the folders those
  rows are in), `Detail(id)`, `Triage(id)`, `TriageGroups()`,
  `Opened(ids)`, `Merge(keep, ids)`, `FixURL(id)`, `CheckLinks(query)`,
  `LinkChecks()`; event `bookmarks:checks` while checks run.
- CLI: `life bookmark list --view <view>`, `life bookmark check
  [ref]… [--all] [--category c]` (prints the broken and moved links; JSON
  with `--json`), `life bookmark merge <keep> <ref>…`.

## Phone

One pane at a time: the views and folders, then the library, then a
bookmark's details in place. Triage keeps its actions in a bar at the
bottom: File across, then Read later, Archive, Delete and Skip. There are
no link checks, no drag and no keys. A shared link opens Add bookmark as
before, with `added_via` `share`.

## Consequences

- Decision 0114's list of bookmarks in Items is replaced. Its Add dialog,
  import, export, browser sync and site icons stay. Export, import and
  browser sync move to the library's ⋯ menu.
- `app.link_checks` sends requests to every bookmarked site about once a
  month. A user who does not want that turns it off. Site icons
  (`app.favicons`) are a separate switch.
- Device-local state means each device checks on its own. Two desktops
  each make their own monthly checks.
