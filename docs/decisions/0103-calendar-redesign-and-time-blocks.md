# 0103 — Calendar redesigned; tasks scheduled as time blocks

2026-12-17 · v0.9.0 (redesign), phase F · Spec sections 4, 10, 12

## Context

The redesign's Calendar (`docs/mockups/calendar-redesign/calendar-annotated.png`,
decision 0098) asks for the following.

- A side column with a mini month, the calendars with a checkbox and a
  count, a task due date layer, the next events and the tasks still to
  schedule.
- A header with the month, the week number, ‹ Today ›, Day / Week / Month /
  Agenda, search and *New event*.
- Day headers with the date large, today filled, and what is overdue or due.
- An all-day lane where a long event spans its days, and dated tasks as
  dashed chips.
- A line at the time now, drag on empty time to create an event, a popover
  for an event clicked, and a task dragged onto the week becoming a time
  block.

The old screen had a toolbar, calendar chips, and day, week and month
grids; Agenda was offered on the phone only. Events opened in their form.

## Decision

- **A time block is a VEVENT whose `RELATED-TO` names the task's UID**
  (RELTYPE=PARENT, the default, as for subtasks in decision 0100). Other
  CalDAV apps keep it as an ordinary event. In Life Markdown the event key
  is `task` (the UID, `null` when none); `davdoc` reads, writes and removes
  it as for a task's `parent`.
  - `dav.Occurrence.task` (core) carries the UID; the app's `Occurrence`
    and `Event` carry `task` as `{id, summary, list, done}`, looked up
    among the tasks, `null` when the task is gone.
  - `EventInput.task` (a task ID) links a new or edited event; an unknown
    ID is refused. Omitted keeps the link.
- **Dropping a task on a day** makes an hour's block at the time dropped
  (snapped to 15 minutes, cut at midnight), named as the task, in the
  task's list when it takes events, else the default calendar (asked when
  there is none).
- **A block** shows dashed in the task colours with the task's check:
  ticking it completes or reopens the task. Its popover links to the task.
- **To schedule** lists open tasks without a block that is still to come
  and not done: late first, then by due date, then by priority, eight at
  most.
- **Hidden calendars and the due layer are kept on the device**
  (localStorage `life.calendar.hidden`, `life.calendar.due`), like the
  board's columns. The phone keeps its calendar chips that show one alone.
- **The due layer** puts open tasks due on the days shown in the all-day
  lane; late tasks are counted on today's header instead ("N overdue").
- **Drag on empty time** opens a new event over the span dragged
  (`?date=&time=&end=`); a click still opens one at the slot.
- **The popover** (desktop) shows the time, repeat, place, calendar, the
  number of reminders and the task, with Edit, Duplicate (a copy linked to
  the same task), Delete and Edit as text. Ctrl/Shift+click still selects;
  the phone opens the event.
- Agenda is offered on the desktop too.

## Consequences

- The CLI shows and edits `task:` as text; it has no command to make a
  block. MCP event tools are unchanged.
- Dropping tasks and dragging over the hours could not be checked on the
  Xvfb test display (WebKit drags never end there); a click on a free slot,
  the popover, the lane, the layer and the now line were checked.
