# 0060 — Side columns that resize and hide

2026-12-13 · v0.4.0 (views), phase A · Spec section 12

## Context

The list screens have fixed side columns: the item list on the left of
Items (18–26 rem), Journal and Contacts, the properties column on the right
of an item (17 rem, 22 rem on wide screens) and the task form on the right
of the board. A long note or a wide sheet could not get more room, and a
long title could not get a wider list.

## Decision

**Resize by dragging the column's inner edge.** A splitter sits over the
border between a side column and the middle: the item list (Items), the
day list (Journal), the contact list (Contacts), an item's details column
and the task form. Dragging it resizes the column; the arrow keys move a
focused splitter (16 px, 64 px with Shift), Home and End go to the limits,
and a double-click goes back to the default width, which is the
stylesheet's (it still grows on wide screens). Each column has its limits
(`lib/columns.ts`), and never takes more than half the window.

**Hide the list and the details.** Ctrl+B hides or shows the list column,
Ctrl+Alt+B the details column (an item's properties, attachments and
links), as does a pair of buttons at the end of the item's toolbar, the
editor's toolbar and the Journal and Contacts toolbars, and two palette
commands (View → "Hide or show the list column" / "… the details column").
One switch per side for every screen: a list hidden in Items is hidden in
Journal and Contacts too. A list is hidden only while something is open
beside it (an item, a contact; Journal always shows a day): with nothing
open it shows anyway, so the window is never empty.

**Kept on the device.** The widths (`life.column.<screen>.<column>`) and the
hidden sides (`life.panel.list.hidden`, `life.panel.details.hidden`) are in
the web view's localStorage, like the folded menu. They are not synced: a
laptop and a 1920×1080 screen want different widths.

**The phone is unchanged.** It shows one pane at a time and its details in
a sheet; it has no splitters, buttons or shortcuts for this.

## Why

Pixels stored only once the user drags keep the stylesheet's responsive
defaults for everyone else. Splitters beside a column that scrolls (the
details column, the task form) are placed in the screen's grid, over that
column's edge, so they do not scroll away with its content. Ctrl+B and
Ctrl+Alt+B are the shortcuts editors use for their side bars; the Markdown
editor binds no Ctrl+B.

## Consequences

- The task form can be resized but not hidden: it shows only while a task
  is selected, and closing it is choosing no task.
- Quick windows (decision 0047) have no side columns.
