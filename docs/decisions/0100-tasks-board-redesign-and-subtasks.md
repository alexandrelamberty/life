# 0100 — Tasks redesigned; subtasks as child tasks

2026-12-17 · v0.9.0 (redesign), phase E · Spec sections 4, 12

## Context

The redesign's Tasks screen (`docs/mockups/tasks-redesign/tasks-annotated.png`,
decision 0098) asks for the following.

- A header with the open count, a Board / List switch and one *New task*
  button.
- Tabs with counts (Open, Due today, Overdue, Upcoming, No date, Done), and
  filters by text, priority and tag.
- Columns with their colour, a count, + and ⋯. Quick add opens at the top of
  a column only when + is pressed.
- Cards that show the priority as a coloured ring and a flag, and the due
  date as a chip with how late the task is, without raw times. A task with
  none of these is one line.
- A placeholder where a dragged card will land.
- Finished tasks folded into "N done this week" under each column.
- A drawer beside the board with priority, the due date with quick picks,
  repeat, tags, subtasks with a progress bar, notes and linked items.

The old board filtered with Open / Due today / Overdue / All. Its cards had
a checkbox, a "P1" chip and the raw due date and time. A task opened in a
form saved with a button.

The user chose subtasks as child tasks (RELATED-TO), not checklists in the
notes. Other CalDAV apps (Tasks.org, Thunderbird, Apple Reminders) read
RELATED-TO.

## Decision

- **A subtask is a VTODO whose `RELATED-TO` (RELTYPE=PARENT, the default)
  names its parent's UID.** `davdoc` already read and wrote it (the
  `parent` key in Life Markdown).
  - `TaskInput.parent` (the parent's ID) makes a new task a subtask, in the
    parent's list unless one is named.
  - `TaskDetail` lists the subtasks (in any list) and names the parent.
  - Task rows carry the tags (CATEGORIES), whether there are notes, and in
    a top-level list, subtask progress (done / all).
- **`TaskFilter.top_level`** (the board and the list) leaves out a subtask
  whose parent is among the listed tasks, and counts it on the parent. It
  reads done tasks too, so the count includes them. A subtask whose parent
  is not listed (another list not shown, deleted) shows on its own. Today
  and the menu's counts still list every task.
- **Subtasks stay put.** Moving a parent to another list leaves its
  subtasks where they are; they still count on it. Deleting a parent keeps
  its subtasks as tasks of their own, and the confirmation says so.
  Completing a parent does not complete its subtasks.
- **The screen reads every task of the shown lists once**
  (`show: all, top_level`). The tabs and their counts are worked out from
  that list (`lib/tasks.ts`):
  - Open: not done.
  - Due today: due today and not late.
  - Overdue: late.
  - Upcoming: due in the next 7 days.
  - No date: open, without a due date.
  - Done: completed or cancelled.

  The filters (every word of the summary, a priority, a tag) apply to the
  tab. The `show` query keeps the tab in the address; the old `all` value
  becomes Open.
- **The board:**
  - Cards: a round check ringed in the priority's colour (P1 danger, P2
    warning, P3 accent), a flag with the priority, the due date ("Nov 8 ·
    5 w late", "· today", "· in 15 d"; the time only as a tooltip),
    subtask progress and a notes mark.
  - Column headers: colour, name, count, + (quick add at the top, Escape
    closes) and ⋯ (new task, hide the column, choose columns).
  - A dragged card shows a dashed *Drop here* in the column it is over.
  - Under the Open tab, tasks completed since the start of the week
    (`app.week_start`) fold into "N done this week", open on a click.
  - A task added under Due today is due today.
- **Board or list** is kept on the device (localStorage `life.tasks.view`).
  The list has one row per task with its list's name. The phone always
  shows the list.
- **The drawer** saves each change at once (`TaskService.Save`). It has:
  - the list (a select, which moves the task), *Open in full* (every field
    as text) and ⋯ (edit as text, delete);
  - the title, edited in place, with a check that completes the task;
  - priority P1–P5 as a segmented control, plus × to clear it. A 6–9 from
    another app shows as it is.
  - the due date and time, with Today, Tomorrow and Next week;
  - the repeat rule, shown but not edited: decision 0026 completes a
    repeating task as a whole, and the rule is changed as text;
  - tags (`TaskInput.tags`; omitted keeps them, empty clears them);
  - subtasks with a progress bar, each with its check, and *Add a subtask*;
  - notes, saved when the field loses focus;
  - "Linked from";
  - the created and updated dates, and Delete.

  With a task selected and the focus outside a field, Space marks it done
  and Enter opens it in full.

## Consequences

- `dav.Task` (core) gained `uid`, `parent`, `categories` and `notes`. The
  CLI's `--json` and the MCP tools have their own shapes and are unchanged.
  The show filter is `dav.Service.Shown`, shared with the app.
- The CLI has no subtask command yet: `life task edit` sets `parent:` (a
  UID) as text.
- Drag and drop between columns could not be checked on the Xvfb test
  display (WebKit drags never end there). It uses the same mechanism as
  before.
