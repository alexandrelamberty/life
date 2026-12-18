# 0118 — Feeds screen redesign and managing feeds

2026-12-18 · v0.10.0 (bookmarks and feeds), phase G · Spec sections 5, 9, 11, 12

## Context

The Feeds screen of decision 0117 reads well but has nowhere to look after
the feeds themselves: which ones fail, which went quiet, how often each
posts, and per-feed choices such as reading a site on its own page or
dropping its weekly digests. The redesign mockups add views (Today, Read
later), day groups, three layouts, an Original view, and a Manage feeds
page with health, posting rates and bulk actions.

## Decision

- **Views**: *Today* (published since local midnight), *All unread*,
  *Starred* and *Read later*, then the folders (a feed's category). Empty
  folders show too (`ItemService.CategoryTree`), can be made from the
  folder list, renamed (`MoveCategory`) and folded; feeds are dragged onto a
  folder to move them (`ItemService.SetMany` with `category=`).
- **The list** groups entries by local day, each group with *Mark read*;
  Unread / All / Starred pills, newest or oldest first, and a search on
  title and summary (`store.EntryFilter.Query`, `LIKE` with escapes). Rows
  show star, read later and read on hover, and a *paywall* chip for titles
  starting `[$]`. Three layouts, kept per device (`localStorage`): list
  with reader, cards, and the reader alone (the layout switch then sits in
  the reader's bar). The route gains `view=today|later`, `sort=oldest` and
  `q=`: `#/feeds?feed=…|category=…|view=…&show=…&sort=…&q=…&entry=…`.
  A place that was picked keeps `show=unread` when nothing else is left in
  its address, so the phone can tell *All unread* from its menu (`#/feeds`).
- **The reader** shows a reading-progress bar, "n of total", the reading
  time (220 words a minute), a card for the next entry (J), and actions:
  star, read later (L), save as note, bookmark, open, and ⋯.
- **Read later is a bookmark** with `read_status` unread (notebook
  `bookmarks`), not a new entry flag: it syncs already, outlives the entry
  (entries expire after `keep_days`) and shows in Bookmarks. Taking it off
  marks the bookmark read. An entry without an address cannot be saved.
- **Save as note** writes a note in the default notebook: the title, a
  byline, the text as `render.FeedText` gives it, the address at the end,
  and the address as the note's `source`.
- **Original** shows the entry's page in a sandboxed frame on the desktop
  (`sandbox="allow-scripts allow-forms"`, no same-origin, no referrer), with
  a link to the browser for sites that refuse frames. The phone opens the
  browser instead. *Keep* and *full text* (fetching the page for feeds that
  send excerpts) stay *later*.
- **Feed settings** are three new feed meta fields, so they sync with the
  feed item and the CLI can set them:
  - `open`: `reader` (default) or `original`, the view an entry opens in;
  - `muted`: `true` leaves the feed out of *All unread*, *Today*, the menu
    count and `life feed entries`/`mark --all` without a feed named; its
    own entries stay readable from its row. A string, as meta has no bool;
  - `hide`: up to 50 rules of up to 200 characters; a new entry whose title
    contains one (case ignored) arrives read. The server applies them when
    it saves new entries (`feeds.Hidden`), so every device agrees and
    nothing already read changes.
- **Manage feeds** (`#/feeds/manage`, the button at the foot of the feeds
  column) has four cards — healthy; failing (with the last error's HTTP
  code); silent (nothing new in 60 days, with *Review*); unread with the
  oldest's age and *Mark older than 7 days read* — and a sortable table:
  feed and address, folder, unread, posts a week (an 8-week line from the
  entries on the device, `FeedService.Stats`) and the last fetch. A feed
  added less than two days ago without entries counts as new, not silent.
  A row opens its settings: fetch interval, open in, hide rules, rename,
  move, mute, read now, unsubscribe; a failing feed offers *Find new URL*
  (the Add panel, replacing the feed's address with `SetFeed`). Rows can be
  selected for bulk move, mark read, read now, mute and unsubscribe, or
  dragged to a folder.
- **Health comes from the server** (`GET /api/v1/feeds`, as `life feed
  status`): `FeedService.Health` says when it could not be asked (offline,
  not paired) and the failing card shows "—".
- **Adding a feed** is a panel in Manage feeds: discovery lists each feed
  found with its kind, posts a month, last post and latest three titles
  (`Candidate.PerMonth`, `Last`, `Latest`), then a folder and Subscribe.

## Why

- Meta fields, not device settings, because a muted feed or a hide rule
  should hold on every device, the CLI and MCP.
- Hide rules on the server: the reader is the one place that sees each new
  entry once; a client-side filter would differ between devices and miss
  the CLI.
- Read later as a bookmark reuses an existing synced flag and the
  Bookmarks screen rather than adding a fourth entry state.

## Consequences

- A hide rule never touches entries already stored; marking them read is
  a bulk action.
- *Original* depends on the site allowing frames; many do not, hence the
  browser link above the frame.
- Posts a week counts only the entries kept on the device (`keep_days`).
