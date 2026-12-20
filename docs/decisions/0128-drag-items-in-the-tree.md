# 0128 — Items are dragged to a category in the tree

2026-12-20 · Spec section 12 · Builds on 0082, 0110

## Context

In the tree view of notes, projects and articles only categories could be
dragged. An item changed category through its menu or its page.

## Decision

- An item row drags. Dropped on a category, or on an item filed in one, it
  gets that category; on *No category* or the empty space, none. When the
  item is in the selection, the whole selection goes.
- Items already there are left alone; a drop that would change nothing is
  not offered. The change is the one *Move to category…* makes (`SetMany`).
- A drag resting on a closed category opens it after 0.7 s, also for a
  dragged category.

## Consequences

- The phone has no dragging; the category menu on the item does it there.
