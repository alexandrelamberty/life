# 0079 — Selecting and moving events, tasks and contacts in the app

2026-12-15 · v0.6.0 (tasks, projects and collections), phase C · Spec section 12 · builds on decisions 0043 and 0078

## Context

Decision 0078 gave the CLI `mv` and the core `dav.Service.Move` (several
objects, one transaction, raw text unchanged). In the app a task moved by
dragging it on the board, an event by changing its calendar in the form, and
an existing contact not at all (the form's address book is shown only for a
new contact). The user chose, for v0.6.0, all three ways to move: CLI,
multi-select with *Move to…*, and dragging onto a collection. The sidebar
lists no collections, so the drop targets are a **chip bar per screen**
(the user's choice over collections in the sidebar).

## Decision

**Services.** `CalendarService.Move`, `ContactService.Move` and
`TaskService.Move` take `(ids, slug)` and return how many moved, all through
`App.moveDav` → `dav.Service.Move`: all or none, one already there left
alone. `TaskService.Move` took one ID and returned the task; the board now
sends its selection.

**Selection** (`lib/move.ts`, pure and tested): Ctrl+click (⌘ on macOS)
adds or removes one, Shift+click selects from the anchor (Ctrl+Shift adds
the range), a plain click opens as before and clears it, Escape clears it.
Ranges follow the screen's order: the contacts list, the board's columns
left to right, events by start. Objects that leave the screen (a search, a
filter, a sync) leave the selection. Selection is desktop only: on the phone
a tap opens, and moving is done from the object.

**Moving.** A `SelectionBar` shows "N selected", *Move to…* (the
collections that take that kind) and Clear. It sits where showing it moves
nothing, or a Shift+click after a Ctrl+click lands on another row: at the
bottom of the contacts list, in the Calendar's chip row (kept at its
height) and in the board's toolbar, no taller than a button. Dragging a selected row drags
the selection, dragging another drags it alone. The drag carries
`application/x-life-move-<kind>` with the IDs, the kind in the type because
a drop target only sees types while dragging (the board's old
`application/x-life-task` goes). The notice says how many moved and how
many were already there.

**Chips** (`CollectionChips`): the Calendar's calendars (with their
colours) and the Contacts' address books, shown when there are two or more.
A click shows that collection alone, again (or All) shows every one; a drop
moves there. The board's columns stay its drop targets.

**One contact.** The contact page's *Address book* is a select that moves
the contact (phone too); the event form's calendar already moves the event.

## Consequences

- Moving a repeating event moves the whole series; dragging one occurrence
  in the week view drags the event.
- The calendar filter is not kept: opening the Calendar shows every
  calendar again.
- No keyboard selection (arrows + Space) yet.
