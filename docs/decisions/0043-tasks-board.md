# 0043 — A board of task lists in the desktop app

2026-12-09 · UI work on the desktop app · Spec section 12

## Context

The Tasks screen was one list of every open task, whatever its task list (a
calendar that takes tasks). The user keeps tasks in several lists (work, home,
errands…) and wants to see them side by side, choose which lists show, and
move a task from one list to another by dragging it.

While building it, moving a task by changing its List in the task form turned
out not to work: `saveDav` called `Dav.SetCollection`, which only changes the
object in memory, after `Dav.Update`, which writes nothing when no field
changed. The task stayed where it was and no outbox row was written. The event
form's Calendar had the same fault.

## Decision

**A board on the desktop.** Tasks shows one column per task list: its colour,
name, count, an "Add a task" field that adds to that list, and the tasks as
cards in the usual order (deadline, priority, summary). The show tabs and the
project menu filter every column. The selected task's form stays beside the
board.

**Drag and drop moves.** A card dragged onto another column moves the task to
that list with `TaskService.Move(id, list)`: the raw object is stored as it is
in the other collection (`Dav.SaveRaw` with the new slug), which writes the
outbox row; sync already merges where an object lives like a field. Dropped on
its own column, nothing happens. HTML drag and drop, as the attachments panel
already uses. There is no order inside a column: iCalendar has no standard
position, and the board keeps the list's sort.

**Columns are a device setting.** Settings → Tasks lists the task lists with a
checkbox and up/down buttons; `TaskService.SetColumns(ids)` stores the chosen
IDs, in order, in the client's `settings` table (`tasks.columns`, beside the
default collections, decision 0033). Not synced: a phone and a computer may
want different boards. `core/collections` reads it (`TaskColumns`): chosen
lists that were deleted or no longer take tasks are skipped, and with none
left the board shows every task list by name. IDs, not slugs, so a rename
keeps the choice.

**The phone keeps its list.** HTML drag and drop does not work with touch in
the Android WebView and columns do not fit a phone: it shows one list of the
chosen lists' tasks, with swipe to complete, as before.

**The form moves for real.** `saveDav` stores a changed collection with
`Dav.SaveRaw`, so the task form's List and the event form's Calendar move the
object and write its outbox row.

## Consequences

- `TaskService` gains `Move`, `Columns` and `SetColumns`; `core/collections`
  gains `TaskColumns` and `SetTaskColumns`.
- No migration: the `settings` table exists (migration 0005).
- The CLI has no board; `life task list --list` filters by list as before.
