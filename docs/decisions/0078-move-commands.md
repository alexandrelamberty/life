# 0078 — Moving events, tasks, journal entries and contacts

2026-12-15 · v0.6.0 (tasks, projects and collections), phase B · Spec sections 5, 11 · builds on decision 0043

## Context

The task board moves a task to another list by dragging it, and the event
and contact forms move one object when their calendar or address book
changes (decision 0043, `Dav.SaveRaw` with a new slug). The CLI had no way
to move anything but `edit` (change `calendar:` in the document), one at a
time. v0.6.0 adds moves in the CLI first, then multi-select and dragging in
the app (phase C), all on one core function.

## Decision

**`dav.Service.Move(objs, slug)`** moves objects of one kind to a collection
of that kind, in one transaction: each keeps its raw text byte for byte,
gets a new `updated` and its outbox row (the server writes its `changes`
row), and one already there is left alone. It returns the objects it moved.
Objects of different kinds, a slug that names no collection of the kind, or
one that does not take the component (an event to a task-only list) are
errors before anything is written. A UID or file name already held in the
target (the store's `ErrUIDConflict`) fails the whole move.

**`life cal|task|journal|contact mv <ref>… --to <slug>`**, one generic
command per kind (journal entries too: they live in calendars like the
rest). Every ref is resolved first, so a ref that matches nothing moves
nothing. The IDs go to stdout, one line each to stderr ("moved …", or
"… is already in …"); `--json` prints the objects. `--to` completes with
the collection slugs.

**The app's `TaskService.Move`** (the board) uses `Move` too, so a drop on
the column a task is in writes nothing.

## Consequences

- A recurring event or task moves as a whole series.
- On the server a move is an update of the object's collection; CalDAV
  clients see it leave one collection and appear in the other.
- Phase C (multi-select, *Move to…*, dragging onto a collection) calls
  `Move` with several objects.
