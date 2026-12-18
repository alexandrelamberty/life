# 0116 — Reading feeds

2026-12-18 · v0.10.0 (bookmarks and feeds), phase E · Spec section 11

## Context

Feeds are items (decision 0112): a URL, its kind, its site, a category.
Phase E reads them: the formats, finding a site's feed, YouTube, and OPML,
the file feed readers exchange their subscriptions in. Entries, which the
server reads and every device syncs, are phase F.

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

## Why

- Discovery in `add` makes the common case one step: people know a site's
  address, rarely its feed's.
- Keeping the fetch and its validators in `core/feeds` lets the server's
  refresh job be a loop over it, and lets the CLI and tests use the same
  code.

## Consequences

- `life feed add <site>` reads the network; `--no-fetch` and the offline
  warning keep it usable without one.
- The YouTube consent cookie and markup patterns may need care if YouTube
  changes its pages; the channel and playlist mappings do not depend on
  them.
