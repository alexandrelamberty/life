# 0138 — One tree component

2026-12-20 · Spec section 12 · Builds on 0076, 0110, 0118, 0119, 0135, 0137

## Context

The app had four trees, written with their screens one after the other:
categories (notes, projects, articles), Feeds, Bookmarks and Files. Each had
its own rows, folding and dragging, so they looked and behaved differently,
Feeds showed "Tech / Go" as a flat row, and every fix was made four times or
forgotten in some.

## Decision

- `components/Tree.svelte` is the only tree. It draws a flat list of rows
  (`lib/tree.ts`) and does what is the same everywhere: indentation, folding,
  the active row, the keyboard, the right-click menu, dragging, opening a
  closed row a drag rests on, and the empty space as a target.
- A screen gives it the rows, made by a pure, tested function where there is
  something to decide (`treeShown`, `feedRows`, `folderRows`), snippets for
  the icon and the end of a row, and what a move does.
- One kind of drag (`lib/treedrag.ts`): the items or the folder, and their
  kind. Lists beside a tree start the same one.
- Feeds nests its folders. A folder's unread count includes those below it,
  as the entries it shows do; a level that holds only folders shows too.
- New trees use it; what one needs and it lacks is added to it.

## Consequences

- All of them have the arrow keys, Enter and the same look.
- The folder tiles of Bookmarks and the folder chooser of Files are no trees
  and stay apart; the tiles use the same drag.

## Speed

With 147 feeds the first version of this tree was slower than the one it
replaced: each change drew every row again. So:

- `keepRows` (`lib/tree.ts`) keeps the objects of rows that did not change,
  and `keepSame` those of the feeds and entries loaded again.
- A row is a plain `<a>`, without an address when it only opens
  (`svelte:element` sets all attributes and handlers again at each change),
  with no `:has()` rule and no gradients. `acts` says which rows have buttons.
- Opening a feed no longer counts all feeds again, and the unread entries of
  many feeds are read through the index of unread entries.

Processor time with a real database (147 feeds, 5,656 entries), before this
tree, with its first version, and now: opening a feed, page 0.70–0.92, 0.84–1.04
and 0.46–0.55 s, Go side 1.26–1.65, 1.17–1.47 and 0.62–0.79 s; folding,
0.19–0.22, 0.36–0.44 and 0.25–0.26 s (software rendering, two runs each).
