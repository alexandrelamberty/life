# Changelog

What changed in each release of Life Suite, for the people who use it. One
version covers the whole suite: `lifed`, `life`, the desktop app and the
Android app. The section of a version is the text of its GitHub release
(decision 0069); its pre-releases (`-rc.1`, …) use the same section.

## v0.9.0 — Redesign (unreleased)

The desktop app has a new look, in light and dark, and every main screen
was reworked. The Android app keeps its layout and gets the new colours and
the new data (subtasks, mood, starred contacts and more).

### Everywhere in the desktop app

- New colours, type and spacing, the same in every screen, light and dark
  (decision 0098).
- The menu counts what each section holds: tasks due today or late, items
  of each type, notebooks in their colours. Save a list's filters as a
  *saved filter* in the menu; saved filters stay on that device (decision
  0099).

### Today

- The day at a glance in the header, a capture line that makes a memo,
  task, idea or note (Tab switches), your edits in progress, then tasks
  (Overdue, Today, Upcoming), the day's hours and the journal's week.
  Move a late task to today or snooze it to tomorrow from its row, or all
  late ones at once (decision 0106).
- Shopping lists show together, the same thing on several lists once.

### Notes and the other items

- One filter field for words and `#tags`, chips for notebook, tag,
  category, status, period, archived and pinned; rows grouped by date
  (decision 0107).
- An item reads like a page: breadcrumb, Read / Edit, word count and
  reading time, tags under the title (all of it stays on top while the text
  scrolls), and a Details column with the
  properties, an outline of the headings, links both ways and the
  attachments (drop files on it).
- The tree (notes, projects, articles) is the list's other view: the same
  filters and order, the items under their categories, counts, empty
  categories folded away, a menu to rename, move, merge or pin a category to
  the menu, drag to nest, and the keyboard (decisions 0109, 0110).

### Tasks

- The columns (or the list) centred on wide screens. Tabs with counts, a board with columns and cards (drag between them), a
  *Done this week* fold and a drawer with the task's details.
- Subtasks: a task can have child tasks, stored as standard iCalendar
  (`RELATED-TO`), so other CalDAV apps keep them (decision 0100).

### Calendar

- A side column with a small month, your calendars in their colours, a
  layer of task due dates, what comes next and the tasks to schedule.
- Drag a task into the week to make a *time block*: an event linked to the
  task (`task` key in Life Markdown). An all-day lane, a line at the time
  now, drag to create, and a popover on each event (decision 0103).
- A new event opens in a window over the screen, not a page of its own; the
  left column is resized by dragging its edge.

### Journal

- Search, a month calendar, stats, the entries by month; the editor opens
  on today and saves as you type.
- A mood (rough, meh, okay, good, great) and tags on each entry, and a
  *This day* column: what you did that day, links, and the same day in
  past years (decision 0101).

### Contacts

- Centred on wide screens; a new contact opens in a window. Filters, an A–Z
  rail, avatars, typed phone numbers and e-mails (work, home,
  mobile) with the preferred one first, a birthday countdown, the
  contact's links and colleagues from the same company.
- Star a contact; possible duplicates are found and shown side by side
  (decision 0102). `life contact find` also matches the company and
  ignores accents.

### Files

- Locations with their protocol and whether they are online, a compact
  folder tree, pinned folders, how full each location is (decision 0104).
- A sortable list or a grid, a bar for the selection, a preview with pages
  and zoom, and tags and links to items on any file (decision 0105). Pins,
  tags and links stay on that device.

### Whiteboards

- A gallery with thumbnails, search in the words written on boards, title,
  notebook and tags edited in place, *Present* frame by frame, and Export
  to SVG, PNG or PDF (a page per frame). Excalidraw in the app's style,
  with sticky notes (decision 0108).

### Fixed

- `life cal edit`, `life task edit` and `life journal edit` warned
  "updated is read-only" on every saved change; they now warn only when
  `updated` itself was changed.
- A list row showed a `[[…]]` link as its raw ID; it now shows the title
  of what it links to, or the link's own label.
- `life cal --help` and the others said "a event" and "journal entrys".
- Files: with a file selected, a long location in its details and a long
  folder name in the title ran off the screen instead of wrapping. A folder
  name without spaces now wraps too.
- The phone: Today did not scroll, and its cards ran past the right edge
  (narrow desktop windows too).
- The phone: a task's round check (its priority colour) was drawn as an
  oval; it stays round, with a larger tap area around it.
- The phone: in an item list, a long line of text under a title widened
  the screen, pushing the toolbar off to the right; it now ends in "…".
- The phone: in Contacts, a long name or e-mail widened the list past the
  screen, hiding the + button and the A–Z rail; it now ends in "…".
- The phone: in the category tree, an open category's arrow sat on its
  folder icon.
- The phone: the Whiteboards and Contacts headers had a stretched + button
  and a larger title than the item lists; they now match.

### Upgrading

- No database migration: update the server and the devices in any order.
- Subtasks, time blocks, moods and starred contacts are written into the
  events, tasks and contacts themselves, as standard properties. An older
  app or another CalDAV/CardDAV app keeps them: it shows a subtask as a
  task, a time block as an event, a starred contact with the category
  `starred`.
- Whiteboards made before v0.9.0 are found by the words on them once they
  have been opened and saved again in the desktop app.
- Saved filters, pinned folders and file tags and links are kept per
  device and do not sync.
- Left for later: a minimap on whiteboards and a map on contacts.

## v0.8.0 — Desktop and writing (2026-12-16)

### Reminders

- `life reminders` lists the reminders to come: an event's or task's alarms
  (as Thunderbird or DAVx⁵ set them), a task's due time, a memo's due date,
  and each morning how many open tasks and memos are past due. A new
  `[notify]` section of `config.toml` chooses them, can add a reminder
  before events that have none (`event_before = "15m"`) and sets when a
  day's reminders come (`day_time = "09:00"`) (decision 0091).
- The desktop app notifies them while it runs, and sync problems too: new
  conflicts, sync failing for an hour, a failed backup. Click to open what
  it is about, *Snooze 10 min*, or *Done* on a task. Settings →
  Notifications chooses what reminds you and sends a test notification. On
  Linux it needs a D-Bus session and a notification server (decision 0092).
- The Android app notifies them too, also while it is closed and after a
  restart: alarms set at each reminder's minute, *Snooze 10 min* and *Done*
  from the notification, a tap opens what it is about. It asks to allow
  notifications on its first start (decision 0093).

### Writing

- The desktop app's editor checks your spelling: unknown words are
  underlined, and a right-click gives suggestions or adds the word to your
  words. English is built in; Settings → Editor adds LibreOffice or
  Hunspell dictionaries and finds the system's. `lang: fr` in an item's
  frontmatter checks it in French. Code, links and tags are left alone. New
  `[app.spell]` keys in `config.toml` (decision 0094).
- Vim keys in the editor, when you want them: Settings → Editor or
  `vim = true` under `[app]`. `:w` saves, `:q` leaves, `:q!` drops the
  changes. Ctrl+N or Ctrl+P completes the word you are typing from the
  text and the dictionary (decision 0095).

### Desktop

- On Linux the palette opens your applications too: turn on Settings →
  Appearance → *Open your applications from the palette* (or
  `palette_apps = true` under `[app]`), then type two letters of a name in
  Ctrl+K or the palette window. Applications keep running when Life
  closes; terminal ones open in `$TERMINAL` (decision 0096).

### Languages

- The desktop and Android apps speak French: screens, notifications, the
  tray and error messages, with dates and numbers written the French way.
  They follow the system's language; Settings → Appearance → *Language*
  chooses another on that device. `life` and `lifed` stay in English
  (decision 0097).
- Translating into another language is a JSON file to fill in:
  `docs/translating.md` explains how, and `go run ./app/locales/i18n
  missing <code>` lists what is left.

### Fixed

- Saving right after typing could show "open …/edits/…: no such file";
  the save itself was fine (decision 0095).

### Upgrading

- No database migration: update the server and the devices in any order.
- `life` and the desktop app on one computer read the same `config.toml`.
  An older `life` warns about the new keys (`[notify]`, `[app.spell]`,
  `vim`, `palette_apps`) and ignores them: update both together.
- Reminders are kept per device: each device that runs v0.8.0 notifies on
  its own, so the phone and the computer both remind you.

## v0.7.0 — Capture and attachments (2026-12-16)

### Import

- `life import --markdown <dir> --type memo|note|project|idea|article`
  imports a folder of Markdown files as any item type, and Settings → Import
  in the desktop app has an "Import as" picker. Frontmatter fills the type's
  fields (a project's `status` and `due`, an article's `url` and `rating`);
  the folders become the category of notes, projects and articles, and one
  tag on memos and ideas (`home/garden`) (decision 0084).

### Attachments

- A popped-out attachment or file of a share fills its window edge to edge,
  with a status bar under it: the file's name, size and details, *Open*,
  *Save…* and *Print* (pictures, PDFs, sheets, documents and text)
  (decision 0085).

### Drawings

- The drawing pad is Excalidraw: shapes, arrows, lines, text and pictures
  besides the pen (pressure kept), on the desktop, the phone and the tablet,
  offline. A drawing is still one SVG attachment that shows as an image and
  opens again; sketches made before open as freehand lines (decision 0088).

### Whiteboards

- A Whiteboards section on the desktop, the phone and the tablet: draw on an
  Excalidraw board and place files on it, pictures as previews and other
  files as cards that open in the app's viewer. A whiteboard is a note
  marked `board: true`, so older apps and the CLI show it as a note with its
  picture (decision 0089).

### Photos and recordings

- Take a photo or record sound from the editor (camera and microphone
  buttons beside the sketch pen), on the desktop, the phone and the tablet:
  check it, then it is attached and inserted at the cursor. The Android app
  asks for the microphone the first time (decision 0087). Photos are up to
  2048 pixels on their longest side. On Linux the camera needs PipeWire
  (`pipewire wireplumber gstreamer1.0-pipewire` on Debian 13).

### Files

- Move files and folders inside a share: *Move to…* (a folder chooser, with
  New folder…), Ctrl/Shift+click to select rows, and dragging onto a folder
  of the list, the folder tree or the path. Nothing is replaced: a name the
  folder already has stays where it was (decision 0086).

### Fixed

- The desktop app: an item's or a journal entry's text fills its pane at
  every window width; below 1600 pixels it stopped at a reading width and
  left a gap on the right.

### Upgrading

- No database migration: update the server and the devices in any order.
- A whiteboard is a note marked `board: true`: an older app shows it as a
  note with its picture. A drawing made in v0.7.0 shows as a picture there
  too, but opens for editing only in v0.7.0 or newer.

## v0.6.0 — Tasks, projects and collections (2026-12-15)

The data model, before the features built on it: tasks are plain CalDAV
again, events, tasks and contacts move between collections, and notes,
projects and articles share a category tree you can reorganise from the CLI
and the app.

### Tasks and projects

- Tasks belong to no project any more: they are plain CalDAV tasks, as
  other CalDAV apps see them. The task form has no Project field, the Tasks
  page no project filter, and `life project tasks`, `life task add
  --project` and `life task list --project` are gone (decision 0077).
- A `project:<id>` category on older tasks stays as an ordinary category:
  `life task list --category project:<id>` finds them.
- A project's task list (`task_list`) is no longer shown or set.

### Categories

- Projects and articles have a category, like notes (`Home / Garden`):
  `life project list --category`, `life project categories`,
  `life article categories`, the category filter of the app's Projects and
  Articles lists, and MCP `project_categories` and `article_categories`
  (decision 0080).
- `life note|project|article categories tree` shows the categories as a
  tree; `mv` renames or moves a category with its lower levels, `rm` removes
  one and moves its items up (or `--to` another, or `--none`), and `add`
  makes an empty category on this device (decision 0081).
- The app's Notes, Projects and Articles have a Tree view next to the list:
  categories with their items, opened and closed like folders. Drag items
  onto a category, or a category onto another; right-click a category to
  make one inside it, rename, move or remove it. On the phone the tree is
  for browsing (decision 0082).
- Ctrl+click and Shift+click select several notes, projects or articles;
  *Actions…* (or a right click) moves them to a category or notebook, adds
  or removes a tag, pins, archives or deletes them, all at once.

### Moving

- `life cal mv`, `life task mv`, `life journal mv` and `life contact mv`
  move one or several objects to another calendar or address book with
  `--to <slug>`, their text unchanged; all of them or none (decision 0078).
- In the app, Ctrl+click and Shift+click select several tasks, events or
  contacts; *Move to…* moves them, or drag them onto a board column or a
  calendar or address book chip. The Calendar and Contacts show their
  calendars and address books as chips that also filter, and a contact's
  page can change its address book (decision 0079).

### Fixed

- Windows: a backup copied to a WebDAV share could race inside Go's
  networking code; the file is now sent without `sendfile`.

### Upgrading

- Update `lifed` first, then the devices: this version migrates the
  database (0006), and an older build refuses a migrated one.
- A project's or article's category cannot be read before v0.6.0: set one
  only once the server and every device run this version.

## v0.5.0 — Devices and backup (2026-12-15)

No data is lost, and a device is easy to add. This release also holds
v0.4.0 (editor, preview and views), which came out only as a pre-release,
v0.4.0-rc.1: see its section in
[CHANGELOG.md](https://github.com/alexandrelamberty/life/blob/master/CHANGELOG.md#v040--editor-preview-and-views).

### Devices

- Admin devices: a device paired with `lifed pair --admin`, or made one with
  `lifed devices admin <id>`, lists the server's devices, revokes them and
  pairs new ones (`life devices`, Settings → Devices) (decision 0070).
- Pair with a QR code: `lifed pair --qr` or an admin device shows it, and
  the app scans it with the camera in Settings → Sync; `life login` takes the
  pairing link too (decision 0071).

### Server backups

- `lifed` backs itself up every day: the database, `lifed.toml` and the
  attachment files, keeping the days you choose (`lifed backups`)
  (decision 0072).
- Restore a backup while `lifed` runs, from the server or from an admin
  device; the devices go on syncing from it (decision 0073).
- Settings → Server on an admin device: the server's backups, back up now,
  download one, the daily time and days kept, restore (`life server backups`)
  (decision 0073).

### This device

- Use a device without a server: Settings → Sync → Use this device only
  (decision 0074).
- Every device backs itself up: its database, `config.toml` and attachment
  files, daily while the app runs, from the Android background job, or with
  `life backups now --due` from a timer. Restore one with `life restore` or
  Settings → Backup when the device is not paired (decision 0074).

### Network shares and Files

- Network shares: SMB, WebDAV, SFTP and local folders, reached by the device
  itself (`life shares`, Settings → Network shares). Passwords stay in the
  keyring, on Android in the Keystore; an SFTP server's key is trusted once
  (decision 0075).
- Backups copied to a share, and restored from it (`life restore
  nas:<name>`), also on a new device (decision 0075).
- **Files** in the menu: a file manager over the shares. A folder tree, each
  file in the viewer attachments get (pictures, PDFs, audio, video, sheets,
  documents, code; Markdown rendered as an item), open, pop out, save a
  copy, attach to an item, upload or drop files, new folder, rename, delete
  (decision 0076).

### Fixed

- Some QR codes were not read when held one way round (decision 0071).

### Upgrading

- Update `lifed` first, then the devices.
- A device paired before this release is not an admin: make your main one
  an admin with `sudo -u lifed lifed devices admin <id>` (`lifed devices`
  lists the IDs).
- Server backups are off until you give them a time:
  `sudo -u lifed lifed backups schedule --at 03:30` (into
  `/var/lib/lifed/backups`, or `--dir` a mounted NAS). Device backups are
  set in Settings → Backup or with `life backups schedule`.

## v0.4.0 — Editor, preview and views

The first release after v0.1.0-rc.1. It holds the work planned as v0.2.0
(website), v0.3.0 (editor and preview) and v0.4.0 (views).

### Website

- The site's name, slogan and license live in the Hugo config, not in the
  app (decision 0051).
- With a site per section, "home" is the main domain's site (decision 0052).
- Switch an existing site between one site and a site per section, with
  `life site layout` or Settings → Website (decision 0053).

### Editor and preview

- A reading layout for the rendered text: GitHub alerts, code with its
  language and a Copy button, heading anchors (decision 0055).
- Tick checklists in the text and in the editor's preview (decision 0054).
- Mermaid and Graphviz diagrams and TeX math, in the app and on the website
  (decision 0056).
- ODS, XLS (Excel 97–2003), DOCX and ODT files shown in the app and on the
  website (decision 0057).
- Render HTML, Markdown and SVG code blocks and files (decision 0058).
- Sketches: draw in an item with a pen (pressure, palm rejection, eraser end),
  saved as an editable SVG (decision 0059).

### Views

- Side columns that resize and hide (decision 0060).
- Item lists sort six ways, with pinned items on top and a status filter
  (decision 0061).
- Ctrl+K opens an item in the window or in the quick viewer (decision 0062);
  the viewers' pin keeps several open (decision 0068).
- Open an attachment in its program, or pop its viewer out into a window of its
  own (decision 0063). A long attachments list scrolls under its heading.
- The calendar shows a range of hours; on the phone, tasks name their list
  (decision 0064).
- Projects list several source code URLs and websites (decision 0065). Update
  `lifed` before the clients: an older server refuses these fields.
- Shopping lists on Today, as task lists (decision 0066).
- Settings → Logs shows the app's log (decision 0067).

## v0.1.0-rc.1 — first public pre-release (2026-12-12)

- `lifed`, the server: sync, CalDAV/CardDAV, backups, Radicale import.
- `life`, the offline-first CLI, with an MCP server (`life mcp`).
- The desktop app for Linux and Windows, and the Android app.
- A Hugo website from published items.
- Install scripts, `.deb`/`.rpm` packages, the `ghcr.io` image and a signed APK.
