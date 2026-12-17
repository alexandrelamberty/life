# 0109 — The category tree redesigned: a Categories panel

2026-12-17 · v0.9.0 (redesign), phase K · Spec section 12 · builds on decisions 0081, 0082 and 0099

*Amended by [decision 0110](0110-category-tree-as-a-view-of-the-list.md): the tree is a view of the
list, with its header and filters, and shows the items under their categories.*

## Context

The tree view of Notes, Projects and Articles (decision 0082) showed the
categories with their items under them, "empty" written beside a category
made on this device, and a right-click menu. The redesign's mockup
(`docs/mockups/tree-redesign/tree-annotated.png`) draws a panel of
categories alone: counts as pills, empties dimmed or folded away, + and ⋯
on hover, drag to nest, a search that also lists the notes filed in the
matches, a menu with merge and pin to sidebar, and keys for all of it.

## Decision

**Categories only.** The Tree switch shows a *Categories* panel in place of
the list pane: its title with the number of categories, hide empty,
collapse all, new category and back to the list, a *Filter categories*
field, the tree, and a hint line (↑↓ move · ← → fold · Enter its items · F2
rename · drag to nest). Items are no longer rows of the tree; *Show its
items* (Enter, a double-click, a tap on the phone) goes to the list with
that category, its other filters kept. The tree is `lib/categorytree.ts`
(`treeShown`, pure and tested) drawn by `CategoryTree.svelte`.

**Counts.** A category's count is of the items in it and below it, among the
items the list's other filters keep (notebook, tag, status, period,
archived, pinned only; the category and the text filters are the tree's
own). When such a filter applies the panel says so, with *Clear them*. A
category with nothing counted has no pill and is greyed; it is "empty" in
the panel whether it is a category kept on this device (decision 0081) or
one whose items the filters leave out.

**Hide empty** (remembered per type, `localStorage`
`life.list.<type>.hide-empty`) takes the empty categories out of the tree
and folds them into one line, *N empty categories · Show*; Show lists the
highest of them by their whole path, each opening as usual.

**Search.** The filter keeps the categories whose level holds the text
(case ignored), marks it, keeps every level above a match open (whatever
was open before) and shows what is below a match as usual; it says how
many match and lists, under *In notes* (projects, articles), up to eight
items filed in a matching category or below, with their path. Enter shows
the first match's items, ↓ goes into the tree, Escape clears. Hide empty
does not apply while searching.

**Menu and hover.** + on hover makes a subcategory; ⋯ and a right-click
open the menu: New subcategory (N), Rename… (F2), Move to… (M), Merge
into…, Show its items (Enter), Pin to sidebar, Delete… (Del). Merge asks for
a category that exists, not itself nor below it, and is
`ItemService.MoveCategory` onto it (decision 0081 merges into an existing
target). Pin to sidebar saves the filter `category=<path>` under the
category's last level (decision 0099); it is greyed once that filter
exists. Delete is the old Remove (`RemoveCategory`): the items go to the
category above or to none, none is deleted. `ContextMenu` entries take an
optional icon and shortcut text for this.

**Drag** a category onto another to nest it (the target outlined, the
dragged row faded), onto the empty space for the top level; the drop rules
of decision 0082 hold. Dragging items onto a category went with the item
rows: *Actions… → Move to category* does it from the list.

**Keyboard.** The tree is a WAI-ARIA tree (treeitems with level, expanded
and selected, one tab stop): ↑ ↓ move, → opens or goes into a category, ←
closes or goes up, Home, End (`treeMove`, pure); Enter, F2, N, M, Delete,
the menu key or Shift+F10 act on the selected category. `Dialog` now gives
the focus back to what had it when it closes, so the keys keep working
after a rename or a new category.

**The phone** shows the panel without the hint, hover actions, menu or
dragging; a tap shows the category's items.

No service, binding, storage or sync change.

## Consequences

- Items are reached through *Show its items* or the search's *In notes*,
  not by opening categories; the list's category chip stays.
- Counts may grey a category that has items when the list's filters leave
  them out; the panel's line says the filters apply.
- Locale keys `categories.empty`, `categories.select`,
  `categories.menu.new_inside`, `common.remove_ellipsis` and
  `props.archived` went with the old tree.
- Dragging was not checked on Xvfb (WebKit's drag never ends under
  xdotool); it keeps decision 0082's code path.
