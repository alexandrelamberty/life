# 0107 — Item lists and the item view redesigned; lists filtered by text

2026-12-17 · v0.9.0 (redesign), phase D · Spec section 12

## Context

The redesign's Notes screen (`docs/mockups/notes-redesign/notes-annotated.png`,
decision 0098) applies to every item type. It asks for the following.

- A list with a filter field, filter chips and rows grouped by date. Each
  row has an excerpt and a meta line.
- An item view with a breadcrumb, a Read / Edit switch and fewer buttons.
  Under the title: a meta line (type, dates, words, read time) and the tags.
- A Details column in sections: Properties as a label / value grid, an
  Outline of the headings, Links in one list, and Attachments with a drop
  zone.
- Lighter tables in the text.

The old list filtered with a row of selects. The old view put type, notebook
and status in a row above the text. Its side panel stacked the properties,
"Linked from", "Links to" and the attachments.

## Decision

- **`ItemFilter.Text`** (store and service, JSON `text`) keeps items where
  every word of the text appears in the title or the body. It matches
  substrings without regard to case, with SQLite `instr(lower(…))`, so `%`
  and `_` are plain text. `lower()` folds ASCII letters only, so
  "Été" does not match "été".
  The list's filter field sends it, and it is saved in the address like the
  other filters, so saved filters keep it.
- **The list's filter field** is applied as you type. A `#word`, ended by a
  space or Enter, becomes the tag filter. The selects became chips
  (`ChipSelect`): Notebook, Tag, Category (with *No category*), Status,
  Period, Archived and *Pinned only*. A picked chip shows its value and ×,
  and a chip with more than 8 choices has a field that narrows them.
- **Rows grouped by date.** When the list is sorted by date, its rows come
  in groups of the date they sort by: This week, This month, then each
  month of this year, then each year. Sorted by title, there are no groups.
  A row has its title, its date, one line of excerpt, and a meta line:
  category levels, status, up to three tags and "+N". `ItemSummary` gained
  `created` for this.
- **The item view.** The breadcrumb is notebook › category levels › title,
  and each part filters the list by it. Then come the following.
  - Read / Edit: Edit opens the editor, as before. A whiteboard shows
    *Open the whiteboard* in its place.
  - Pin, publish and the external editor.
  - A ⋯ menu: promote an idea or open its project, and delete.
  - The panel toggles.

  The title has a meta line under it: type, updated, created, words and
  minutes to read at 230 words a minute. Code blocks, link targets and
  markup are not counted. The tags are chips: one filters the list, × removes
  it, *+ Tag* adds some.
- **The Details column** has a title and ×, which hides it like
  Ctrl+Alt+B. Its sections:
  - **Properties** is a grid: Type (converts the item), Notebook, the
    type's fields with status first, Created, Updated, and Pinned and
    Archived switches.
  - **Outline** lists the rendered text's headings (h1–h4, by their
    `h-<slug>` ids). A click scrolls to the heading, and the heading being
    read is marked as the text scrolls. It is hidden while editing.
  - **Links** is one list of links and backlinks. Each object appears once,
    with an arrow: ↔ both ways, → this item links to it, ← it links here.
    Objects linked both ways come first, then outgoing, then incoming, each
    by title. × removes a link held in the `links` field.
  - **Attachments** shows its count. With no files, a dashed box says
    *Drop files here, or browse*. Files dropped from the file manager
    anywhere on the section are attached (desktop, by path, as
    `ItemService.Attach`). While the item is being edited, references to
    them go to the cursor.

  The phone's Details sheet shows the same sections, and Delete is in ⋯.
- **Tables** in rendered Markdown have a tinted header and rules between
  rows only.

## Consequences

- Event, journal and contact views use the same Links component. Event and
  contact views show "Linked from" as a section with its count. The journal
  shows the merged list.
- The pure parts (filter parsing, date groups, shown tags, word count, the
  outline, merging links, category levels) are in `lib/itemview.ts` with
  tests, and `fieldLabel` is in `lib/fields.ts`. `splitFields` is gone.
- The text filter does a full scan of the matching items. That is fine at
  personal scale. Search (FTS) is still the way to find words across
  everything.
