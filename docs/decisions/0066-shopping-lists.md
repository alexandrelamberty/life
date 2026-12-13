# 0066 — Shopping lists on Today, as task lists

2026-12-13 · v0.4.0 (views), phase G · Spec section 12 · extends decision 0043

## Context

The user wants shopping lists on Today, several of them (groceries, the DIY
store…): add what to buy at home, tick it off in the shop, on the phone or
the computer. Three ways to store them were weighed: a Markdown checklist
in an item (ticked as in decision 0054), a new item type, or task lists.

## Decision

**A shopping list is a task list.** A calendar that takes tasks, chosen
on a device as a shopping list; each entry is a task, and ticking it off
completes it. Every entry is a CalDAV object of its own, so a phone ticking
milk while the computer adds bread never conflicts (a checklist in one
body would go through the three-way merge), other CalDAV apps see the
lists, and nothing new is stored or synced: no new type, no migration.

**Chosen per device.** The client's `settings` table keeps the chosen
lists' IDs, in order, under `today.shopping`, as it keeps the board's
columns (decision 0043): `collections.ShoppingLists` and
`SetShoppingLists`, with the same rules (live lists that take tasks, each
once; deleted ones skipped). Not synced: the phone may show the groceries
and the computer the DIY store. A list created with "New shopping list"
(`TaskService.NewShoppingList`) is a task list like any other and syncs.

**On Today.** A Shopping section: a tab per list (the one last opened is
remembered on the device), an input where Enter adds an entry, and the
open entries with a box each; ticked, an entry leaves the list. "+" creates
a list; with none, the section offers to create one or to choose lists in
Settings → Tasks, which lists them with checkboxes and an order, below the
board's columns. Rows are taller on the phone.

**Kept out of the lists of tasks.** The app's lists of every task leave
the shopping lists out: Today's tasks, the board's default columns and the
phone's list when the device chose no columns (`TaskService.List` without
lists, `collections.TaskColumns`). A shopping list chosen as a board
column shows there. The CLI and MCP are unchanged: they do not know which
lists a device's app calls shopping lists, and `life task list --list`
names one.

## Consequences

- Completed entries stay in the list's calendar as completed tasks, as
  other tasks do; `life task list --list groceries --all` shows them.
  Clearing them is *later*.
- Quantities and shops are text in the entry ("2 l milk").
