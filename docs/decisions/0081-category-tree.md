# 0081 — The category tree: rename, move, remove, empty categories

2026-12-15 · v0.6.0 (tasks, projects and collections), phase E · Spec sections 5, 11 · builds on decisions 0041 and 0080

## Context

Notes, projects and articles have a `category`, a path of levels joined by
" / " (decisions 0041, 0080). A category exists only as the value items
carry: there was no way to see the tree, rename a level, or make a category
before filing anything in it. The roadmap's category management (deferred
2026-12-08) asked for a tree with rename, move and delete, and the user
chose (2026-12-15) that empty categories stay local to the device.

## Decision

**No category entity.** A category is still only an item's field. The tree
(`items.CategoryTree`, pure) is built from the counts of `store.Categories`
for one type: each level is a node, levels that differ only in case are one
node named as first seen, children sorted case-insensitively; a node has
`count` (items in exactly it) and `total` (it and below).

**Rename and move rewrite items.** `items.Service.MoveCategory(t, from, to)`
gives every item of type t in `from` or below it the category with `from`'s
levels replaced by `to`'s (`model.RewriteCategory`, case ignored on the
prefix): `Home / Garden / Tools` moved from `Home` to `House` is
`House / Garden / Tools`. Each changed item is saved like an edit (new
`updated`, its outbox row), all in one transaction, so a failure changes
nothing and other devices receive ordinary item changes; two devices that
rename at once meet the usual per-item merge. A target that exists already
is merged into; a target inside `from` is refused; a case-only rename is
allowed. Archived items move too.

**Remove moves items, never deletes them.** `RemoveCategory(t, c, to)` is
the same rewrite with `to` the category above (the CLI's default), another
category (`--to`) or none (`--none`): the lower levels move up with the
items (`Home / Garden` removed from `Home` with `--none` is `Garden`).
Deleting the items of a category is a selection action (phase F), not a
category command.

**Empty categories are local.** `AddCategory` keeps a category no item has
in the client's `settings` table, key `categories.empty.<type>`, a JSON list
of paths; no migration, no sync, the server has none. Moves and removals
rewrite the list too (a removed category's own entry is dropped). The tree
marks a node `empty` when nothing in it or below it has items; an entry
stays after items arrive, so the category is still shown when they leave.

**CLI.** `life note|project|article categories` keeps its flat list;
`categories tree`, `add`, `mv` and `rm` are new, with `--json` on each and
completion of every path in the tree. An unknown category exits 3, an
invalid target 5.

## Consequences

- A rename touches every item in the category: on a slow sync it is many
  outbox rows, each a normal item change.
- An empty category made on the laptop does not show on the phone; giving
  it an item there (or anywhere) makes it appear everywhere.
- The app's tree view and the MCP server do not use these yet (phase F;
  MCP *later*).
