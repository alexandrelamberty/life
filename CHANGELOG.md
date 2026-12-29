# Changelog

What changed in each release of Life Suite, for the people who use it. One
version covers the whole suite: `lifed`, `life`, the desktop app and the
Android app. The section of a version is the text of its GitHub release
(decision 0069); its pre-releases (`-rc.1`, …) use the same section.

## v0.12.0 — Publish the website, attachments for assistants (unreleased)

### Website

- Publish a site from its own GitHub repository (decision 0143): `life site
  github <dir> <owner>/<repo>` or Settings → Website sets it up, `life site push <dir>` or
  *Publish* in the Website area builds, commits and pushes it. GitHub Actions
  makes one Docker image of a site in one piece, or one per section with a
  site per section, and a timer on your server pulls the new images.

### Attachments and AI assistants

- An assistant using `life mcp` sees the files attached to an item and can
  read, search, add, change, rename and delete them (decision 0144): a new
  `attachments` toolset, and an `attachments` list on every item it reads.
- Passwords, tokens and keys in those files are hidden from the assistant
  unless you ask to see them. It can replace one without seeing it.
- Deleting or replacing an attachment now deletes its file: on this device at
  once, on your other devices when they sync, on the server within a day. **A
  file deleted by mistake comes back only from a backup.** The first cleanup
  after the update also removes the files of attachments you deleted before.
  Update `lifed` and every device for it to work everywhere.
- Replacing a file also updates links to it in other items, and cover pictures.

### Import

- Importing a folder of Markdown attaches only the files your notes link to.
  The others are listed, and a linked file that may hold a password is pointed
  out; preview first to see both.

## v0.11.0 — Website (2026-12-29)

Write for your website in Life: articles are now your own writing, with
drafts, publish dates and scheduling, and the website has an area of its
own in the app. This release also holds v0.10.0 (bookmarks and feeds),
which came out only as pre-releases: see its section in
[CHANGELOG.md](https://github.com/alexandrelamberty/life/blob/master/CHANGELOG.md#v0100--bookmarks-and-feeds).

### Articles

- An article is something you write for your site (decision 0127): a draft
  until you publish it, with a publish date, a summary (its description on
  the site), a cover picture from its attachments and, for a piece first
  published elsewhere, that address (the page's canonical address).
- Publish with the app's publish button or Status field, `life article
  publish <ref> [--on day]` or the MCP tool `article_set_status`. A later
  date schedules it: the first site build on that day puts it online, and
  every build lists what is scheduled. `unpublish` makes it a draft again.
- Lists filter articles by draft, scheduled or published (`--status`, the
  app's chip, MCP `articles_list`).
- Saved pages to read later are bookmarks: `life bookmark add --later
  <url>`. `life article add` is gone and says so.

### The Website area

- A Website group at the bottom of the menu, under a heading that opens and
  closes it: an overview with a card per website type (drafts, scheduled,
  published), what is scheduled, the latest drafts and, on the desktop, the
  site panel: build, preview, update, the pages a build publishes (decision
  0128). Articles moved there from the item types.
- Settings → Website in three tabs: Site, Sections and Advanced. Sections
  are a table you reorder, edit in a dialog and remove; each change is saved
  at once, so the page files and introductions are never locked.
- Sections can take whiteboards apart from notes; a new site lists
  `/whiteboards/` before `/notes/`.

### Pages

- A new item type, `page`: the site's own pages written in Life (home,
  about, a CV), synced, searched and linked like your notes (decision 0129).
  Its section and path say where it goes; `menu` and `weight` put it in the
  main menu. Published by its status, as articles.
- `life site import-pages <dir>` (or Settings → Website → *Move pages into
  Life…*) moves the pages you wrote in the site folder into Life, with
  their files as attachments, and removes the files: the next build writes
  them from the items. `--dry-run` lists them first.
- MCP: a `pages` toolset.

### News

- A new item type, `news`: short announcements for your site, with an
  optional link to read more (decision 0130), in a `/news/` section on a
  new site (add one to an existing site in Settings → Website → Sections).
  `life news …` and the MCP `news` toolset.

### Work

- A new item type, `work`: your portfolio on the site, in `/work/`, with
  role, client, dates, links, a category and the project it shows (a link
  to the project's page when that is published; decision 0131).
  `life project make-work <ref>` (or ⋯ → Make a work item in the app) makes
  a draft from a project. `life work …` and the MCP `work` toolset.

### Menu and theme templates

- `menu = false` on a section of `site.toml` (Settings → Website →
  Sections → *In the site's menu*) leaves it out of the site's menu; it is
  still built. With a site per section, builds give the theme
  `params.mainURL`, the home section's address, so lunar's title still
  leads home without a Home link (decision 0133).
- A page item keeps the theme template its page file named (`layout`,
  `type`) on the site.
- With a site per section, builds give the home site every published item
  of all sections (`data/feed.yaml`), so its feed covers the whole site;
  `announce: true` on an item lets the theme's feed announce a rewrite
  (decision 0139).

### Galleries and whiteboards on the site

- A new item type, `gallery`: photos for your site, in `/galleries/`
  (decision 0132). Its text is the photo list, one image line each:
  photos you attach join it, captions and order are text. On the site the
  photos are a grid of thumbnails with a lightbox. `life gallery …` and
  the MCP `galleries` toolset.
- Whiteboards on the site can be moved, zoomed and seen full screen; the
  whiteboards and galleries sections start with thumbnails of their pages.
- The pictures a build copies to the site (JPEG, PNG, WebP) lose their GPS
  location; your attachments keep it.

### Elsewhere in the desktop app

- Categories, Feeds, Bookmarks and Files now share one tree: the same look,
  arrow keys, menu and dragging (decision 0138). Feeds nests its folders.
- Drag items onto a category in the tree, and folders onto each other in
  every tree; what you drag sits at the pointer (decisions 0135–0137).
- An item's notebook and category are menus in its breadcrumb, and its type
  one under the title; Details no longer repeats them. The outline stays
  beside the text while you edit (decision 0134).
- Deleting an attachment also takes it out of the item's text.
- Feeds opens faster with many feeds.
- Quick capture, the quick list, the viewers, the palette and popped-out
  files open where the system puts them: the app no longer looks up screens
  to centre them (decision 0141).
- No tray icon any more, nor the app's own one for i3 and polybar (decision
  0142). Closing the window still leaves Life running: start it again to
  see it, and quit with *Quit Life* in the palette or Ctrl+Q.
- On a Linux with a GTK older than 4.14 (Debian 12) the packages no longer
  install, and the app says what it needs instead of ending with
  "undefined symbol".

### Sync

- A notebook created and deleted on one device while its first sync failed
  no longer blocks sync when another device made one with the same name.
  Changes to entries that had been in it stayed on that device, and a
  deleted entry could stay on the others.

### Upgrading

- **Update the server first, then every device.** An older app cannot read
  an article saved by v0.11, or a page, news, work or gallery item, and
  stops syncing until it is updated; nothing is lost.
- Coming from v0.9.0, read the *Upgrading* notes of v0.10.0 too: the same
  order, and the server starts to read your feeds.
- Your existing articles become drafts. Their old reading state, rating and
  site are no longer shown; they stay in the database until the article is
  next saved. Database migrations run by themselves at start and rebuild the
  `items` table once.
- Articles you had published with the globe are drafts now: publish them
  again from the article.
- A build stops when a page item would replace a section page you wrote:
  move your pages in with `life site import-pages` first.

## v0.10.0 — Bookmarks and feeds

Your browser's bookmarks and the feeds you follow now live in Life, next
to your notes: two new item types, a Bookmarks library and a feed reader,
in the desktop app, the Android app and the CLI.

### Bookmarks

- A new item type, `bookmark`: a web link with its folder (`category`), tags,
  your notes, and a read-later state (decision 0112). `life bookmark add
  <url>` refuses an address already saved; `http`/`https`, `www.`, a trailing
  slash and tracking parameters (`utm_*`, `fbclid`…) do not count.
- Import from Firefox, Chrome, Chromium, Brave, Edge or Vivaldi on Linux and
  Windows, or from an exported HTML file: folders become categories, Firefox's
  tags become tags, each address comes in once (decision 0113). `life
  bookmark import` uses the default browser unless told otherwise; `life
  bookmark browsers` lists the profiles; `life bookmark export` writes an
  HTML file any browser imports.
- Browser sync: the Life bookmarks extension keeps a browser's bookmarks and
  yours the same, both ways (decision 0115). A bookmark removed in the
  browser is archived in Life; a sync that would remove many waits for your
  OK (`life bookmark sync allow`). Set it up with `life bookmark sync
  install` or the app's *Browser sync* dialog.

### The Bookmarks screen

- In the menu between Contacts and Files: a library with views that do the
  chores (*All*, *Unsorted*, *Read later*, *Added this week*, *Duplicates*,
  *Broken links*), your folders as a tree with counts, and the top tags
  (decisions 0114, 0119).
- No browser root folders: the folders of the toolbar, the menu and *Other
  bookmarks* show together at the top, and the phone's *Mobile* bookmarks
  stay out of the library. *View options* (⋯) shows where your bookmarks
  come from, with counts, and changes this on each device.
- A table, cards with each page's picture, or folder tiles. One search for
  titles, addresses, notes and `#tags`; paste a link to add it. Select
  several and move, tag, keep to read later, open, archive or delete them,
  with keys; drag rows onto a folder. A bookmark's details show the page's
  description, *Fix URL* for a page that moved and *Merge* for copies.
- A reader column beside the library (desktop) while a bookmark is open,
  closed from its bar: the bookmark you click, under a live preview of its website, scaled down,
  when the site allows it, else the page's picture. Triage shows the same
  preview; a button in its toolbar switches to pictures only.
- Triage files the unsorted ones, oldest first: three suggested folders
  learned from where you filed similar ones (keys 1–3), tags to accept, and
  the others that fit the same folder, to file together. Batch mode groups
  them by suggested folder.
- Link checks (desktop, `app.link_checks`): each address is visited about
  once a month in the background, one site at a time, to find pages gone or
  moved and fetch their picture. `life bookmark check` does it from the
  CLI, `life bookmark merge` merges copies, `life bookmark list --view
  broken` (and `unsorted`, `later`, `week`, `duplicates`) lists a view.
- Site icons next to every bookmark (`app.favicons`).
- Android: one pane at a time, and a link shared from another app becomes a
  new bookmark.

### Feeds

- A new item type, `feed`: RSS, Atom, JSON Feed or a YouTube channel or
  playlist (decision 0116). `life feed add <url>` takes a site's address and
  finds its feed; `life feed discover` lists a site's feeds; `life feed
  import` and `export` read and write OPML.
- The server reads the feeds, every hour by default (`[feeds]` in
  `lifed.toml`), and their entries sync to every device with their read and
  starred state. Entries are kept 90 days, starred ones always. `life feed
  status` shows how each feed was last read; `life feed refresh` reads them
  now. Without a server, feeds get no entries.
- The Feeds screen, with the unread count in the menu (decisions 0117, 0118):
  *Today*, *All unread*, *Starred*, *Read later*, then the feeds by folder
  (new, rename, remove: its feeds go to no folder).
  Entries grouped by day, search, the entry cleaned of scripts and styles
  with its reading time, or the site's own page (*Original*, desktop). Keys
  J/K, M, S, L, V, O. *Read later* saves a bookmark to read; an entry can be
  saved as a note too. Three layouts; in the list and the cards the reader
  opens with a clicked entry and closes from its bar. One pane at a time on
  the phone.
- Videos and podcasts play in mpv, which reads YouTube through yt-dlp
  (decision 0120). On the desktop, a video's picture, *Play*, the entry's
  menu and P start it; Open in the browser stays. `life feed play <entry>`
  does the same in the terminal (`--print` shows the command). `[player]` in
  `config.toml` (Settings → Configuration → Video player) sets the player,
  the quality, a yt-dlp format and program, and an mpv settings folder of
  your own.
- *Manage feeds*: which feeds are healthy, failing or silent, and a table to
  set how often each is read, hide rules (a new entry whose title has one of
  the words arrives read), mute, rename, move or unsubscribe, several at
  once. A feed opened anywhere else (a notebook, search) opens here
  (decision 0122).
- `life feed entries`, `life feed read` and `life feed mark` in the CLI; the
  MCP server lists, reads and marks entries too.

### Elsewhere in the desktop app

- The menu: the item types come under a line, without the *Items* heading
  or *All*, in the order Ideas, Memos, Notes, Projects, Articles,
  Whiteboards.
- The menu no longer lists the notebooks: the Notebook chip of the item
  lists picks one, and Settings → Collections makes, renames and colours
  them.
- A network share can be hidden from Files, such as the one the backups
  go to: *Hide in Files* in Settings → Network shares, or `life shares
  hide <name>` (`show` brings it back; `life shares` has a FILES column).
  The backups and the CLI still use it (decision 0123).
- A Shopping screen: Today's "to buy" chip led to an empty page; it now
  opens the shopping lists side by side, where an item is added, ticked or
  dragged to another list. A button in Today's Shopping panel opens it too;
  it is not in the menu (decision 0124).
- Today's "n overdue" opens the Tasks screen on the Overdue tab with the
  task due longest ago selected (it opened the Open tab, nothing selected).
- The task drawer's title wraps onto more lines instead of being cut off.
- A logo of its own: the desktop app, the Linux packages, the
  Windows installer, the Android launcher (now an adaptive icon, themed on
  Android 13) and the browser extension show the green "L." tile instead
  of Wails' "W" (decision 0125).

### Upgrading

- **Update the server first, then every device.** The new item types need
  both: an older app stops syncing when it pulls a bookmark or a feed
  ("unknown item type") until it is updated, and an older server refuses
  them. Bookmarks or feeds a device made before its server was updated are
  sent again by themselves once the server's version changes (decision
  0121); Conflicts → *Rejected by the server* → **Send again**, or `life
  sync retry`, does it at once.
- Database migrations run by themselves at start: the server's `items`
  table is rebuilt once (well under a second for a few thousand items) and
  gets the feed entries; clients also get browser sync's state and the link
  checks' results, which stay on that device.
- Feeds are read by the server: it makes outgoing requests to every feed
  address, local network ones included. `feeds.enabled = false` in
  `lifed.toml` turns that off.
- Bookmarks and feeds are not in the *All* items list; search and the
  notebooks (`bookmarks`, `feeds`, made on first use) still show them.
- The Firefox extension is not signed by Mozilla yet: Firefox loads it as a
  temporary add-on, or in Developer Edition and Nightly with signatures
  off. The Chromium family loads it unpacked with Developer mode on. After
  updating Life, run `life bookmark sync install` again and reload the
  extension.
- A browser that syncs its own bookmarks between computers should be synced
  with Life on one computer only.
- Left for later: fetching an article's full text, notifications
  for new entries, and a Mozilla-signed Firefox extension.

## v0.9.0 — Redesign (2026-12-18)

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
