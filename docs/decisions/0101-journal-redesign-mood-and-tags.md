# 0101 — Journal redesigned; mood and tags on entries

2026-12-17 · v0.9.0 (redesign), phase G · Spec sections 4, 10, 12

## Context

The redesign's Journal (`docs/mockups/journal-redesign/journal-annotated.png`,
decision 0098) asks for the following.

- Search entries by text instead of typing a date.
- A month calendar: days with an entry filled, today ringed; a click opens
  a day or starts its entry.
- Stats: entries this year, the best streak, days since the last entry.
- Entries grouped by month, the day large, two lines of text and the word
  count.
- Today opens straight in the editor (no "Write one" step): arrows, Today,
  Write / Read, autosave.
- A mood and tags on the entry, to filter and chart them later.
- A light formatting bar, and `[[` to link a note, task or project.
- Section prompts (Highlights, Grateful for, Tomorrow…) for blank days.
- "This day": tasks done, notes edited, memos and events, collected from the
  app; Insert adds them to the entry.
- Links, entries from this day in earlier years, and the last entry, in
  place of empty "None" lists.

The old screen had a date field, a list of entries, and the day's entry
rendered, with Edit and Delete. A day without an entry showed "Write one".
Entries had a date, a summary, a text and `CATEGORIES`, which the app did
not show.

## Decision

- **The mood is an `X-LIFE-MOOD` line on the VJOURNAL**, one of `rough`,
  `meh`, `okay`, `good` and `great` (worst to best), stored in lower case.
  - `davdoc` reads it and writes, changes or removes it like the other
    fields, and only when it changed, so the rest of the object keeps its
    bytes.
  - Other CalDAV apps keep an `X-` property they do not know, so the mood
    survives them. It is checked when saved: any other value is refused.
  - The Life Markdown key is `mood` (`null` when none), between `date` and
    `categories`; the case typed is ignored (`Good` is `good`).
  - A fixed scale of five, not free text: it can be charted later, and the
    app shows it as one control.
- **Tags are the entry's `CATEGORIES`**, the same property as task tags
  (decision 0100). A leading `#` is dropped, and empty or repeated tags too.
- **`JournalInput` takes `mood` and `tags` as optional.** When they are not
  given, the entry keeps them. Today's inline entry saves the text alone, so
  it never clears them.
- **The app's journal service gets two methods.**
  - `Search(text)` lists the entries whose summary, text or tags hold every
    word of the text, case ignored, newest first.
  - `Day(date)` gathers "This day":
    - the tasks completed that day (`COMPLETED`), shopping lists left out as
      on Today;
    - the items created that day or last changed on it, memos apart;
    - the day's events;
    - the entries of the same day and month in earlier years;
    - the last entry before the day.
  - Each object carries the ref a wikilink to it holds: an item's ID, or a
    task's or event's `dav:calendars/<slug>/<uid>`.
  - Items need their creation time for this, so the store's item filter
    takes `CreatedFrom` and `CreatedBefore`, like the updated range of the
    saved filters (decision 0099).
  - "Last changed" is all an item keeps of its changes. A note edited on
    the 15th and again on the 16th shows on the 16th only.
- **Rows carry the mood, the tags and the word count.** The rows of the
  list and the entry carry `mood`, `tags` and `words`.
- **The screen** (`screens/Journal.svelte`, `components/journal/`):
  - **The list column:** search, then the month (`JournalMonth`), the
    stats, and the entries by month. While searching, the matches replace
    the month and the list. The stats are pure (`lib/journal.ts`, tested):
    - the best streak counts calendar days in a row, across years;
    - the days since the last entry count only entries on or before today.
  - **The entry:**
    - ‹ › and Today page the days (Alt+← / Alt+→ / Alt+Home too).
    - Write / Read: today, and a day without an entry, open in Write; an
      older entry opens in Read.
    - The status says saved, saving, unsaved or not saved, with the word
      count.
    - ⋯ has *Open in the editor* (the full editor, for the summary and
      front matter) and *Delete*.
  - **Autosave:** the text is saved 0.8 s after typing stops. A mood or tag
    is saved at once. Saves run one after the other.
    - The first save of a day makes the entry, in the default journal; with
      several journals and no default, the usual "which calendar" question
      comes once.
    - A save still pending when the day changes is written to the day it
      was typed for.
  - **The editor** is the phone's plain editor (`PlainEditor`) in a new
    `page` variant:
    - the toolbar sits above the text, with the `[[` hint;
    - the text is in the reading font, and the area grows with it, so the
      prompts follow the text;
    - the editor gets the focus without scrolling, so the date and mood
      stay in view.

    `[[` completion is the existing one (items). Tasks and events are
    linked from This day's Insert; completing them after `[[` is *later*.
  - **Prompts:** Highlights, Grateful for, Tomorrow, Lessons, People,
    Health and Ideas. Only those whose heading the text lacks are offered,
    whatever the heading's level or case. A click adds `## Heading` at the
    end.
  - **This day** (`ThisDay.svelte`):
    - Activity in groups: up to three rows each, then "+N more".
    - "No events" when the day has none.
    - Links both ways (`mergeLinks`).
    - On this day, or a dashed hint when there is nothing yet.
    - The last entry before the day, as a card.
    - Insert appends `## Activity` with one line per kind. Each object is a
      wikilink with its title as label (`[[ref|title]]`), so the text stays
      readable and the links are indexed.

  This day is the screen's details column: × and Ctrl+Alt+B hide it, and it
  can be resized (`journal.details`). On the phone it opens as a sheet, and
  the entry comes before the month and the list.

## Consequences

- An entry written in Thunderbird or another CalDAV app keeps its mood and
  tags, and their mood and tag changes come back as ordinary property
  changes. The property-level merge (section 9) treats `X-LIFE-MOOD` like
  any other property.
- `life journal show` and `edit` show `mood:` for every entry (`null` when
  none). The MCP journal tools read and write it with the other fields.
- Autosave writes an entry every pause in typing, and each write syncs. It
  is one small VJOURNAL, so this is cheap. A conflict merges property by
  property as before.
- Charts of mood over time, and filtering entries by mood or tag, are
  *later*. The data is there now.
- Not checked: the phone's layout (as for phases B–F), and drag and drop.
