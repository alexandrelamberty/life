# Features

What Life Suite does today, part by part. Planned features are in the
[specification](SPEC.md); how to use each one is in [setup.md](setup.md).

## Items: notes, memos, ideas, projects, articles, pages, news, work, galleries, bookmarks, feeds

- `life` manages memos, notes, ideas, projects, articles, pages, news, work, galleries, bookmarks and feeds in a local SQLite
  database: create, list, show, edit in `$EDITOR`, change fields with `set`,
  archive, delete, convert between types, promote an idea to a project.
- Editing is crash-safe: `life recover` finishes edits left behind.
- Lists sort by change, creation or title, either way round (`--sort title-desc`),
  with pinned items first if asked (`--pinned-first`).
- Full-text search with filters, tags, links and backlinks.
- Articles are your own writing for the website: a draft until you publish
  it, with a publish date (a later one schedules it), a summary, a cover
  picture and, for a piece first published elsewhere, its address. Articles
  saved before v0.11 are drafts. `life bookmark add --later <url>` saves a
  page to read later (`life article add` is gone).
- Pages are the website's own pages written in Life (home, about, a CV): a
  section and a path say where each goes, `menu` puts it in the main menu.
  `life site import-pages` moves the pages you wrote in the site folder in.
- News are short announcements for the website, with a link to read more,
  in a `/news/` section of their own.
- Work items are the website's portfolio, in `/work/`: role, client, dates,
  links, and the project a work shows (a link to it when the project is
  published). `life project make-work` or the project's ⋯ menu makes one
  from a project.
- Galleries are photos for the website, in `/galleries/`: the photos you
  drop on one (or `life gallery attach`) line up in its text, one line
  each, with a caption you write; the site shows them as a grid with a
  lightbox.
- On the website a whiteboard can be moved, zoomed and seen full screen,
  and the whiteboards and galleries sections show their pages as
  thumbnails. Pictures go on the site without their GPS location.
- Projects list where their source code is and their websites
  (`sources`, `websites`), shown as links in the app and on the website.
- Bookmarks are web links with the folder they are kept in (`category`) and a
  read-later state (`read_status: unread`); feeds are the RSS, Atom, JSON Feed
  or YouTube feeds to follow. `life bookmark add <url>` and `life feed add <url>`
  refuse a URL already saved (`http`/`https`, `www.`, a trailing slash and tracking
  parameters do not count).
- `life bookmark import` reads the bookmarks of Firefox, Chrome, Chromium, Brave,
  Edge or Vivaldi (Linux and Windows; the default browser unless one is named,
  `life bookmark browsers` lists the profiles) or of an exported HTML file, with
  their folders as categories (`Toolbar / Dev`) and Firefox's tags, each URL once;
  `life bookmark export` writes an HTML file any browser imports.
- The app's Bookmarks screen (in the menu between Contacts and Files; decision 0119)
  is a library: views that do the chores (All, Unsorted, Read later, Added this
  week, Duplicates, Broken links), the folder tree with counts, and the top tags.
  The browsers' root folders are left out: the folders of the toolbar, the menu and
  Other bookmarks show together at the top (`AI`, not `Toolbar › AI`), and the
  phone's Mobile bookmarks stay out of the library, while the bookmarks keep their
  roots for import, export and browser sync. *View options* shows where the
  bookmarks come from, with counts, and changes this per device: which roots show,
  and whether they show as folders.
  A folder shows its path and its bookmarks, subfolders included or not, as a
  table, cards with each page's picture, or folder tiles. One search covers
  titles, addresses, notes and `#tags`, and a pasted link offers to add it. Filter
  by tag, site, status or date added; sort by folder, title, site, date, tags,
  link or last opened. Click a row for its details, on the desktop in a reader column beside
  the library (*Hide the reader* in its bar closes it; *Hide the list* in the library's
  header hides the folders) under a live preview of the website, when the site
  allows it, or the page's picture (on the phone they open under the row); triage shows the same preview, and a button
  there turns the live page off. The details: description, read status,
  note, links, *Fix URL* for a moved page, *Merge* for copies of one address.
  Ctrl- or Shift-click to select, then move, tag, keep to read later, open,
  archive or delete them all at once, with keys (M, T, L, O, A, Del); drag rows
  onto a folder, or a folder onto another. Each site's icon is shown (`app.favicons`). Add bookmark fetches
  the page's title and points out a URL saved already. On the desktop, the ⋯ menu
  imports from a browser profile or a file, exports an HTML file and sets up
  browser sync.
- Triage (Unsorted) files the bookmarks without a folder, oldest first: the page,
  where it came from (an import, a shared link, the CLI, a feed…; `added_via`),
  three suggested folders learned from where you filed similar ones (keys 1–3),
  tags to accept, and the other unsorted ones that fit the same folder, to file
  together. Enter files, L keeps to read later, A archives, D deletes, S skips,
  Ctrl+Z undoes. Batch mode groups them all by suggested folder.
- Link checks (desktop, `app.link_checks`, on by default) visit each bookmarked
  address about once a month in the background, one site at a time. They find
  pages that are gone or moved and fetch each page's description and picture.
  What they find stays on that device. `life bookmark check` does the same
  from the CLI, `life bookmark merge` merges copies of one address, and
  `life bookmark list --view broken` (or `unsorted`, `later`, `week`,
  `duplicates`, `archived`) lists a view.
- On Android, Bookmarks shows one pane at a time and a link shared from another
  app becomes a new bookmark; links are not checked there. Bookmarks and feeds
  are not in the All items list (search and notebooks still show them).
- Browser sync (decision 0115): the Life bookmarks extension for Firefox and the
  Chromium family (Chrome, Chromium, Brave, Edge, Vivaldi), on Linux and Windows,
  keeps the browser's bookmarks and yours the same both ways: titles, URLs and
  folders (categories). A bookmark removed in the browser is archived in Life; one
  archived or deleted in Life leaves the browser. `life bookmark sync install` (or
  the app's Browser sync dialog) sets it up; a sync that would remove many bookmarks
  waits for `life bookmark sync allow`. A Mozilla-signed Firefox build is *later*.
- `life feed add <url>` takes a feed's address or a site's (decision 0116): it finds
  the site's feed (the page's feed links, a YouTube channel's or playlist's videos,
  or the usual addresses such as `/feed`) and fills in its title, kind and site.
  `life feed discover <url>` lists a site's feeds; RSS, Atom, JSON Feed and YouTube
  are read. `life feed import` and `life feed export` read and write OPML, as feed
  readers do. New feeds go to the notebook `feeds`.
- The server reads the feeds (decision 0116), every hour by default, and their
  entries (posts, episodes, videos) sync to every device with their read and starred
  state; entries are kept 90 days, starred ones always. `life feed status` shows how
  each feed was last read, `life feed refresh` asks for a read now. Without a server,
  feeds get no entries.
- The app's Feeds screen (decisions 0117, 0118, in the menu between Bookmarks and
  Files with the unread count) has Today, All unread, Starred and Read later, then the
  feeds by folder, folders inside folders (drag feeds onto a folder to move them, a folder onto another to nest it or onto
  *No folder* for the top; a folder's right-click menu
  renames or removes it, its feeds going to no folder). Entries are grouped by day,
  newest or oldest first, and can be searched; the entry shows with its reading time
  and progress, its HTML cleaned of scripts and styles, a YouTube video as its
  picture, or on the desktop the site's own page (Original). Opening an entry marks it
  read; J/K, M, S, L, V and O move, mark, star, read later, switch to Original and
  open it in the browser. Read later saves a bookmark marked unread; an entry can
  also be saved as a note or a bookmark. Three layouts: list and reader, cards, the
  reader alone. In the list and the cards the reader shows only once an entry is
  clicked, and *Hide the reader* in its bar closes it; *Hide the list* in the
  entries' header (or Ctrl+B) hides the feeds column. On the
  phone it shows one pane at a time.
- Videos and podcasts play in a player on the computer (decision 0120): mpv by
  default, which reads YouTube through yt-dlp. On the desktop, a video's picture,
  Play in the reader's bar or next to an audio or video file, *Play in mpv* in the
  entry's menu and P start it and mark it read; Open in the browser stays. `[player]`
  in `config.toml` (Settings → Configuration → Video player) chooses the player, the
  quality (up to 2160p … 360p, or sound only), a yt-dlp format and program, and an mpv
  settings folder of your own. Off, or without the player installed, videos open in
  the browser as before. The phone opens them in YouTube or the browser.
- A feed is edited in *Manage feeds* (decision 0122): a feed opened from a notebook,
  All, search or a link opens its settings there.
- Manage feeds (decision 0118) shows which feeds are healthy, failing (from the
  server), silent for 60 days, and how many entries wait unread, then a table of the
  feeds with their folder, unread count, posts a week and last read. A feed's row
  sets how often it is read, whether it opens in Original, hide rules (a new entry
  whose title contains one arrives read) and mute (left out of the unread lists);
  feeds can be renamed, moved, read now or unsubscribed, alone or several at once.
  Add feed finds a site's feeds and shows how often each posts and its latest titles;
  on the desktop OPML is imported and exported.
- `life feed entries` lists the entries (unread ones by default), `life feed read`
  prints one as text and marks it read, `life feed play` plays one's video or audio
  in the player of `[player]` (`--print` shows the command), `life feed mark` marks entries read, unread,
  starred or not (`--all` marks a feed's, a category's or older ones read); both
  leave muted feeds out unless one is named. MCP's
  `feeds` toolset lists, reads and marks entries too. Bookmarks and feeds are not
  published on the website.
- Notes, projects, articles, bookmarks and feeds have a `category` (`Software / Go`), each type
  its own: `life note list --category`, `life project categories`.
  `life <type> categories tree|add|mv|rm` shows the tree, makes an empty
  category (kept on that device), and renames, moves or removes a category
  with everything below it.
- Attachments: `life <type> attach` adds files (up to 50 MB) to an item,
  `life attachment get|open|rm` uses them. Files sync through the server and are
  downloaded when first needed (or all of them, with `sync.attachments = "all"`);
  exports include them; `lifed check --blobs` verifies them. Deleting one deletes
  its file on this device, on the others when they sync, and on the server within
  a day; only backups keep it.
- `life export` writes everything as Markdown files (optionally committed to git);
  `life import` reads them back without overwriting anything.
- `life import --markdown <dir>` brings a folder of Markdown files in as notes,
  or with `--type` as memos, projects, ideas, articles, bookmarks or feeds: frontmatter fields
  (a project's status, an article's or bookmark's url), a category from the folders (a tag on
  memos and ideas), the files they link to and links between them. Files nothing
  links to are listed and left out, and files that may hold credentials are pointed
  out; the desktop app does it
  from Settings → Import, with an "Import as" picker.
- `life doctor`, `life config`, shell completion, `--json` output.

## Calendars, tasks, journal and contacts

- `life cal agenda|add|show|edit|rm` (recurrences expanded, offline),
  `life task add|list|done|…` (tasks belong to no project), `life journal today|new|list|…`
  and `life contact list|find|new|…` (`find` matches the company too, and names
  without accents). Dates like `fri 2pm` or `+3d`; edits in
  `$EDITOR` change only the properties you touched.
- Vim keys in the desktop app's editor (opt-in, `:w`, `:q`, `:q!`), and
  word completion (Ctrl+N, Ctrl+P) from the text and the dictionary.
- Spell checking in the desktop app's editor with Hunspell: English built
  in, LibreOffice and system dictionaries added, `lang: fr` per item,
  suggestions and your own words on right-click; code and links are left
  alone.
- Notifications in the desktop and Android apps: event and task alarms, tasks and memos
  due, what is past due, and sync problems; open, snooze or complete a task
  from the notification; Settings → Notifications chooses.
- `life reminders` lists what reminds you next: event and task alarms (as
  other CalDAV clients set them), tasks and memos due, and each morning what
  is past due; `[notify]` in `config.toml` chooses.
- `life cal|task|journal|contact mv <ref>… --to <slug>` moves events, tasks,
  journal entries and contacts to another calendar or address book, several
  at once, their iCalendar and vCard text unchanged.
- Calendars, task lists, journals and address books sync to `life` too, and
  merge property by property with what phones write over CalDAV/CardDAV.
- `life collections default` keeps this device's default collections in the
  database; with several that fit and none the default, `life` lists them.
- Search, links, `life collections`, export and import cover events, tasks,
  journal entries and contacts.

## Server and sync

- `lifed serve` runs the sync server over HTTPS; `lifed pair` and
  `lifed devices list|revoke` manage devices; `lifed migrate` creates or
  upgrades the database.
- Admin devices (`lifed pair --admin`, `lifed devices admin <id>`) manage the
  server's devices from the device: `life devices` lists them, revokes one, or
  makes another an admin.
- Settings → Server on an admin device (desktop and phone): the server's
  backups, back up now, download one (desktop), its schedule and backup
  folder, and restore one while the server runs.
- Pairing with a QR code: an admin device shows one (Settings → Devices → Pair
  a device, `life devices pair --qr`), or the server does (`lifed pair --qr
  --url …`); the app scans it in Settings → Sync, and `life login` takes its
  link.
- `life login` pairs a device (token in the OS keyring); every change syncs right
  after, offline changes wait in the outbox, and `life sync` syncs on demand.
  `life sync retry` sends changes the server rejected again, after a server update;
  a device also does it by itself when the server's version changes (decision 0121),
  and the app's Conflicts screen groups them by error with a Send again button.
- Merging never loses data: different fields and different lines merge; the
  same field changed twice keeps the first and records the other
  (`life conflicts`); clashing lines go to a conflict copy; an edit beats a
  delete. Editing an item that a sync changed meanwhile merges too.
- `lifed serve` also serves CalDAV and CardDAV under `/dav/` (calendars, task
  lists, journals, address books; time-range queries with recurrence;
  sync-collection). Objects are stored byte for byte.
  `lifed devices add-dav <name>` creates an app password for a DAV client.
  DAVx⁵ and Thunderbird are tested.
- `lifed import radicale` imports a Radicale user's calendars and address
  books; it can be run again, and reports every reject with its reason.
- `lifed serve` backs the server up every day at the time you set (`lifed
  backups schedule`): the database, `lifed.toml` and the attachment files, each
  file copied once; old backups are removed after the days kept.
- An admin device lists, makes, schedules, downloads and restores the
  server's backups (`life server backups`); a restore runs while the server
  does, keeps the devices as they are and copies back attachment files.
- A device used without a server ("This device only") backs itself up:
  `life backups` and Settings → Backup list, make and schedule backups of the
  database, `config.toml` and the attachment files (a daily time, days kept,
  any folder: another disk, a mounted NAS share); `life backups now --due` from
  a timer, the app while it runs, and the Android background job make the daily
  one; `life restore` and Settings → Backup → Restore… put one back while the
  app runs. A paired device backs up too, but restores the server's backup.
- Network shares: a device reaches a NAS or another machine by itself over SMB
  (2 and 3), WebDAV or SFTP, or uses a local folder (`life shares`, Settings →
  Network shares); passwords stay in the keyring, SFTP host keys are trusted
  once and checked after. Each backup can be copied to a share, which keeps the
  same days, and restored from it (`life restore nas:<name>`), also on a new
  device. A share can be hidden from Files (the backups' one, say; `life shares
  hide`, or *Hide in Files* in Settings); the backups still go there.
- `lifed collections`, `lifed check` (integrity), `lifed backup` and
  `lifed restore` (new epoch; clients resend what the backup lacks),
  `lifed export --git`; a systemd unit, Dockerfile, Compose file, Litestream
  config and a nightly backup timer in `deploy/`.

## Desktop app (`life-desktop`)

- Shows and edits the same database as `life`: today, items with properties and
  backlinks, an editor with live preview and `[[` completion, tasks, a
  day/week/month calendar, journal, contacts, a Ctrl+K palette (commands and
  search), conflicts, pairing and background sync.
- Attachments in the text open in their program, or pop out into a floating
  window of their own with Life's viewer (sheets, PDFs, documents, text…),
  edge to edge, with a status bar to open, save a copy or print the file.
- Ctrl+K opens a found item in the window or in the floating quick viewer
  (your choice; Shift+Enter the other way); pin the viewers to keep several
  notes open side by side, each in its own small window.
- Files, in the menu: a file manager over the network shares. Browse the
  folders in a tree, see a file in the viewer an attachment gets (sheets,
  documents, PDFs, media, code; Markdown rendered as an item), open it in its program, pop it out,
  save a copy, attach it to an item, upload (or drop files on the list), make
  folders, rename, move and delete; on the phone too, without open, pop out and save.
  Move to… picks a folder of the share; on the desktop select rows with
  Ctrl/Shift+click or their check boxes and drag them onto a folder of the
  list, the tree or the path. Each share shows its protocol and whether it
  answers, and how full it is; system folders (#recycle, @eaDir, ._DAV, dot
  folders) are hidden until Show; pin the folders you go back to. Sort the
  list by name, kind, size or date, or switch to a grid; search in the folder
  by name or tag; download, move, link or delete the selection at once. A PDF
  shows thumbnails, the page and a zoom. Give a file tags and link it to
  notes, tasks, events or contacts ("Linked to"); pins, tags and links are
  kept on this device.
- Settings → Backup: this device's backups, made daily while the app runs or
  on demand, copied to a network share if you like, and restored (also from
  the share) after typing the backup's name; Settings → Network shares adds
  SMB, WebDAV, SFTP and folder shares; Settings → Sync → Use this device only,
  for a device without a server.
- Settings → Logs shows what the app reports about itself (sync runs that
  changed something or failed, errors), kept in a capped `app.log`.
- Today: the day at a glance (late tasks, events, things to buy, the last
  journal entry), a quick capture of a memo, task, idea or note, unsaved
  edits with Resume and Discard, tasks in Overdue / Today / Upcoming tabs
  with move to today and snooze (one or all), the day as a timeline with a
  line at the time now, the journal's week and today's entry written in
  place, and pinned items.
- Shopping lists on Today: task lists you add to at home and tick off in the
  shop, several of them shown together with duplicates merged, synced like
  any tasks.
- A Shopping screen, opened from Today's "to buy" chip or the Shopping
  panel: the shopping lists side by side, an item dragged from one list to
  another, ticked off, or brought back from "bought this week".
- The calendar's day and week views can show only your hours (`06:00-22:00`),
  fitted to the window, with the events outside counted at the edges.
- The Calendar has a small month, calendars you hide or show on the device,
  the next events and the tasks to schedule beside the week; all-day events
  span their days, tasks due show as chips, a line marks the time now; drag
  over the hours to add an event, click one for a card with its details.
  Drag a task onto the week to block time for it (an event other CalDAV
  apps see linked to the task); ticking the block completes the task.
- The Journal opens on today's entry, ready to type and saved as you go.
  Beside it: a search over every entry, a month with the days you wrote,
  your best streak and days since the last entry, and the entries by month.
  Give the day a mood (Rough to Great) and tags; add sections (Highlights,
  Grateful for, Tomorrow, Lessons…) with one click. *This day* shows what
  you did in the app that day (tasks done, notes edited, memos, events) and
  *Insert* writes it into the entry as links; it also shows the entry's
  links, the same day in earlier years, and your last entry. Mood and tags
  are stored in the entry itself, so other CalDAV apps keep them.
- Contacts: search by name, e-mail, phone or company; All, Starred and one
  chip per address book; letter headers, avatars and an A–Z rail. A contact
  shows its role, company and tags, and Call, Message, E-mail, Directions
  and Share vCard; phones and e-mail addresses with their type (mobile,
  work…) and the primary one; the birthday with the age and a countdown;
  what is linked to it (link a note from there), the next birthday and the
  people at the same company. A banner says when another contact, in any
  address book, has the same phone, e-mail or name: Compare them, or say
  they are not the same. Star a contact from its name; the star is a
  `starred` category, so CardDAV apps keep it. The map preview, birthday
  reminders and merging duplicates are *later*.
- Side columns you resize by dragging their edge (the Calendar's left column
  too), and hide: Ctrl+B the list,
  Ctrl+Alt+B an item's details (and the journal's This day).
- Item lists sorted by change, creation or title, either way round, with
  pinned items on top if you like, and filtered as you type (words in the
  title or text, `#tag`) and with chips: notebook, tag, category (or none),
  status for ideas, projects and articles (draft, scheduled, published), archived state, when they changed
  (today, this week, month or year) and pinned only; each type remembers its
  order. Rows are grouped by date and show the start of the text (links as
  the titles they point to), the category, status and tags.
- An item reads like a page: a breadcrumb, Read / Edit, the word count and
  reading time, tags you add and remove under the title, and a Details
  column with the properties, an outline that follows your reading and your
  editing, links and backlinks in one list, and attachments you drop on it;
  deleting one takes it out of the text too.
- The menu counts what each entry holds (today's tasks, open tasks,
  contacts, each type). Under a line, the item types: Ideas, Memos, Notes,
  Projects, Whiteboards. At the bottom, above sync and settings, Website:
  its overview, Articles, Pages, News, Work and Galleries; its heading
  opens and closes it (kept on the device; closed, the heading is marked
  while a website list is shown). All items
  together are in search.
  Notebooks are not in it: the lists'
  Notebook chip picks one, Settings → Collections makes one. *Save this filter in the menu* on a
  filtered list adds it under Saved filters, with its count; right-click one
  to rename, move or delete it. Saved filters stay on the device.
- Settings → Collections offers the palette's colours for a notebook,
  calendar or address book; one without a colour shows a palette colour.
- A quick-capture window (`life-desktop --capture`), a quick list of one item type with a quick
  viewer (`life-desktop --list memo`, `--view <id>`), and the palette in a
  window of its own (`life-desktop --palette`).
- In English or French: the system's language, or the one chosen in
  Settings → Appearance → Language on this device. Dates, numbers and
  notifications follow it. Other languages can be added: see
  [translating.md](translating.md).
- On Linux, if you like, the palette opens your applications too: two
  letters of a name, a generic name or a keyword, and Enter. Bound to a
  shortcut, `life-desktop --palette` is an application launcher.
- Paste or drop files into the editor to attach them; images show in the text,
  and `{{< attachment <id> >}}` shortcodes play audio and video and show PDFs,
  CSV/XLSX/ODS/XLS sheets, DOCX/ODT documents, text files and STL 3D models.
- The rendered text has a reading layout of its own: GitHub-style alerts
  (`> [!NOTE]`, `[!TIP]`, `[!WARNING]`…), code blocks with their language and
  a Copy button, and `#` links on headings that `[see](#heading)` links follow.
- Drawings on Excalidraw: a pen (pressure, palm rejection), a finger or the
  mouse, shapes, arrows, text and pictures, saved as an SVG attachment you
  can open and edit again; older sketches open as freehand lines.
- Whiteboards: a screen of their own with a gallery of thumbnails and a
  search that reads the words on the boards; Excalidraw in the app's style
  on a dotted grid, saved by itself; title, notebook and tags edited in
  place; sticky notes, frames, the note's files as cards or previews (each
  opening in the app's viewer) and links to notes; Present frame by frame
  and Export as SVG, PNG or a PDF with a page per frame. A board is a note,
  so it syncs, exports and shows everywhere as a picture. The minimap is
  *later*.
- Photos and sound recordings taken in the editor (camera and microphone
  buttons), checked, then attached and inserted at the cursor; desktop,
  phone and tablet.
- ` ```html render `, ` ```markdown render ` and ` ```svg render ` blocks,
  and attached HTML, Markdown and SVG files, show what they render to,
  sanitised.
- Mermaid and Graphviz diagrams (` ```mermaid `, ` ```dot `) and TeX math
  (`$…$`, `$$…$$`) are drawn in the app, offline, and on the website.
- Checklists (`- [ ] milk`) tick in an item's text and in the editor's
  preview; only the character between the brackets changes.
- Code blocks marked ` ```bash run ` get a Run button, with the output below,
  once turned on.
- Settings → Configuration changes every `config.toml` setting, keeping the
  file's comments. A Collections page manages notebooks, calendars and address
  books and the defaults; with no default the app asks which collection to use.
- Tasks is a board with a column per task list (chosen in Settings → Tasks),
  or a list: tabs with counts (open, due today, overdue, upcoming, no date,
  done), filters by text, priority and tag, cards that show how late a task
  is, and "done this week" folded under each column. Drag a task to another
  column to move it. The selected task opens in a drawer where every change
  saves at once: priority, due date with quick picks, tags, notes, and
  subtasks with their progress (child tasks other CalDAV apps understand).
- Moving: Ctrl+click (⌘+click) selects several tasks, events or contacts,
  Shift+click a range, Escape clears. *Move to…* moves the selection, or drag
  it onto a board column or a collection chip. The Calendar and Contacts show
  their calendars and address books as chips that also show one alone; a
  contact's page changes its address book.
- Notes, Projects and Articles show their items as a list or as a tree of
  their categories, with the same header, filters and order: the items under
  their categories, counts that include the categories below, empties greyed
  or folded into one line, + and ⋯ on hover, drag a category onto another
  to nest it or items onto a category to file them there, and a menu (new subcategory, rename, move, merge, show its
  items, pin to the sidebar, delete) with keyboard shortcuts. In both
  views, Ctrl+click and Shift+click select items for *Actions…*: move to a
  category or notebook, add or remove a tag, pin, archive, delete. The phone
  shows the tree to browse.
- Used and tested on Linux; the Windows build is being tested. On macOS it
  builds from source.

## Android app (`life-android`)

- Runs on an Android phone or tablet with a touch layout (tabs, sheets, a plain
  editor with a toolbar, a two-week agenda, swipe to complete) and its own
  database.
- Pairs with `lifed` and syncs on start, on return to the app, after changes,
  when the network comes back, and about every 15 minutes while closed (a
  WorkManager job); the token is kept in the Android Keystore.
- Notifications as on the desktop, also while the app is closed: event and
  task alarms, tasks and memos due, sync problems; snooze or complete a task
  from the notification.
- In the phone's language when it is French, or the one chosen in
  Settings → Appearance.
- Share a link from another app to Life to save it as a bookmark.

## Website

- Articles go on the website by their status: `life article publish <ref>
  [--on day]` (or the app's publish button or Status field) publishes one
  today or on a later day, which schedules it until the first build on that
  day; `unpublish` makes it a draft. Its page gets the publish date, the
  summary as description, the cover and the canonical address.
- `life <type> publish <ref>` (or the globe button in the app) marks memos,
  notes, ideas, projects and whiteboards for a website. Tasks, events, the
  journal, contacts, bookmarks and feeds never go on it.
- `life site init|theme|build|serve|layout` makes a Hugo site of them, one
  section per type, whiteboards apart from notes (or per notebook), pages
  at the places they name (the home page, `/about/`, `/notes/cv/`), with a theme from git, an archive or a
  folder (Hugo required), page sections you write yourself, a generated menu,
  the site's name, slogan and license in the Hugo config, where themes read
  them (`init --title --description --license`), and optionally a Hugo site per
  section for (sub)domains (`init --domains`, or `life site layout` to switch
  an existing site). Each build lists what is scheduled. With a site per
  section, the home site's feed can list the items of all of them.
- `life site github` and `life site push` publish a site from its own GitHub
  repository: GitHub Actions builds one Docker image for a site in one piece,
  or one per section, and a timer on the server pulls them (decision 0143).
  The app does both: Settings → Website connects the repository, *Publish* in
  the Website area pushes.
- The app's Website area: an overview with drafts, scheduled and published
  counts per type, what is scheduled, the latest drafts and, on the desktop,
  the site panel (build, publish to GitHub, preview in the browser, update, stop, the pages a
  build publishes). Settings → Website sets the site up in three tabs: Site
  (folder, new site, Hugo, theme, *Move pages into Life…*), Sections (a table: move, edit, remove, the
  introduction or a page section's files) and Advanced (Hugo configs, the
  layout).

## AI assistants (MCP)

- `life mcp` serves MCP tools on stdio for an AI assistant (Claude Code:
  `claude mcp add life -- life mcp`), on the local database, offline.
  `[mcp]` in `config.toml` picks the toolsets and read-only mode, and
  `life mcp tools` lists them.
- Toolsets for notes, articles, memos, ideas, projects, bookmarks and feeds list,
  search, read, create, change and archive them (publish or schedule an article, promote an
  idea, list the read-later bookmarks).
- Tasks, calendar, journal and contacts are listed (open or overdue tasks, the
  agenda, entries by day, contacts by name or phone), read, created and changed
  field by field, keeping the rest of the iCalendar or vCard as it was (complete
  a task, add to the day's journal entry).
- Attached files are listed with their item, and text files are read, searched,
  created, changed and deleted. Passwords, tokens and keys are hidden unless you
  ask to see them, and the assistant can replace one without seeing it.
- An update is refused when the item changed since the assistant read it. Only
  attachments can be deleted; that tool is marked destructive, so the assistant's
  app can ask you first.

## Releases

- A version tag builds every part on GitHub Actions into one GitHub release with
  `install.sh` and `install.ps1`, `SHA256SUMS` and build provenance; `lifed` also
  as `.deb`, `.rpm` and the image `ghcr.io/alexandrelamberty/lifed`
  ([decision 0050](decisions/0050-releases.md)).
- Every push to `master` updates the `edge` pre-release and the `lifed:edge`
  image. The first release is `v0.5.0` (2026-12-15); `releases/latest` and
  `lifed:latest` follow the last release, never a pre-release.
