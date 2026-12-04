# 0008 — Concurrent changes during an edit (M1)

2026-11-23 · M1 · Spec section 10 (edit flow, step 7)

**Replaced in M2 by [decision 0018](0018-cli-sync-and-edit-merge.md):** the edit is now merged.

## Decision

Until the 3-way merge exists (`core/merge`, M2), `life <type> edit` compares the
item's `updated` and `rev` with the values recorded when the buffer was
rendered. If either moved, the edit is **not saved**: the buffer stays in
`edits/` and the command fails with a message pointing to `life recover`.

## Why

In M1 only another local command (a second terminal, later the desktop app)
can change an item during an edit. Saving would overwrite that change, which
D8 forbids. Keeping the buffer loses nothing. M2 replaces this with the merge
described in step 7.
