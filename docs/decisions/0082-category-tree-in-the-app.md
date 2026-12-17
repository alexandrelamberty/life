# 0082 — The category tree and item selection in the app

2026-12-15 · v0.6.0 (tasks, projects and collections), phase F · Spec section 12 · builds on decisions 0079 and 0081

## Context

Decision 0081 gave the core and the CLI a category tree with rename, move,
remove and empty categories. The roadmap asked for it in the app: a List |
Tree switch, a context menu and drag to move, and a multi-selection with an
Actions menu; the phone gets the tree only (user's choice, 2026-12-15).

## Decision

**Tree view.** Notes, Projects and Articles have a List | Tree switch in the
toolbar, remembered per type (`localStorage`, `life.list.<type>.view`). The
tree (`lib/categorytree.ts`, pure and tested; `CategoryTree.svelte`) shows
the categories from `ItemService.CategoryTree(type)`, each with its lower
categories, then its items; items without a category come last under *No
category*. Categories open and close like folders; the open ones are
remembered per type. The list's other filters (notebook, tag, status,
archived) apply; the category filter is hidden, the tree being one.

**Moving in the tree (desktop).** Dragging items onto a category gives them
that category (onto *No category* or the empty space: none); dragging a
category onto another moves it under it with its lower levels
(`MoveCategory`), onto the empty space to the top level. A drop onto itself,
below itself or where it already is is refused while dragging. A right click
on a category offers *New category inside…*, *Rename…* (the last level),
*Move to…* (the whole path), *Select its notes* and *Remove…*, which asks
whether the items go to the category above or to none. A right click on the
empty space offers *New category…*, kept on this device (decision 0081).

**Selection (desktop), both views.** Ctrl+click and Shift+click select items
(`lib/move.ts`, as decision 0079), Escape clears; the selection's bar takes
the sort row's place, at its height, so no row moves. *Actions…* and a right
click on an item offer: move to a category (with suggestions) or out of it,
move to a notebook, add or remove a tag, pin, unpin, archive, unarchive,
delete. Each is one call, `ItemService.SetMany(ids, exprs)` with the `set`
expressions of `life <type> set`, or `DeleteMany(ids)`: one transaction, all
items or none, items left as they were not saved. Delete asks first.

**The phone** shows the switch and the tree to browse and open items; it
has no selection, drag or menu.

## Consequences

- Converting, exporting and printing a selection are *later*.
- The tree loads up to 5000 items of the type with the list's filters; the
  list stays at 500.

The tree view was redrawn by decision 0109: categories only, items reached through *Show its items*.
