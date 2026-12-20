# 0111 — Redesign fixes after v0.9.0-rc.3

2026-12-17 · v0.9.0 (redesign), before the release · Spec section 12 · follows decisions 0100, 0102, 0103, 0110

## Context

Using v0.9.0-rc.3 on a wide screen, the user asked for these changes before the release.

## Decision

- **Tasks** keeps its header and tabs the full width, as Journal keeps its
  top bar, and centres its content on wide screens: the board as wide as
  its columns (24rem each), the list 58rem (it now scrolls inside the pane).
- **Dragging a task** (a board card, a task from the Calendar's *To
  schedule*) shows the card itself under the pointer, held where it was
  grabbed (`lib/dragimage.ts`, `holdDragImage`). WebKitGTK's own picture
  sat far from the pointer. The dragged card fades only on the next frame,
  so the picture is the card as it was. (Replaced by 0129: the offset was
  still wrong in WebKitGTK.)
- **The Calendar's left column** is resized like the other side columns
  (decision 0060, column `calendar.side`, 220–520 px). Its content scrolls
  inside it, so the splitter stays on its edge.
- **A new event** on the desktop opens its form in a dialog over the screen
  it was asked from. `#/event/new` keeps its address, so the Calendar,
  Today's *+ Add event* and the palette all open the dialog: App.svelte
  keeps the screen from before behind it. *Create* saves and closes,
  Cancel and Escape close. Editing an event keeps its page, and the phone
  keeps the full screen.
- **Contacts** is centred on wide screens (at most 72rem). A new contact
  opens its form in a dialog over the contact shown (+, or `#/contacts/new`);
  Edit stays in place. `Dialog` takes `tall` for forms longer than the
  window: higher up, scrolling inside.
- **List and tree** of Notes, Projects and Articles are one segmented
  control, as Board / List in Tasks. **Collapse all and expand all** are one
  button: it collapses when a category is open, else it opens every
  category and *No category*.
- **An item's header** (breadcrumb and buttons, title, meta line, tags)
  stays at the top of the item view while the text scrolls under it. The
  article's `scroll-padding-top` is the header's height, so the Outline
  brings a heading to just below it.
- **Dropdowns** are drawn like the inputs and buttons beside them
  (`app.css`): no native GTK menu button, which was taller, but the inputs'
  border, padding and line height and a chevron of our own. Date and time
  fields lose WebKit's extra inner padding, so they are the inputs' height
  too.
