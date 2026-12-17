# 0106 — Today redesigned; tasks rescheduled from it

2026-12-16 · v0.9.0 (redesign), phase C · Spec section 12

## Context

The redesign's Today (`docs/mockups/today-redesign/today-annotated.png`,
decision 0098) asks for:

- the day at a glance in the header;
- a quick capture of any type;
- unsaved edits as a banner;
- tasks in Overdue / Today / Upcoming tabs, with row actions: move to
  today, snooze, and *Move all to today* for the pile;
- the agenda as a timeline;
- a journal week strip with the entry written in place;
- shopping across all lists with duplicates merged;
- three columns that fill the window.

The old Today was one grid of short lists. Moving a task to another day
meant opening its form. Saving that form rewrites every field it shows, one
task at a time.

## Decision

- **`TaskService.Reschedule(ids, date)`** moves tasks' due dates to a day,
  all or none. It uses a new `dav.Service.UpdateMany`: every object's
  fields are applied first, then one transaction stores each changed object
  with its outbox row. An object whose text comes out the same is left as it
  is, and one that fails stops the whole call. The rule is
  `davdoc.Reschedule`, a pure function with table tests:
  - a due time and its zone stay;
  - a due time already past at the moment of the move is dropped, so that
    *Move to today* never leaves a task late;
  - a task without a due date gets the day as a date;
  - a start that would come after the new due moves to it.

  Rescheduling a repeating task moves its due date, as the task form does.
- **Tabs are worked out from the open tasks** (`TaskService.List` with
  `show: open`):
  - Overdue: what `overdue` says, oldest first;
  - Today: due today and not late, by time;
  - Upcoming: due in the next 7 days, soonest first.

  Overdue rows show how late they are: days, then weeks, months, years. The
  tab first shown is the first one with tasks.
- **Quick capture** makes a memo, idea or note (`ItemService.Create`) or a
  task (`TaskService.Save`, in the default task list or one the user picks).
  Tab and Shift+Tab switch the type while the line has focus, and Enter
  saves.
- **The agenda timeline** shows the hours of `app.calendar.hours`, or 08:00
  to 22:00 when that is the whole day. Events are cut to that window, all-day
  events sit above it, and a line marks the time now. An occurrence shows on
  every day it touches. Tomorrow is one line.
- **The journal** shows the 7 days ending today, each marked when it has an
  entry. Today's entry is written in place and saved with
  `JournalService.Save` (Ctrl+Enter). The prompts add a `## Highlights`,
  `## Grateful for` or `## Tomorrow` heading to the entry, or move the
  cursor to that heading if it is already there. Text being typed is kept
  when the data reloads.
- **Shopping** shows every shopping list together by default, or one list
  picked in its menu, and the choice is remembered on the device:
  - Entries with the same text (case and spaces aside) are one row with ×n.
  - Ticking a row completes each of its tasks. The row stays ticked until
    *Clear checked*, and unticking reopens the tasks.
  - The card counts the tasks of its lists completed since the start of the
    week.
  - Added entries go to the list shown, or the first.
- **Unsaved edits** (`ItemService.Drafts`) are banners with the item's
  title, or "new note" / "untitled note" with a short ID, and when the edit
  last changed, plus Resume and Discard (Discard asks first).
- **Layout:** on the desktop the three columns fill the window, and each
  card scrolls inside. Below 1100 px, and on the phone, the cards stack and
  the page scrolls. The phone has no hover, so ⋯ holds a row's actions.

## Consequences

- Shopping lists are task lists that can be a task list's default. When a
  device has several task lists and no default, capturing a task or adding
  one for today asks which list (as the task form does).
- The pure parts (tabs, ages, the timeline, the week strip, the merge, the
  prompts) are in `lib/today.ts` with tests.
