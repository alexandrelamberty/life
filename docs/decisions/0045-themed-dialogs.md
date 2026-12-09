# 0045 — Confirmation dialogs in the app's theme

2026-12-10 · UI work on the desktop and Android app · Spec section 12

## Context

Every confirmation in the app (deleting an item, an event, a task, a journal
entry, a contact, a collection, an attachment or a website file; unpairing;
dropping unsaved changes) used `window.confirm`: a grey box from the web
view, outside the app's theme and colours, with "OK" for a deletion.

## Decision

**`confirmDialog` replaces `window.confirm`.** `confirmDialog({ title,
message, confirm, cancel, danger })` (in `lib/state.svelte.ts`) returns a
promise of the answer. `lib/dialog.ts` holds the queue: one question at a
time, a second waits for the first, a second answer to the same question is
ignored. `App.svelte` shows the current one with `ConfirmDialog.svelte`.

**One dialog frame.** `Dialog.svelte` is the backdrop and the panel in the
theme's colours (`--panel`, `--border`, `--shadow`); `ConfirmDialog` and
`ChooseCollection` use it. While a dialog is open it takes every key (window,
capture phase): the screen behind gets no shortcut, Tab cycles among the
dialog's controls, Escape and a click on the backdrop cancel.

**The buttons say what they do.** "Delete", "Unpair", "Discard", "Drop", not
"OK"; "Keep editing" for unsaved changes. With `danger` the confirm button
is red and the focus starts on Cancel, so a reflex Enter destroys nothing;
without it the focus starts on the confirm button. A deletion of synced data
says that it is deleted on every device at the next sync.

## Consequences

- `window.confirm`, `alert` and `prompt` are not used in the frontend
  (`docs/development.md`).
- The phone shows the same centred dialog, at most 90% of the screen wide.
