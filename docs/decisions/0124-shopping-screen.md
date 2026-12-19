# 0124 — A Shopping screen reached from Today

2026-12-19 · v0.10.0 · Spec section 12 · Builds on 0043, 0066

## Context

Today's "n to buy" chip linked to `#shopping`, a route no screen answered,
so a click left an empty page. The shopping lists (0066) were only shown in
Today's Shopping panel, one list or all of them merged, with no way to see
the lists side by side or to move a thing from one list to another.

## Decision

- `#/shopping` is a screen of its own: one column per shopping list (the
  lists chosen in Settings → Tasks, in their order), each with its open
  items sorted by name, a field to add one, and "n bought this week" folded
  at the foot (ticked since the start of the week, untick to bring one
  back). *New shopping list* in the header makes one.
- An item is dragged to another column to move it to that list
  (`TaskService.Move`, the drag data of the Tasks board, 0043); ticking it
  completes it as anywhere else.
- The screen is reached only from Today: the "to buy" chip and a button in
  the Shopping panel's header. The menu has no link to it, and on the phone
  it belongs to the Today tab.
- The columns come from `shoppingColumns` in `lib/shopping.ts`, pure and
  tested: cancelled items are left out, bought ones newest first.

## Consequences

- No new service method: the screen uses `ShoppingLists`, `List`, `Save`,
  `Complete`, `Reopen`, `Move` and `NewShoppingList` of `TaskService`.
- Today's panel stays as it was (one list or all merged); the screen is
  where lists are compared and items moved.
