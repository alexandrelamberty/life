# 0116 — Reading feeds

2026-12-18 · v0.10.0 (bookmarks and feeds), phases E and F · Spec sections 5, 6, 11, 16

## Context

Feeds are items (decision 0112): a URL, its kind, its site, a category.
Phase E reads them: the formats, finding a site's feed, YouTube, and OPML,
the file feed readers exchange their subscriptions in. Phase F adds the
entries: the server reads the feeds and every device syncs what it found.

## Decision

- **`core/feeds`** holds no state. `Parse` turns a feed into Life's own
  `Feed` and `Entry` types, `Fetch` reads one over HTTP, `Discover` finds
  them, `ReadOPML`/`WriteOPML` and `Import` move subscriptions in and out.
  The CLI uses it now; the server's refresh job (phase F) uses `Fetch`.
- **Parsing is gofeed's** (`github.com/mmcdole/gofeed`, MIT, one more
  dependency of its own): RSS 0.9x, 1.0 and 2.0, Atom 0.3 and 1.0, JSON
  Feed 1.0 and 1.1, with the encodings XML declarations name. Feeds in the
  wild are often broken; a library that has met them for years is worth
  more than a parser of our own. Life keeps its own types, so the library
  can be replaced without touching the rest.
- **Entries** get:
  - a key that stays the same across reads: the id (`guid`), else the
    link, else a hash of the title and date (the text only when neither
    is there, as feeds correct texts);
  - absolute http(s) links, made against the feed's address;
  - the summary and the content as the feed gives them (HTML, cleaned by
    the reader UI when shown);
  - an image (a thumbnail: Media RSS, an image enclosure, JSON Feed's
    `image`);
  - one enclosure that is not an image (a podcast's audio), kept for the
    player that is *later*;
  - a published time (the updated time when there is none).
- **YouTube** gives an Atom feed per channel and playlist
  (`/feeds/videos.xml?channel_id=…`, `?playlist_id=…`). Its entries are
  keyed by video ID (`yt:<id>`) and take the thumbnail and description of
  `media:group`; the feed's kind is `youtube`. A channel or playlist URL
  maps to its feed without reading the page; an `@name` page is read for
  its feed link, or for the channel ID in its markup. The `SOCS=CAI`
  cookie, sent to YouTube only, skips the cookie consent page it shows in
  Europe instead of the channel.
- **Fetch** sends `If-None-Match` and `If-Modified-Since` from the last
  read and reports `304 Not Modified`, the validators for the next read,
  the new address when every redirect was permanent (301, 308: the feed
  moved), `410 Gone` as its own error, and refuses more than 10 MiB.
- **Discovery** (`life feed discover`, `life feed add`): the address itself
  when it is a feed; the YouTube mapping; the page's
  `<link rel="alternate">` feeds in page order (`<base href>` respected,
  comment feeds last, each read to check it, at most eight); else the usual
  addresses (`/feed`, `/rss`, `/feed.xml`, `/rss.xml`, `/atom.xml`,
  `/index.xml`, `/feed.json`). `https://` is added to an address without a
  scheme.
- **`life feed add`** discovers by default and fills in the URL, kind,
  site and the title (unless `--title`). A page with no feed is refused; an
  unreachable site only warns, and the URL is added as given, because the
  CLI works offline and the server reads the feed later. `--no-fetch` skips
  it all. The duplicate check runs on the URL found.
- **New feeds go to the notebook `feeds`**, made when missing, as bookmarks
  go to `bookmarks` (decision 0114): imported, added in the CLI, or
  through `feeds.Save`. `items.NotebookTx` and `Service.SaveIn` now serve
  both.
- **OPML**: an outline with an `xmlUrl` (any case) is a feed; one without
  is a folder, and folders become the category (`Dev / Go`). A feed in no
  folder takes the first path of its `category` attribute (`/News/World`).
  Import adds one item per URL key, as the bookmark import does (decision
  0113), and fetches nothing: each feed's kind is known after its first
  read. Export writes OPML 2.0 with folders from the categories, sorted.

### Entries (phase F)

- **The server reads, devices sync.** A feed's entries come from one reader,
  `lifed`, so devices that sleep or sit offline still find a feed's history,
  each entry exists once, and a phone does no polling. Without a server, feeds
  get no entries.
- **A new entity, `entry`,** in the shared table `feed_entries` (server
  migration 0008, client migration 0009), with a `changes` row per server write
  as for every entity. The key is the feed's own ID for the entry (else its
  link, else a hash of title and date), unique per feed. Older clients skip the
  entity.
- **The server owns the content; devices own two flags.** A device pushes only
  `{id, feed_id, read, starred}` on top of the entry's rev; a `delete` is
  rejected and an unknown entry is `gone`. The merge is per flag against the
  base: a flag the server did not change keeps the local value. Without a base,
  read on either side stays read and starred follows the server.
- **No entry tombstones on clients.** A removed entry is a server tombstone
  (its text cleared), so clients learn of it through the pull; a client then
  drops the row, its base and its outbox. The snapshot sends live entries only,
  and a resync removes local entries the snapshot lacks, even with a pending
  flag change: the server no longer has the entry to change. The usual purge
  removes server tombstones after `retention.tombstone_days`.
- **The reader** (`server/feedreader`) looks once a minute, or when asked, for
  live, non-archived feeds whose next read is due; it reads up to
  `feeds.workers` at a time, outside the database lock, and writes each feed's
  result in one transaction. Reads are conditional (ETag, Last-Modified). After
  a success the next read is `feeds.refresh_minutes` later (60), or the feed's
  own `refresh`; each failure in a row doubles that, at most a day. *410 Gone*
  stops reading until the URL changes; a permanent redirect rewrites the
  item's URL; the first read fills the item's kind and site when empty. The
  per-feed state (`feed_state`) is server-only.
- **Limits.** At most 200 new entries per read; summary and content over their
  limits (64 KiB, 256 KiB) are dropped rather than cut, title cut at 1000
  characters. A feed's first read takes every entry it lists, so a quiet feed
  does not start empty; later reads skip new entries older than
  `feeds.keep_days`. An entry the server removed is never added again.
- **Keeping.** Hourly, the server removes entries whose date and arrival are
  both older than `feeds.keep_days` (90) and that are not starred, and every
  entry of a deleted feed. Starred entries stay until unstarred.
- **Status.** `GET /api/v1/feeds` gives each feed's last read, next read, last
  error and counts; `POST /api/v1/feeds/refresh` makes one or all due now. The
  CLI's `life feed status` and `life feed refresh` use them. `[feeds]` in
  `lifed.toml` turns the reader off and sets the interval, the days kept and the
  workers.

## Why

- Discovery in `add` makes the common case one step: people know a site's
  address, rarely its feed's.
- Keeping the fetch and its validators in `core/feeds` lets the server's
  refresh job be a loop over it, and lets the CLI and tests use the same
  code.
- State-only pushes keep the server the only writer of what a feed said, so
  two devices can never disagree about an entry's text, and the only conflict
  left, two flags, merges without asking.
- Dropping entries on clients instead of keeping tombstones keeps the client
  database small: a busy feed removes hundreds of entries a month.

## Consequences

- `life feed add <site>` reads the network; `--no-fetch` and the offline
  warning keep it usable without one.
- The YouTube consent cookie and markup patterns may need care if YouTube
  changes its pages; the channel and playlist mappings do not depend on
  them.
- The server makes outgoing requests to every address a feed item names,
  local network ones included; anyone who can sync can make it read one.
  That is the same trust a paired device already has.
- Read state for entries removed by the server is lost, as intended: they are
  old and unstarred.
