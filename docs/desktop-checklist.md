# Desktop app checklist

What the tests cannot check in `life-desktop`: windows, the tray, dialogs,
the clipboard, drag and drop, and the real webview. Go through this list on
Linux before calling a desktop change done, and once at the start of the M5
daily-use check. Behaviour behind these screens is tested in `app/services`
(Go) and `frontend/src/lib` (Vitest); see [development.md](development.md).

Use a scratch database and, for the sync steps, a test server, so nothing
here touches your real data:

```sh
cd app/wails && wails3 build
export LIFE_DB=/tmp/life-check/life.db
./bin/life-desktop --db "$LIFE_DB"
```

Note the date, the commit (`life-desktop --version`) and anything that fails.

## Start and windows

- [x] The main window opens on Today. The theme follows the system; Settings →
      Appearance light and dark both switch at once and stay after a restart.
- [x] The menu's fold button shows only the icons (each with its name on
      hover) and back; the choice stays after a restart. A message such as
      "Saved" shows at the bottom right and goes away by itself.
- [x] A second `life-desktop` brings the running window to the front and exits.
      `life-desktop --open calendar` and `--open item/<id>` open those pages
      in the running app.
- [x] Closing the main window hides it; the tray icon stays. Tray → Open Life
      shows it again; tray → Quit ends the process (`pgrep life-desktop` is
      empty).
- [x] On a panel with an XEmbed tray only (polybar, i3bar, tint2): the icon
      shows in the tray at its size, over the bar's background. Left click
      opens Life; middle click quick capture; right click opens the menu
      window under the pointer, in the app's theme; arrows move, Enter runs
      an entry, Escape or a click elsewhere closes it. Restarting the panel
      brings the icon back.
- [x] `life-desktop --capture` (and tray → New memo…) opens the small
      "Quick capture" window with the focus on the memo button; Tab or →
      moves to task, Enter takes it and goes to the text. In the text, Enter
      saves and closes, Shift+Enter adds a line, Ctrl+Enter saves and opens
      the memo, Escape closes without saving. Palette → New → Task opens it
      on task with the focus in the text.
- [ ] Quick capture, the list, the viewer, the palette and a popped-out file
      open whole and at their size, also after being closed and opened again,
      with one screen and with two (where is up to the system, decision 0141).
- [ ] The main window opens where the system places it, as any other
      window (it is no longer centred by the app); moved, then hidden and
      shown from the tray, it keeps its place.
- [x] On i3, quick capture, the quick list and the quick viewer float
      without a rule in the i3 config.
- [x] `life-desktop --list memo` (and tray → Memos) opens the quick list of
      memos only, without the main window; tray → Notes, or `--list note`
      while it is open, shows the notes in the same window. Typing filters
      (words, `#tag`, accents ignored); ↑/↓ select; Enter or a click opens the
      quick viewer and closes the list; Escape clears the filter, then closes.
- [x] Settings → Appearance → "Keep the quick list open after opening an
      item": with it on, the list stays open behind the viewer, and Escape in
      the viewer gives it the focus again; it applies to a list already open.
- [x] The quick viewer shows the item read only; Escape closes it; E opens the item in Life's editor, Ctrl+Enter
      in Life; a wikilink to a note shows it in the viewer.
      `life-desktop --view <id>` opens it directly.
- [x] The window titles say what they show: "Memos — Life", "Notes — Life",
      and in the viewer the item's title then "— Life" (window manager bar,
      Alt+Tab).
- [x] A memo captured while the quick list is open appears in it.

## Items and editing

- [x] Create a note from the Items screen. Edit: the text shows as Life
      Markdown, the preview follows as you type, `[[` offers titles and
      inserts an ID.
- [x] Links panel of a note: "Add a link…" finds a memo and a task by part
      of a word; each shows under "Links to" and the note under their
      "Linked from"; × removes it. A `[[…]]` link in the text has no ×.
      `life links <note>` shows the same. A journal entry with `[[…]]` shows
      it under "Links to".
- [x] While a note is edited, "Insert" on a link (either list) puts
      `[[<id>]]` at the cursor, inside the line, with a space either side
      where needed; dragging a link onto the text inserts it at the drop
      position. Not editing, Insert is disabled; on an event there is none.
- [x] An idea: "Promote to project" creates the project (same title, tags,
      notebook) and opens it; back on the idea, the button reads "Open
      project".
- [x] Ctrl+S saves and returns to the item in its list (list, text and
      properties panel side by side, filters kept); the rendered text and the
      properties panel show the change. Discard returns there too.
- [x] Kill the app (`pkill -9 life-desktop`) during an edit. On restart,
      Today lists the edit in progress and Continue editing restores the text.
      `life recover list` shows the buffer as in use while the app has it open.
- [x] External editor: opens `app.editor` (or `editor`) on the item; saving
      there updates the app.
- [x] Properties panel: change tags, notebook, pinned; each change shows at
      once and in `life note show`.
- [x] Ctrl+K search finds the note by a word of its body; Enter opens it.
- [ ] Ctrl+K, empty, lists the commands; "nn" puts New → Note first and Enter
      opens a new note in the editor; `>` hides the search results; a command
      used last comes first next time; Theme: dark changes the theme. 
      - There is no New item command ?
- [] `life-desktop --palette` (and tray → Search…) opens "Search — Life"
      alone, floating, on the focused screen. A command runs and the window
      closes (Go to Tasks shows Life on Tasks; New → Task opens quick capture
      on Task; Go to Notes opens the quick list of notes, not Life). Enter on
      a note opens the quick viewer, Ctrl+Enter Life.
      Escape clears, then closes; clicking another window closes it.
- [x] A wikilink in the rendered text opens its target; an https link opens
      the system browser, never inside the app.

## Attachments

- [ ] In the editor of a saved note, paste a screenshot (Ctrl+V after
      PrtSc to the clipboard): `![pasted.png](attachment:…)` appears on its own
      line where the cursor was, and the preview shows the image.
- [ ] Drop a PDF and an image from the file manager onto the text: both are
      attached, at the drop position. Drag and drop dont create attachments.
- [x] "Attach file…" opens a file dialog with multiple selection; the
      references are inserted at the cursor. Save. 
- [x] In a new, unsaved note, "Attach file…" is disabled and pasting a file
      shows "Save the new item first…". In "Edit as text" of an event there is
      no attach button.
- [x] Item view → Attachments lists the files with their sizes. Clicking a
      name opens it in the default program (image viewer, PDF reader). "Save…"
      opens a save dialog with the file name filled in and writes the file.
      "Delete" asks, then removes it from the list; the reference in the text
      now shows a missing image.
- [x] "Attach…" in the panel adds the files and their references at the end
      of the body.
- [x] A file over 50 MB is refused with a message, in the editor and in the
      dialog.
- [x] Attach an `.svg` and an `.html` file: the app never shows them itself
      (the SVG's `![…]` reference shows as a broken image, the HTML file as a
      link); clicking the link or the name in the panel opens them in the
      default program.
- [ ] Clicking a PDF link in the rendered text opens the PDF reader.

## The CLI on the same database

- [x] With the app open, `life memo "from the CLI"`: the memo shows in the app
      within a second, without a reload. Instant !!!
- [x] Edit a note in the app without saving, then
      `life note set <ref> tags+=x`; saving in the app merges both changes.
- [x] `life note edit <ref>` on a note open in the app's editor is refused,
      and the other way round.
- [ ] `life note attach <ref> file.png --insert`: the app shows the image.

## Sync

Pair the app with a test server (Settings → Sync → Pair, or `life login` on the same
database), and a second device (`life --db /tmp/other.db login …`).

- [x] The bottom of the menu shows the sync state; clicking it syncs; a change syncs by
      itself within a few seconds.
- [x] An image attached on the other device shows in the app after a sync:
      first as "not here" in the panel, then downloaded when the item is shown.
- [x] Stop the server: the app keeps working, the menu shows "Sync failed",
      and changes sync once the server is back.
- [x] Change the same field of a note on both devices and sync both: Conflicts
      lists it with both values; Resolve clears it.
- [ ] Settings → Sync → Unpair: local data stays; opening an attachment whose file is
      not here says the device is not paired.

## Calendar, tasks, journal, contacts

- [x] Calendar: day, week and month views; clicking a free slot adds an event;
      a recurring event shows on every day it should.
- [x] Tasks: check one off, and it moves to done; due today and overdue
      filters.
- [x] Journal: today's entry opens or is created; 
- [x] Contacts: search by e-mail.
- [x] A change from a phone over CalDAV shows after a sync.

## Collections and defaults

- [x] Settings → Collections: create a notebook, a calendar that holds only tasks,
      and an address book; edit a name and a colour; the slug shows but
      cannot be changed. `life collections list` shows the same.
- [x] Untick "Events" on a calendar that holds events: refused with how many
      it holds. On an empty kind it works.
- [x] Delete is offered only for an empty collection.
- [x] With two calendars that take tasks and no default (clear it on the
      page), quick-add a task: the "choose" dialog lists both. Cancel saves
      nothing and keeps the text; pick one with "Use it from now on" ticked:
      the task is saved there, the next one goes there without asking, and
      `life collections default` shows it as "this device".
- [x] The same for a journal entry (Journal or Today), an event and a
      contact; the forms' pickers mark the default.
- [x] Set `task_list` in `config.toml`: the page shows that default as coming
      from config.toml and does not let you change it.

## The redesigned screens (v0.9)

What the Xvfb checks of v0.9 could not do: dragging, and the real desktop at
1920×1080 in both themes. Decisions 0098–0109 say what each screen should do.

- [ ] Light and dark (Settings → Appearance): every screen below reads well
      in both, nothing in a colour of the old theme.
- [ ] The menu: counts match the lists; it lists no notebooks (the Notebook
      chip of a list filters by one); a
      saved filter made from a list's filter button comes back after a
      restart, and its right-click menu renames and deletes it.
- [ ] Today: *Move all to today* and a row's snooze move the tasks (and
      `life task list` agrees); the quick capture's Tab switches the type.
- [ ] Shopping: Today's "to buy" chip and the Shopping panel's columns
      button open the Shopping screen, a column per list; add an item, drag
      one to another column (`life task list` shows the new list), tick it
      and untick it under "bought this week"; the menu has no link to it.
- [ ] Items: the filter field, chips and `#tag`; rows grouped by date; a
      row whose text starts with a `[[…]]` link shows the linked title.
- [ ] Tasks board: drag a card to another column and between cards; the
      card stays under the pointer where it was grabbed; the placeholder
      shows where it lands; the drawer's subtasks add and tick. The board
      and the list are centred.
- [ ] Calendar: the left column resizes from its edge; New event opens a
      window over the calendar (Escape closes it); drag across empty hours
      makes an event of that span; drag a
      task from *To schedule* into the week makes a time block, which opens
      the task from its popover.
- [ ] Journal: typing saves on its own (the entry is there after a restart);
      mood and tags stick; `life journal edit` on that entry saves without a
      warning.
- [ ] Contacts: centred; + opens the new contact in a window; star, the A–Z
      rail, Compare on two duplicates.
- [ ] Files: pin a folder, tag a file, *Link to…* an item; rename the file
      in the app and its tags follow.
- [ ] Whiteboards: a board's thumbnail in the gallery; Present walks the
      frames; Export SVG, PNG and PDF open in other programs.
- [ ] Notes tree: the header, filter and chips stay when switching from the
      list; items show under their categories and open on a click; a text
      filter opens the matching categories; drag a category onto another and
      onto the empty space; drag an item, then a selection, onto a category
      and onto No category; merge, pin to the menu, and the keyboard keys.

## Bookmarks (v0.10)

What the Xvfb check of decision 0119 could not do: dragging, the clipboard,
opening the browser, and link checks against real sites. Import a browser's
bookmarks into the scratch database first (`life bookmark import`).

- [ ] The menu's Bookmarks opens `#/bookmarks`; an old `#/items/bookmark`
      link lands there too. View counts match `life bookmark list --view …`
      once *Mobile* is shown in *View options* (the CLI lists every root).
- [ ] With your own browser's bookmarks: *View options* lists Toolbar, Menu,
      Other and Mobile with counts that add up to `life bookmark list`; the
      tree has no root folder, and two folders of one name show their root.
      Turn Mobile on and off, and *Show as folders*: the tree, the views and
      the menu's count follow at once and stay after a restart.
- [ ] Drag a row (and a selection of several) onto a folder in the tree and
      onto a folder tile: they move, and the counts follow.
- [ ] Drag a folder onto another and onto the empty space, in Bookmarks, in
      Feeds (there also onto *No folder*) and in the Files tree (onto the share
      for the top): it moves with all it holds; onto one of the same name it
      asks first (Files: refuses). Press Escape in the middle of a drag, then
      drag again: it still works.
- [ ] The URL's copy button and *Copy link* put the address on the clipboard;
      paste a link into the search and *Add this link* adds it to the folder
      shown.
- [ ] Enter and *Open* open the browser; *Open all* on more than ten asks
      first; *Last opened* sorts them to the top afterwards.
- [ ] With *Check bookmark links* on, a few minutes after start the header
      shows the checks; afterwards *Broken links* lists dead pages and cards
      show the pages' pictures. Turn it off: no checks after a restart.
- [ ] Bookmarks opens with no reader; a click shows the bookmark in the
      reader column under its website, live for a site that allows frames,
      the picture for one that does not (GitHub). *Hide the reader* in its bar
      closes it; *Hide the list* in the library's header hides the folders
      (also Ctrl+B). Resize the reader by its edge; the width stays after a
      restart. The library's header has no *Add* (the folders column has it).
- [ ] Triage's window button switches the preview between the live page and
      the picture, and stays after a restart.
- [ ] Triage: 1–3, Enter, L, A, D, S and Ctrl+Z on real bookmarks; *File all*
      files the ticked ones; *Sorted today* survives a restart.

## Browser sync (v0.10)

With a real browser profile, never the one you use every day at first: a
new Brave, Chrome or Firefox profile with a few bookmarks.

- [ ] Bookmarks → ⋯ → *Browser sync* finds the browser; *Set up these
      browsers* registers `life`, and the dialog shows the extension's
      folder and zip.
- [ ] Load the extension (unpacked in the Chromium family, a temporary
      add-on in Firefox): the first sync brings the profile's bookmarks in,
      and the dialog lists the profile with its last sync.
- [ ] Add, rename and move a bookmark in the browser: Life follows. Do the
      same in Life: the browser follows.
- [ ] Remove a bookmark in the browser: it is archived in Life. Remove many
      at once: the sync waits, *Allow* lets it through once.
- [ ] *Pause*, *Resume* and *Forget* do what they say; after *Forget* the
      next sync pairs by address without making copies.

## Feeds (v0.10)

Against your own server, with a few real feeds (a blog, a YouTube channel,
a site that only has a page).

- [ ] *Add feed* with a site's address finds its feed, shows how often it
      posts and its latest titles; the feed is read by the server within a
      minute and its entries show.
- [ ] The menu's Feeds count is the unread entries; opening one marks it
      read here, on the phone and in `life feed entries`.
- [ ] J/K, M, S, L, V and O; *Read later* makes a bookmark in *Read later*;
      *Original* shows the site when it allows frames, the browser link
      otherwise.
- [ ] Feeds opens with no reader: the entries take the width until one is
      clicked. *Hide the reader* in the reader's bar closes it again; *Hide
      the list* in the entries' header (and Ctrl+B) hides the feeds column,
      with or without an entry open, and stays hidden after a restart.
- [ ] With mpv and yt-dlp installed: a YouTube entry's picture, *Play* and P
      open mpv at the quality of Settings → Configuration → Video player and
      mark the entry read; a podcast's *Play* plays its audio in a window;
      closing the app leaves mpv playing. With the player off, the picture
      opens the browser again.
- [ ] Manage feeds: a failing feed shows the server's error; a hide rule
      makes a new matching entry arrive read; mute leaves a feed out of the
      unread count; OPML export and import give the same feeds back.

## Website (v0.11)

- [ ] The menu's Website group: Overview and Articles; Articles is no longer
      among the item types. The overview's cards count drafts, scheduled and
      published; New makes a draft.
- [ ] An article saved before v0.11 opens as a draft, without reading state
      or rating, and syncs to the phone and the CLI unchanged until edited.
- [ ] The publish button publishes today; the Status field with a later
      date schedules it (the button shows the day, the list row too); `life
      article list --status scheduled` lists it.
- [ ] Summary and cover in Details: the cover lists the article's pictures;
      a build gives the page that cover, the summary as description and
      the publish date.
- [ ] The site panel builds, previews, updates and stops; the scheduled list
      matches the overview.
- [ ] Settings → Website: the Sections table moves a section up and down
      (saved at once), the dialog edits and adds one (whiteboards among the
      types), remove asks first; the introduction and a page section's files
      open below the row. Advanced edits the Hugo config and switches the
      layout.
- [ ] Settings → Website → *Move pages into Life…* lists the pages you
      wrote, moves them (with their pictures) and the next build writes the
      same pages; the files are gone from the site folder.
- [ ] A page item with `menu: true` shows in the theme's menu at its weight;
      a page with a section that does not exist is listed among the items
      no section takes.
- [ ] News: a news item with a link, published, shows at `/news/<slug>/`
      on a new site; the overview counts it.
- [ ] Work: ⋯ → *Make a work item for the website* on a project opens a
      draft work with the project's title and links; its Project field
      opens the project; published with the project, `/work/<slug>/` has
      `params.project` with the project's link.
- [ ] Gallery: photos dropped on a new gallery line up in its text and show
      in rows; published, `/galleries/<slug>/` is a grid, a click opens the
      lightbox (‹ ›, arrow keys, Esc, a swipe on the phone), and a phone
      photo's copy on the site has no GPS (its attachment still has).
- [ ] Whiteboard on the site: drag, wheel, pinch, + −, Fit and full screen
      work; `/whiteboards/` shows thumbnails above the theme's list.
- [ ] Settings → Website → Sections: *In the site's menu* off on `home`
      (domains layout, lunar): no Home link, the title still opens the home
      page; an imported About page with `layout: about` keeps its layout.
