# 0064 — The calendar shows a range of hours; the phone's tasks name their list

2026-12-13 · v0.4.0 (views), phase E · Spec sections 11, 12

## Context

The day and week views draw the whole day, 48 px an hour, scrolled to
07:00. There are rarely events at night, so most of the screen showed empty
hours and the evening needed scrolling. On the phone, the Tasks screen is
one list of every chosen task list's tasks (decision 0043), without saying
which list a task is in.

## Decision

**A range of hours in `config.toml`.** `[app.calendar] hours =
"06:00-22:00"` (also `6-22`, `7:30-19`; at least an hour; up to `24:00`) is
the part of the day the day and week views show; empty, the default, is
the whole day. `config.ParseHours` reads it, the config check refuses
anything else (field `app.calendar.hours`), and the app gets it as
minutes (`Settings.day_from`, `day_to`). Settings → Configuration has the
field (Dates and times); `life config get app.calendar.hours` prints it.

**The hours fit the window.** With a range, the views show only those
hours, each as tall as the window allows (at least 28 px; with less room
the column scrolls), so the working day is in view without scrolling. The
grid is the same day's grid with the rest cut off, so events are placed as
before, by real time; an event that overlaps the range shows, cut at the
edge, with its title inside the range (`clip`).

**Nothing hides silently.** Events wholly before or after the range are
counted on their day's column, "▲ 2 earlier" at the top and "▼ 1 later" at
the bottom (`beyond` in `lib/calendar.ts`, by wall-clock times so a 23- or
25-hour day keeps 06:00 at 06:00). A click on one, or "Whole day" in the
toolbar ("24h" on the phone), shows the whole day until it is clicked
again or the calendar is left. Month and agenda are unchanged.

**A per-device setting, not a preference of the app's.** Like the week
start it is about how this device shows dates, and `config.toml` is where
the app's settings that are not looks live (decision 0040). It is not
synced: a phone and a computer may want different hours.

**The phone's tasks name their list.** When the phone's Tasks list mixes
several task lists, each row shows its list's colour and name after the
summary; with one list it does not.

## Consequences

- The hour labels and lines stay those of the whole day: on the day a
  clock changes, the views are as before, an hour off at the change.
