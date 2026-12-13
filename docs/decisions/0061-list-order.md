# 0061 — Sorting item lists, pinned items on top, and a status filter

2026-12-13 · v0.4.0 (views), phase B · Spec sections 9, 12

## Context

The store sorted a list by last change, creation or title (A to Z), and
`life <type> list --sort` offered those three, but the app's item lists had
no sort at all: always the newest change first. Pinned items were only
marked in the list. Ideas, projects and articles have a status the store
already filtered on, with no menu for it in the app. And "pinned only"
(Today's Pinned) was applied after the query's limit, so a pinned item
older than the 20 most recent items did not show.

## Decision

**Six orders.** `store.ItemSorts`: `updated` (the default) and `created`,
newest first, `title`, A to Z (a memo by its first line, case ignored),
and each the other way round: `updated-asc`, `created-asc`, `title-desc`.
`store.ValidItemSort` checks one for the store, the CLI and the MCP tools,
so they accept the same words.

**Pinned on top.** `ItemFilter.PinnedFirst` puts pinned items first, each
part in the chosen order (`ORDER BY pinned DESC, …`). `Pinned` (only
pinned items) is now a condition of the query, so it comes before the
limit.

**In the app.** Under the filters of an item list, a Sort menu and a pin
button ("Pinned items on top"). The order is in the list's address
(`?sort=title-desc&pinned=top`, so the back button and links keep it) and
remembered per item type on the device (`life.list.<type>.order` in
localStorage; All items has its own): a list opened from the menu shows
the order last chosen for it. Changing the order keeps the selected item.
Ideas, projects and articles get a status menu (read status for articles)
beside the other filters, from the same choices as the properties panel.

**In the CLI.** `life <type> list --sort` takes the six orders, and
`--pinned-first` puts pinned items first. The MCP list tools take the six
orders.

## Why

The order is a way of looking, like the column widths (decision 0060), so
it stays on the device and is not synced. Keeping it in the address as well
makes it part of the list's state the way filters already are.

## Consequences

- The defaults do not change: newest change first, pinned items among the
  others; the CLI's `*` still marks them.
- The phone has the same menu and button above its list.
