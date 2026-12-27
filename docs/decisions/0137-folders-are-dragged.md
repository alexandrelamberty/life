# 0137 — Folders are dragged in every tree

2026-12-20 · Spec section 12 · Builds on 0086, 0118, 0119, 0135

## Context

Categories could be dragged in the tree of notes, projects and articles only.
In Feeds, Bookmarks and Files the folders took drops but did not drag.

## Decision

- A folder drags in all of them. Dropped on another it goes inside, with all
  it holds; on the empty space (in Feeds also *No folder*, in Files the
  share's row) it goes to the top level. A drop that would change nothing, or
  put a folder inside itself, is not offered.
- Feeds and Bookmarks use `ItemService.MoveCategory`, as *Rename…* does;
  Files uses `FileService.Move`, inside one share, which may be another than
  the one shown.
- In Bookmarks the top level is the one shown: a folder under `Toolbar` stays
  under it (decision 0119). The browser roots themselves do not drag.
- Where the target has a folder of that name, a drop asks before merging
  them, in the category trees too: a merge cannot be undone by dragging back.
  Files refuses, as it replaces nothing.
- What is shown follows: a feed or bookmark folder, or a share's folder, that
  is open when it (or one above it) moves stays open at its new place.

## Consequences

- The phone has no dragging; its menus move folders.
