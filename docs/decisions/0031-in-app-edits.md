# 0031 — In-app edits use edit buffers; buffers record their owner

2026-12-06 · M5 · Spec sections 10, 12

## Decision

### The desktop editor writes an edit buffer

When the app opens an item, event, task, journal entry or contact in its own
editor, `editflow` renders the same Life Markdown document as for `$EDITOR`
into the same buffer and sidecar in `edits/` (`Begin`, `BeginNew`,
`BeginDav`, `BeginNewDav`). While the user types, the app writes the text to
the buffer (`Keep`). Saving calls `Submit`, which runs the edit flow's steps
5–8 unchanged: parsing and validation, restoring read-only keys, the 3-way
merge with changes that arrived meanwhile, and one transaction with the
outbox row. Differences from the external editor:

- A validation error is returned to the app, which shows it next to the
  text; the buffer keeps the submitted text without a `# life:` block.
- Text equal to what was rendered is "no changes"; empty text cancels. Both
  delete the buffer, as a successful save does.

The structured editors of the app (property panel, event form, task check
box) do not use buffers: they change single fields through `items` and `dav`
services, like `life <type> set` and `life task done`.

### Change detection compares the rendering

An item counts as changed during an edit when its `rev` or `updated`
differs from the sidecar, or (new) when rendering it now gives a text other
than the buffer's base. `updated` alone misses a save in the same
millisecond, or one after the clock went back (it is never earlier than
`created`); with the CLI and the app on one database that window is real,
and the edit would silently overwrite the other change. The rendering
comparison is exact. DAV objects already compared their raw text.

### Buffers record their owner

The sidecar has a new `owner` (process ID and program name). `life recover`
lists a buffer whose owner still runs as `open in <program> (pid N)` and
refuses to apply, resume or discard it; when the owner is gone, the buffer
is a leftover as before and the process that takes it over becomes its
owner. Buffers written before this change have no owner and count as
leftovers.

## Why

The app and the CLI share a database and an `edits/` directory (section 12).
Using the buffers gives the app's editor crash safety and the merge rules of
section 9 for free, and one save path for every editor. Without an owner,
`life recover` run while the app has an edit open would offer to apply or
discard text the user is still typing. A reused process ID after a crash can
keep a buffer marked as in use until that unrelated process ends; `life
recover` shows the program and PID, so the user can tell.
