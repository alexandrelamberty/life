# 0112 — Bookmarks and feeds as item types

2026-12-18 · v0.10.0 (bookmarks and feeds), phase A · Spec sections 5, 6, 10, 11

## Context

v0.10.0 adds two things to the suite:

- **bookmarks**, imported from the browser and kept in sync with the chosen
  browser, or the system's default one;
- **feeds** (RSS, Atom, JSON Feed, YouTube) to follow.

Both get a screen between Contacts and Files.

A bookmark is a URL with a title, a folder, tags and perhaps notes. A feed
is a URL that someone has to read regularly, and its entries come and go.

## Decision

Plan of the version (approved 2026-12-18):

| Phase | What |
| --- | --- |
| A | The model: item types `bookmark` and `feed`, migration 0007, CLI, MCP (this decision) |
| B | Bookmark import from Firefox, the Chromium family and Netscape HTML; profiles; the default browser (decision 0113) |
| C | The Bookmarks screen on desktop and phone: add, import, export, site icons, share to add on Android (decision 0114) |
| D | Browser sync: a WebExtension for Firefox and Chromium with a native messaging host (the `life` program itself, decision 0115), two-way, the whole bookmark tree (decision 0115) |
| E | Feeds core: parsing, discovery, YouTube, OPML (decision 0116) |
| F | Feed entries: a shared table, synced; read by the server; kept 90 days, starred ones always (decision 0116) |
| G | The Feeds screen, `life feed` entries, MCP (decision 0117) |
| H | Docs, checklists, release |

The user's choices:

- browsers are Firefox and the Chromium family (Chrome, Chromium, Brave,
  Edge, Vivaldi) on Linux and Windows;
- sync is two-way through the extension;
- feeds are read on the server;
- "save for later" makes a bookmark with `read_status: unread`, because
  v0.11 turns articles into the user's own writing (done: decision 0127);
- podcasts, full-text fetching and notifications for new entries are
  *later*.

This decision covers phase A.

- **Two new item types, `bookmark` and `feed`**, not new entities. Being
  items gives them everything items already have: sync, field merges,
  conflict copies, tags, links, full-text search, export, templates, the
  category tree and list view (decisions 0080, 0109, 0110), `life <type> …`
  and the generic MCP tools. A separate entity would need all of that again.
- **Bookmark fields:**
  - `url`: absolute, any scheme, because a browser keeps `file:`, `ftp:`
    and `javascript:` bookmarklets; at most 64 KiB, no control characters;
  - `site`: http(s);
  - `category`: the browser folder as levels, `Toolbar / Dev / Go`;
  - `read_status`: empty, `unread`, `reading` or `read`. Empty is a plain
    bookmark; `unread` puts it on the read-later list.

  `read_status` is used instead of a new `read_later` bool: the meta fields
  have no bool kind, and the reading states already exist for articles, in
  the list filter and the properties panel.
- **Feed fields:**
  - `url`: the feed, http(s) only, because the server fetches it;
  - `kind`: `rss`, `atom`, `json` or `youtube`, empty until known;
  - `site`: http(s);
  - `category`;
  - `refresh`: minutes, 15 to 10080; empty means the server's default.

  A feed's entries are not items (decision 0116).
- **The URL may be empty**, as an article's: a new item is valid before its
  fields are filled in (the editor flow, `NewMeta` defaults). `add <url>`
  always sets one, and the server skips a feed without one.
- **Migration 0007** (client and server, identical) rebuilds `items` with
  the new `CHECK`, because SQLite cannot alter a constraint in place: same
  columns, rows copied, indexes `items_type` and `items_collection` made
  again. Nothing references `items`, so the drop is safe with foreign keys
  on, inside the runner's single transaction.
- **`life bookmark|feed add <url>`** (shared with `life article add`)
  refuses a URL another item of the same type already has, archived ones
  included. `items.SameURL` ignores spaces and a trailing slash; the MCP
  create tools use the same rule. A duplicate is exit code 5. A bookmark and
  a feed may share a URL. Phase B makes the comparison smarter (scheme,
  `www.`, tracking parameters).
- **Bookmarks and feeds are not published** on the website: they are links,
  not documents. `model.Publishable` leaves them out of a new site's
  sections and of the type list in Website settings. The CLI has no
  `publish` for them, the app hides the button, and `ItemService.Publish`
  refuses them. A blogroll page is *later*.
- **MCP toolsets `bookmarks` and `feeds`** with the generic list (filtered
  by category; bookmarks also by `read_status`), search, get, categories,
  create (no duplicate URL), update and archive tools.
- **The app** knows the types (`itemTypes`, `categorized`, field choices for
  `read_status` and `kind`, English and French names). Until phases C and G
  build their screens, bookmarks and feeds open in the generic item list
  (`#/items/bookmark`) and are not in the sidebar.

## Why

Items give bookmarks and feeds sync, merges and search with no protocol
change, and they share the folder model the category tree already has.

Entries are the exception: they are many, written by the server, and mostly
read rather than edited (decision 0116).

## Consequences

- **Server and clients have to be updated together.** A pull that brings an
  item of an unknown type fails on an older client ("unknown item type"),
  and its sync stops until it is updated. An older server refuses such a
  push. The v0.10 Upgrading notes say: the server first, then every device.
- The `items` rebuild copies the table once. On a database of a few
  thousand items it takes well under a second.
- `ItemTypes`, `CategorizedTypes` and the frontend `itemTypes` each have
  two more entries. The generators (`itemgen`) make valid bookmark and feed
  meta, so the property tests cover them.
