# 0122 — A feed is edited in Manage feeds only

2026-12-19 · v0.10.0 (bookmarks and feeds) · Spec section 12 · Builds on 0117, 0118

## Context

A feed is an item (type `feed`), so the generic items screen could show it:
the Feeds screen's *Edit feed* went to `#/items/feed?id=…`, and a notebook
holding feeds listed them there too. That screen is the one for documents:
a tree of categories, a text area, and a Details column of raw properties
(kind, refresh in minutes, open, muted, hide) with no checks of their own.
It looked like an older version of the app and changed the tree view the
user had in Feeds.

Everything a feed has is set in *Manage feeds* (decision 0118): fetch
interval, open in, hide rules, rename, move, mute, unsubscribe, a new
address.

## Decision

- `itemHref('feed', id)` is `#/feeds/manage?feed=<id>`: the feed's settings
  row, open. Search, the palette, links and `--open` follow it.
- `#/items/feed`, with any filters, goes to *Manage feeds* (to the feed
  when `id=` or `edit=` names one), as `#/items/bookmark` goes to the
  Bookmarks screen (0119).
- A feed opened from another list (a notebook, All) goes there too.
- The Feeds screen's feed menu loses *Edit feed*: *Feed settings* does it.

## Consequences

- A feed's tags and text are no longer edited in the app; the CLI still
  can (`life feed edit`). Neither is used by the reader.
- Found with it: dialogs that read a `{@const}` after closing it lost
  their answer (Svelte 5 recomputes it from the state set to null), so
  *New folder* and *Rename folder* in Feeds, *Rename* in Manage feeds, the
  Bookmarks prompts, triage's *Other folder* and the menu's prompt did
  nothing. They read the value first now, and a test reads every `.svelte`
  file for the mistake.
