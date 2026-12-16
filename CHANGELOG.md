# Changelog

What changed in each release of Life Suite, for the people who use it. One
version covers the whole suite: `lifed`, `life`, the desktop app and the
Android app. The section of a version is the text of its GitHub release
(decision 0069); its pre-releases (`-rc.1`, …) use the same section.

## v0.8.0 — Desktop and writing (unreleased)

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
