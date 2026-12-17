# 0110 — The category tree is a view of the list, with its items

2026-12-17 · v0.9.0 (redesign), before the release · Spec section 12 · amends decision 0109

## Context

Decision 0109 made the Tree switch of Notes, Projects and Articles show a
*Categories* panel: categories only, its own title, its own *Filter
categories* field, and *Show its items* to reach the notes. Trying it, the
user found it a different screen rather than another view of the list: the
header said "Categories" instead of "Notes", the list's filter, chips and
order were gone, and the notes themselves could not be seen in the tree.

## Decision

**One list, two views.** The list pane keeps its header in both views: the
type's name and count, + (new item), the filter field (words and `#tag`),
the chips, the order, pinned on top and *Save this filter*. The List / Tree
switch changes only what is under them. In the tree view the same row also
holds hide empty, collapse all and new category.

**Items in the tree.** The tree shows the list's items, with all its filters
(text and category included) and its order, under their categories: an
opened category shows its lower categories, then its items. Items with no
category (or one the tree does not know) come last under *No category*. A
click opens an item beside the list, Ctrl+click and Shift+click select as
in the list, and a right-click gives the item's menu.

**Filters.** While the list is filtered, categories with nothing kept are
left out (no "N empty categories" line). A text filter opens every category
that holds a match. Counts are of the items kept, the lower levels
included, as before.

**What stays from 0109.** Counts as pills, empties greyed or folded, + and ⋯
on hover, the category menu (new subcategory, rename, move, merge, show its
items, pin to sidebar, delete) with its shortcuts, dragging a category to
nest it, the keyboard, and what is open remembered per type.

**What goes.** The panel's own title, its *Filter categories* field with the
marked matches and the *In notes* list, and the "Counted with the list's
filters" line. Enter on a category now folds it and on an item opens it; a
click or a tap on a category folds it (on the phone too, which now browses
the items in the tree).

## Consequences

- `treeShown` (`lib/categorytree.ts`) returns item rows (`TreeRow.item`) and
  a *No category* row (`key: 'none'`); options `filtered` and `expand`
  replace the category search. `inMatches` and `marks` are gone.
- The tree loads up to 5000 items, as in 0109.
- Eight translation keys of the removed search are gone from `app/locales`.
