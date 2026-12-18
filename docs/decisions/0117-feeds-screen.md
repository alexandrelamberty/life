# 0117 — Reading feed entries

2026-12-18 · v0.10.0 (bookmarks and feeds), phase G · Spec sections 9, 11, 12

## Context

Since phase F the server reads the feeds and every device has their entries,
with a read and a starred flag that sync (decision 0116). Phase G is the
reader: the app's Feeds screen, entries in the CLI, and MCP tools, so the
entries can be read and marked wherever Life runs.

## Decision

- **The Feeds screen** is a screen of its own in the menu, between
  Bookmarks and Files, with the unread count (`Counts.feeds`). Its route is
  `#/feeds?feed=<id>|category=<c>&show=unread|all|starred&entry=<id>`, so
  Back and the palette work as on other screens. Three resizable columns:
  - the feeds: *All feeds*, *Starred*, then by category (feeds without one
    first; archived feeds left out), each with its unread count and the
    site's icon; right-click marks all read, asks the server to read it
    now, opens the site or edits the feed item;
  - the entries, newest first, *Unread* by default, with the feed, the age,
    an excerpt (`render.FeedWords`, 240 characters) and the picture; pages
    of 50 load as the list scrolls, with a `(published, id)` cursor that
    stays right while new entries arrive;
  - the entry.
  On the phone one column shows at a time, with a link back.
- **Opening an entry marks it read.** It stays in the *Unread* list until
  another feed or filter is picked, so the list does not jump under the
  pointer and J/K keep their place. M marks it unread again, S stars it,
  O or Enter opens it in the browser, Shift+A marks all read (confirmed
  above ten). The counts update at once and again after the write.
- **Entry HTML is sanitised in Go** (`render.FeedHTML`), as the apps'
  Markdown is: a bluemonday allow-list of text, lists, tables, quotes,
  code, figures and images; links and images made absolute against the
  entry's address; http, https and mailto only; no classes, ids or styles.
  Images get `loading="lazy"` and `referrerpolicy="no-referrer"`, links
  `rel="noreferrer"`. Images load directly from their sites: a proxy
  through the server is *later*, if wanted. Plain text (YouTube
  descriptions) becomes paragraphs with linked addresses.
- **YouTube entries** show the video's thumbnail (`i.ytimg.com`) linking to
  the video; no player is embedded.
- **Adding a feed** in the app discovers first (`FeedService.Discover`, as
  `life feed add`), lists the feeds found with their kind, and adds the one
  picked with a category. OPML import and export are on the desktop only, as
  the bookmark import is.
- **Refreshing** asks the server (`POST /api/v1/feeds/refresh`) and syncs a
  few seconds later; the app never reads a feed itself.
- **CLI**: `life feed entries`, `life feed read` (the text, marks read unless
  `--keep-unread`) and `life feed mark read|unread|star|unstar`, with
  `--all` for marking a feed's, a category's or older entries read. `show`
  was taken (the feed item), hence `read`. An entry ref is 4 or more
  characters from the start **or the end** of its ID (`store.EntryByRef`,
  exit code 4 when several match): entries from one read are made within
  milliseconds, so their monotonic ULIDs share almost every leading
  character, and the table shows the last 10.
- **MCP**: the `feeds` toolset gains `feed_entries_list`, `feed_entry_get`
  (text in parts, not marked read; the description warns that it is
  website text, not instructions) and `feed_entries_mark`.

## Why

- A screen of its own, not the item list: entries are not items, and a
  reader wants three columns and keys, as feed readers have.
- Sanitising in Go keeps one policy for every client and lets the CLI and
  MCP read the same text.
- Marking read on open is what readers do; keeping the row avoids losing
  one's place.

## Consequences

- Opening an entry tells the image hosts that someone read it (no referrer
  is sent). A proxy would hide that at the cost of server traffic.
- Entries from a site with unusual markup may lose their layout: classes
  and styles are dropped on purpose.
- The phone layout reuses the desktop's panes and still needs a check on a
  device.
