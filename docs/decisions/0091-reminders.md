# 0091 — Reminders in the core

2026-12-16 · v0.8.0 (desktop and writing), phase B · Spec sections 11, 12 · builds on 0090

## Context

v0.8.0 notifies on event alarms, tasks and memos due, and sync problems
(the user's choice, 2026-12-16). The desktop app (phase C) and the Android
app (phase D) both need to know when and about what. The CLI should be able
to show it too. Everything a client does offline lives in `core/`, so the
reminders are worked out there, once, for every client.

## Decision

- **`core/remind` works out the reminders** of the local copy that fall in
  a window `[from, to)`. Its functions are pure and tested case by case.
- **Events: their alarms.** An event's alarms are its VALARMs with
  `ACTION:DISPLAY` or `AUDIO`; an alarm without an action counts as
  `DISPLAY`. `EMAIL` alarms are not ours.
  - Triggers are relative to the start, or to the end with `RELATED=END`,
    or absolute (`VALUE=DATE-TIME`). Days are calendar days in the local
    zone, so `-P1D` stays at the same clock time across a change to summer
    time.
  - Repeating events are expanded. Overrides keep their own alarms, and a
    cancelled occurrence has none. Two alarms at the same time of one
    occurrence give one reminder.
  - The alarms are not edited here: they stay in the raw iCalendar as
    other clients wrote them (D2).
  - `notify.event_before` adds a reminder before events that have no alarm.
    It is computed here and never written into the event. An all-day event
    gets it at `day_time` on its day.
- **Tasks: their alarms, else their due time.** A task's alarms are
  relative to DTSTART, or to DUE with `RELATED=END`. Without an alarm, the
  reminder comes at the due time; a task due on a day reminds at
  `day_time`. Done and cancelled tasks have none.
- **Memos: their due date**, at `day_time`. Archived memos have none.
- **Overdue: each morning at `day_time`**, one reminder counts the open
  tasks and the memos that were past due at the start of that day.
- **A reminder has a key that never changes.** The key is made of the
  kind, the object's ID, the occurrence or due time, and the alarm's place
  among the component's VALARMs. `Pending(now)` returns the reminders of
  the last 12 hours that were not sent. That way, one that fell while the
  app was closed still comes when it opens, unless its event has ended or
  its day is over.
- **Sent reminders are remembered per device.** `MarkSent` keeps the keys
  in the device's `settings` table (`remind.sent.<key>`) for three days.
  That table is not synced: every device notifies on its own, and no
  migration is needed.
- **`config.toml [notify]` chooses**, per device:
  - `events`, `tasks`, `memos`, `overdue` and `sync` (all on);
  - `event_before` (none);
  - `day_time` (`09:00`).
- **`life reminders [--from] [--days 1]`** lists the reminders to come. It
  sends nothing, and gives JSON with `--json`.

## Consequences

- Alarms are looked for on occurrences up to 8 days after the window and 1
  day before it. An alarm more than 8 days before its event comes only once
  the event is that close.
- A repeating task counts once in the overdue list, by its earliest open
  due time.
- Snoozing is the apps' part (phases C, D): it sends the reminder again
  later under a key of its own.
