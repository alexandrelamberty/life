# 0099 — The menu: counts, notebooks and saved filters

2026-12-16 · v0.9.0 (redesign), phase B · Spec section 12

## Context

The redesign's menu (`docs/mockups/*/*-annotated.png`, decision 0098) shows
how many items each entry holds, lists the notebooks with their colours, and
has a "Saved filters" section: lists the user named, such as work notes or
everything changed this week. Before this, the menu had no counts, no
notebooks and no saved lists. The item list could filter by notebook, tag,
category, status and archived state, but not by "no category", by when an
item changed, or by pinned items only.

## Decision

- **A saved filter is a list address.** It stores the list's type (`""` for
  all items, an item type, or `board`) and its query string (`notebook=work`,
  `tag=go&period=month`), never a copy of the filter fields. Opening it goes
  to that list (`#/items/<type>?<query>`), and the list shows the filter in
  its own controls, so a saved filter is changed by editing the list and
  saving again. The menu highlights the saved filter the list matches. Two
  addresses are compared by their filtering keys, sorted (`filterQuery`),
  and the view keys are ignored (`id`, `edit`, `sort`, `pinned`).
- **Kept per device**, in `desktop.json` as `saved_filters` (`id`, `name`,
  `type`, `query`), and set as a whole list with
  `SettingsService.SetSavedFilters`: at most 100, a name of up to 80
  characters, a known type, a query that parses. Syncing them between
  devices is *later*.
- **One translation of a list address.** `lib/itemquery.ts` `filterOf`
  turns a type and query into the service's `ItemFilter`; the list and the
  menu's counts both use it, so a count is always the length of the list it
  opens.
- **New list filters.** `ItemFilter` gained `no_category` (items without a
  category; it wins over `category`) and `updated_from`/`updated_before`
  (RFC 3339); its `pinned` (pinned only) is now in the list's controls.
  The list's query keys are `uncategorized=1`, `only=pinned` and
  `period=today|week|month|year`; a period is a calendar period in local
  time, the week starting on `config.toml`'s `week_start`, turned into the
  two times when the list is asked for. The address keeps the period, not the dates, so "this week" stays
  this week.
- **Counts in one call.** `ItemService.Counts(filters)` returns all items
  (not archived, not deleted), each type (whiteboards apart from notes),
  each notebook by slug, open tasks, tasks to do today, contacts, and the
  count of each filter given. The store counts items with one `GROUP BY`
  (`ItemCounts`) and each filter with `COUNT(*)` over the same `WHERE` as the
  list (`CountItems`). The menu asks again, debounced, when the data
  changes.
- **Notebook colours.** A notebook without a colour of its own takes one of
  the palette's eight colours (`collectionColors`, decision 0098), the same
  in the menu and in Settings → Collections. The collection form offers the
  palette as presets beside the colour input. The colour is stored as
  `#RRGGBB` because it syncs to CalDAV and CardDAV clients.
- **The menu** (Sidebar): search, Today with its count, Tasks, Calendar,
  Journal, Contacts, Files; Items (All and each type with counts, + on
  hover); Notebooks (+ makes one); Saved filters (right-click: rename, move
  up or down, delete); and at the bottom the sync state, conflicts and
  settings. The phone keeps its tab bar and More sheet.

## Consequences

- A saved filter of a deleted notebook or tag stays and counts 0; the user
  removes it.
- Counting costs one query per saved filter each time the data changes. With
  the 100-filter cap and a personal database this stays small.
- `PromptDialog` gained `requireChange` (false accepts the proposed text
  unchanged, as when saving a filter under its suggested name).
