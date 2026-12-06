# 0026 — Life Markdown for events, tasks, journal entries and contacts

2026-12-06 · M4 · Spec sections 10, 11

## Decision

### The document

- Frontmatter: `id`, `kind` (`event`, `task`, `journal`, `contact`), the
  collection (`calendar:`, or `addressbook:` for contacts), `uid`, then the
  fields of section 10's table, then `updated` and `rev`. The body is
  `DESCRIPTION` (`NOTE` for contacts).
- `id`, `kind`, `uid`, `updated` and `rev` are read-only. A changed `id`,
  `uid`, `updated` or `rev` is ignored with a warning, like items. A changed
  `kind` is a validation error: the buffer reopens, since the other kind's
  fields cannot be kept.
- An unknown key is an error (an item would keep it in `extra`; a DAV
  object has nowhere to put it).
- Empty fields are `null` or `[]`. `status` is shown in lower case
  (`needs-action`); any case is accepted.
- Changing the collection key moves the object to another collection of the
  same kind that takes the component.

### Times

- A time is written `2026-12-01 14:00 Europe/Brussels`: wall-clock time and
  the IANA zone of its `TZID`. `UTC` for UTC times, no zone for floating
  times, a date alone for all-day values. A birthday without a year is
  `--04-12`.
- A time typed without a zone takes the zone the field had, else the local
  zone (`LocalZone`: config, `$TZ`, `/etc/localtime`, `/etc/timezone`). With
  none known, it stays floating.
- An all-day event's `end` is the **inclusive** last day. It is stored as the
  exclusive `DTEND` (the next day) that RFC 5545 requires.
- Moving `start` without touching `end` moves the end with it, keeping the
  duration. An event that has `DURATION` keeps it as long as only the start
  moves.
- On save, a `VTIMEZONE` the object already has is reused unchanged. A
  missing one is generated from Go's time zone database: one `STANDARD` and
  one `DAYLIGHT` rule as yearly `RRULE`s (n-th or last weekday of a month),
  found by probing the zone's offset changes in the current year.

### What is written

- Only the fields that differ from the rendered document are written; every
  other content line keeps its bytes (D2), including line endings, folding,
  vendor properties and parameters (an `EMAIL;TYPE=work` line whose value is
  unchanged keeps its `TYPE`).
- A save that changes something also sets `DTSTAMP` and `LAST-MODIFIED`
  (`REV` for vCards). `SEQUENCE` grows when the start, end, due date, rule or
  status changes. A task set to `completed` gets `COMPLETED` and
  `PERCENT-COMPLETE:100`.
- A task's `project` is the `project:<item id>` category; it is shown as its
  own field and kept out of `categories`.
- New contacts are vCard 4.0, or 3.0 when the address book holds only 3.0
  cards.
- Overrides of a recurring event (`RECURRENCE-ID`) and alarms are not in the
  document; the editor warns that they exist and keeps them.

### Choices the CLI makes for the user

- The collection for a new object: the one named, else the configured
  default, else the only collection that takes the kind. With none, `life`
  creates `personal` (a calendar for events, tasks and journal entries) or
  `contacts`. With several and no default, it asks for one.
- `life task done` on a recurring task completes the whole series and says
  so. Completing a single occurrence is *later*.

### Editing

The edit flow of section 10 runs unchanged. The buffer's sidecar keeps the
object's raw text as rendered. In step 7 the edit is applied to that text
(local), and `merge.Dav` merges it with the current text (remote), as a sync
does (decision 0025). An object deleted during the edit is restored with
the edit.

## Why

Re-serialising a whole object loses what other clients wrote (decision
D2), so the document edits properties, not objects. Showing times in their
own zone keeps `14:00 Europe/Brussels` from turning into `13:00 UTC` when it
is saved. Inclusive all-day ends match what people type ("Dec 8 to Dec 9" is
two days). Generating `VTIMEZONE` from the tz database avoids shipping a
zone file, and the yearly rules match what Thunderbird and Apple write for
current zones.
