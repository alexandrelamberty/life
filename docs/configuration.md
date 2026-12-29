# Configuration

Reference for the client (`life`) and server (`lifed`) settings. The rules behind
these choices are in [decision 0005](decisions/0005-config-loading.md).

## Client: `life`

### File locations

| Platform | Config (`config.toml`, `templates/`) | Data (`life.db`, `blobs/`) | State (`edits/`) |
| --- | --- | --- | --- |
| Linux, BSD | `~/.config/life` | `~/.local/share/life` | `~/.local/state/life` |
| macOS | `~/Library/Application Support/life` | same as config | `…/life/state` |
| Windows | `%APPDATA%\life` | `%LOCALAPPDATA%\life` | `%LOCALAPPDATA%\life\state` |
| Android app | `files/config` in the app's storage | `files/data` | `files/state` |

`XDG_CONFIG_HOME`, `XDG_DATA_HOME` and `XDG_STATE_HOME` replace the matching base
directory on every platform, but only when set to an absolute path.

The Android app keeps everything in its private storage
(`/data/user/0/org.lifesuite.android/files`), which no other app reads; there
is no way to edit its `config.toml` on a phone without root except
`adb shell run-as org.lifesuite.android` on a debug build. It takes the time
zone from the phone (Go cannot find it there) unless `config.toml` sets one.

### Overrides

| Setting | Precedence (first wins) |
| --- | --- |
| Database path | `--db <path>`, then `LIFE_DB`, then `<data>/life.db` |
| Editor | `editor` in `config.toml`, then `$VISUAL`, then `$EDITOR`, then `vi` (`notepad` on Windows) |
| Desktop app's external editor | `app.editor`, then the editor above |
| Everything else | `config.toml`, then the defaults below |

### `config.toml`

```toml
server_url  = "https://lifed.example.ts.net"  # https only; the default URL for `life login`
editor      = "nvim"                          # command line; may include arguments
date_format = "2006-01-02"                    # Go time layout
week_start  = "monday"                        # monday … sunday
timezone    = "Europe/Brussels"               # default: the system's zone

[sync]
auto        = true     # sync right after each command that changes something
attachments = "lazy"   # "all": download every attachment file after each sync

[defaults]             # collection slugs used when a command names none; usually
                       # set with `life collections default` or the app instead
notebook    = "inbox"
calendar    = ""
task_list   = ""
journal     = ""
addressbook = ""

[app]                  # the desktop app only
editor = "foot -e nvim"  # "Edit in $EDITOR"; a terminal editor needs a terminal around it
vim    = false           # Vim keys in the editor

[app.calendar]         # the desktop and Android apps
hours = "06:00-22:00"  # the part of the day the day and week views show; "" = all of it

[app.spell]            # spell checking in the editor (desktop app only)
enabled  = true
language = "en"        # en, fr, en_GB…; an item's lang: field wins

[app.run]              # code blocks marked "<language> run" (desktop app only)
enabled = false
timeout = "60s"
[app.run.languages]    # the program for each language; the code is its last argument
node = ["node", "-e"]  # adds a language
sh   = []              # an empty list turns a default language off

[notify]               # reminders: `life reminders` and the apps' notifications
events       = true    # an event's alarms
tasks        = true    # a task's alarms, else its due time
memos        = true    # a memo's due date
overdue      = true    # each morning, what is past due
sync         = true    # conflicts, sync or backups failing (the apps)
event_before = ""      # e.g. "15m": before events without an alarm
day_time     = "09:00" # when a day's reminders come

[mcp]                  # `life mcp`, the MCP server for AI assistants
toolsets  = []         # by name; empty = all
read_only = false

[player]               # feed videos and podcasts: `life feed play` and the desktop app
enabled     = true
command     = ["mpv"]  # the program and its arguments; the address goes last
quality     = "1080"   # mpv: best, 2160, 1440, 1080, 720, 480, 360 or audio
ytdl_format = ""       # mpv: a yt-dlp format of your own; wins over quality
ytdl_path   = ""       # mpv: yt-dlp when it is not on PATH
config_dir  = ""       # mpv: a settings folder of your own instead of ~/.config/mpv
```

| Key | Default | Rules |
| --- | --- | --- |
| `server_url` | empty | Must start with `https://`. Only the default for `life login`: the server a device is paired with is stored in its database, and `life logout` forgets it |
| `editor` | empty | See *Overrides* |
| `date_format` | `2006-01-02` | A [Go layout](https://pkg.go.dev/time#pkg-constants) that includes year, month and day, e.g. `02.01.2006` or `Jan 2, 2006` |
| `week_start` | `monday` | A full lower-case weekday name. The first day of `this week` and `next week` in dates |
| `timezone` | the system's | An IANA name (`Europe/Brussels`) or `UTC`. Times typed for events and tasks without a zone get this one. When empty, `life` uses `$TZ`, then the target of `/etc/localtime`, then `/etc/timezone`; when none gives a name, such times are stored floating (the same clock time in every zone) and `life doctor` says so |
| `sync.auto` | `true` | When logged in, sync after every command that changed local data, for at most 2 seconds; a failure is silent (see `life sync status`). `--no-sync` skips it for one command |
| `sync.attachments` | `lazy` | `lazy`: an attachment's file is downloaded when it is first needed (`life attachment get` or `open`, opening or showing it in the app). `all`: every missing file is downloaded after each sync, for a device that must have them offline. Applies to the CLI and the desktop app |
| `defaults.notebook` | `inbox` | A valid slug. Set in the file, it wins over this device's default notebook (see *Default collections*) |
| `app.editor` | empty | The command the desktop app runs for "Edit in $EDITOR", with the file appended as for `editor`. The app has no terminal, so a terminal editor needs one around it (`foot -e nvim`, `kitty nvim`, `gnome-terminal --wait -- nvim`); a GUI editor needs its wait flag. Empty: the editor of *Overrides* |
| `app.run.enabled` | `false` | Shows a Run button on code blocks marked `<language> run` (` ```bash run `) in the desktop app; the output shows under the block and is not saved (decision 0039). Per device: a synced note cannot turn it on. The block runs in the home directory without input, and stops after the timeout or 1 MB of output. Settings → Configuration changes it at once; a change made in the file shows the next time the settings are opened |
| `app.run.timeout` | `60s` | A Go duration, more than 0 and at most `24h` |
| `app.calendar.hours` | empty (the whole day) | The part of the day the calendar's day and week views show in the desktop and Android apps, `HH:MM-HH:MM` (`06:00-22:00`; also `6-22`, `7:30-19`): the start from `00:00`, the end up to `24:00`, at least an hour later. Those hours fit the window; events outside them are counted at the column's edges, and "Whole day" shows the rest (decision 0064) |
| `app.vim` | `false` | Vim keys in the desktop app's editor: normal, insert and visual modes; `:w` saves, `:q` leaves an unchanged text, `:q!` drops the changes (decision 0095). Settings → Editor changes it |
| `app.palette_apps` | `false` | Linux: the palette (Ctrl+K, `life-desktop --palette`) also lists the applications of your desktop's menu, their `.desktop` files, and opens them (decision 0096). Settings → Appearance changes it |
| `app.favicons` | `true` | The desktop and Android apps show each bookmark's site icon (decision 0114): the app fetches it once from the site (its page's icon links, else `/favicon.ico`) and keeps it in `favicons/` in the state directory. Off: no request goes to the sites, a globe stands for every icon. Settings → Appearance changes it |
| `app.link_checks` | `true` | The desktop app checks the bookmarks' links in the background (decision 0119): each address about once a month (a failed one again the next day), one site at a time, two sites at once, starting two minutes after the app. It finds pages gone or moved, and keeps each page's description and picture for Bookmarks. A bookmark shown as a card or in triage before its first check is checked right away, so its picture shows. The results stay on that computer (`bookmark_state` in the database). Off: no check runs and no picture is fetched; `life bookmark check` still works when asked. The phone never checks. Settings → Appearance changes it |
| `app.spell.enabled` | `true` | Spell checking in the desktop app's editor (decision 0094). Settings → Editor changes it |
| `app.spell.language` | `en` | The dictionary of items without a `lang:` field: `en`, `fr`, `en_GB`, `de-CH`… The same name wins, then the language's main country (`fr` → `fr_FR`, `en` → `en_US`), then any dictionary of the language; with none, nothing is underlined |
| `app.run.languages.<lang>` | `bash = ["bash", "-c"]`, `sh = ["sh", "-c"]`, `python = ["python3", "-c"]` | The program and its first arguments; the block's code is appended as the last argument. A key here adds a language or replaces a default; `[]` turns one off. A language is `[a-z0-9_+-]`, 1–32 characters; the first word may not be empty |
| `notify.events`, `tasks`, `memos`, `overdue` | `true` | Which reminders this device has (decision 0091): an event's alarms (VALARM `DISPLAY` or `AUDIO`, as Thunderbird or DAVx⁵ write them), a task's alarms or else its due time, a memo's due date, and each morning at `day_time` a count of the open tasks and memos past due. `life reminders` lists them; the desktop app notifies them while it runs (decision 0092), the Android app also while it is closed (decision 0093). Settings → Notifications changes these keys |
| `notify.sync` | `true` | The desktop and Android apps notify new conflicts, a sync failing for an hour (once, until it works again) and a failed scheduled backup (once a day) (decisions 0092, 0093) |
| `notify.event_before` | empty (none) | A reminder this long before events that have no alarm, as a Go duration (`15m`, `1h30m`), more than 0 and at most `168h`; an all-day event gets it at `day_time` on its day. It is not written into the event |
| `notify.day_time` | `09:00` | `HH:MM`, 24-hour: when a memo's due date, a task due on a day and the overdue count remind |
| `mcp.toolsets` | `[]` (all) | The toolsets `life mcp` offers, by name; an unknown name makes `life mcp` exit with code 2. `--toolsets` overrides it. Toolsets: `articles`, `bookmarks`, `calendar`, `contacts`, `feeds`, `ideas`, `journal`, `galleries`, `memos`, `news`, `notes`, `pages`, `projects`, `tasks`, `work`, `attachments`; `life mcp tools` lists what is offered |
| `mcp.read_only` | `false` | Offer only the tools that change nothing; `--read-only` turns it on for one run |
| `player.enabled` | `true` | Feed entries with a video or audio play in the local player (decision 0120): `life feed play` and, in the desktop app, a video's picture, Play and the P key. The app plays only when the program is found; otherwise, or when off, videos open in the browser. `life feed play` exits with code 5 when it is off. The Android app has no player. Settings → Configuration → Video player changes the `player.*` keys |
| `player.command` | `["mpv"]` | The program and its arguments; the address to play is appended last. The first word may not be empty. For mpv, `life` adds `--force-window=immediate` and the options of the keys below, before these arguments, so an argument here wins (`["mpv", "--fs", "--profile=feeds"]`). Another player (`["vlc", "--play-and-exit"]`) gets only this command |
| `player.quality` | empty (`best`) | mpv only: the highest video yt-dlp picks, `--ytdl-format=bestvideo[height<=?N]+bestaudio/best[height<=?N]/best` for `2160`, `1440`, `1080`, `720`, `480` or `360`; `audio` is `bestaudio/best`; `best` or empty adds nothing (mpv's own choice) |
| `player.ytdl_format` | empty | mpv only: a [yt-dlp format](https://github.com/yt-dlp/yt-dlp#format-selection) of your own, one line; it wins over `quality` |
| `player.ytdl_path` | empty | mpv only: the yt-dlp program when it is not on PATH (`--script-opts=ytdl_hook-ytdl_path=`). An absolute path or one starting with `~/`; no comma |
| `player.config_dir` | empty | mpv only: a folder with your own `mpv.conf`, `input.conf` and `scripts/` for feeds, in place of `~/.config/mpv` (`--config-dir=`). An absolute path or one starting with `~/`; no comma |
| `defaults.calendar`, `task_list`, `journal`, `addressbook` | empty | A valid slug if set. The collection for new events, tasks, journal entries and contacts when the command names none; it wins over this device's defaults (see *Default collections*) |

A valid slug is non-empty, at most 255 bytes, contains no `/` or control
characters, and is not `.` or `..`.

### Default collections

A new item, event, task, journal entry or contact goes to, in this order:

1. the collection the command names (`--collection`, `--calendar`, `--list`,
   `--journal`, `--addressbook`) or the form picks;
2. the `[defaults]` key, when `config.toml` sets it;
3. this device's default, set with `life collections default <slug> --for …`
   or in the desktop app (Collections page, or "Use it from now on" when it
   asks). It is kept in the database (`settings` table), so the CLI and the app
   on one database share it; it does not sync to other devices;
4. the only collection that takes it;
5. for items, `inbox` (created on first use); for the others, when there is no
   calendar or address book at all, `personal` (events, tasks and journal
   entries) or `contacts` is created.

With several that fit and no default, `life` lists them and exits with code 5;
the app asks with a dialog. `life collections default` shows each default and
where it comes from.

### Task board columns

The desktop app's Tasks board shows one column per task list. Settings → Tasks
chooses the lists and their order (decision 0043). The choice is kept in the
database (`settings` table, key `tasks.columns`, the collections' IDs, so a
rename keeps it); it does not sync to other devices. With nothing chosen, or
when every chosen list was deleted or no longer takes tasks, the board shows
every task list, by name. The phone shows the same lists' tasks as one list.

### Bookmarks library view

The desktop and Android apps' Bookmarks screen, ⋯ → *View options*, chooses
which browser roots the library shows and whether they show as folders
(decision 0119). The choice is kept in the database (`settings` table), not in
`config.toml`, and does not sync, so a phone can show its Mobile bookmarks while
the computer leaves them out:

| Key | Default | Meaning |
| --- | --- | --- |
| `bookmarks.hidden_roots` | `["Mobile"]` (unset) | A JSON list of the roots left out: `Toolbar`, `Menu`, `Other`, `Mobile`. `[]` shows them all |
| `bookmarks.root_folders` | unset (false) | `true` shows `Toolbar`, `Menu` and `Other` as folders; otherwise their subfolders merge at the top |

The CLI, the MCP server, export and browser sync ignore them: `life bookmark
list` lists every bookmark.

### This device's backups

`life backups schedule` and Settings → Backup keep their settings in the
database (`settings` table; decisions 0074, 0075), not in `config.toml`, so the CLI
and the app share them; they do not sync, and a restore keeps this device's own.

| Key | Content | Default |
| --- | --- | --- |
| `backup.dir` | The backup folder, absolute, not inside `blobs/` | absent: `backups/` next to the database |
| `backup.at` | The daily time, `HH:MM` in the device's time zone | absent: no daily backup |
| `backup.keep_days` | Days a backup is kept (the newest always is) | 14 |
| `backup.share`, `backup.share_path` | The network share each backup is copied to, and the folder in it | absent: no copy |
| `backup.last`, `backup.last_try`, `backup.last_error` | The last backup made, the last daily attempt, why it (or its copy) failed | written by `life` and the app |
| `share.<name>` | A network share (`life shares`, Settings → Network shares): its URL, user and trusted SFTP host key, as JSON. The password is not here: it is in the OS keyring (service `life-suite-share`, account the share's name), on Android in the Keystore (`wails_secure`, key `life-share:<name>`) | absent |
| `files.pinned` | Files' pinned folders, in order, as a JSON list of `{"share", "path"}` (decision 0104) | absent |
| `file.<share>:<path>` | A file's tags and links in Files, as JSON `{"tags", "links"}` (links are item IDs or `dav:` refs; decision 0105). Renaming, moving or deleting it in the app carries them along; removing the share forgets them | absent |
| `sync.local_only` | `1`: used without a server on purpose (Settings → Sync → Use this device only); pairing clears it | absent |
| `categories.empty.<type>` | The empty categories of notes, projects or articles made on this device (`life <type> categories add`), as a JSON list (decision 0081) | absent |

`life` ignores unknown keys with a warning, so an older version can read a config
written for a newer one. Secrets such as the device token never go in this file:
they live in the OS keyring (service `life-suite`, account = the server URL), or in
`LIFE_TOKEN` on a machine without one. The Android app keeps it in the Android
Keystore (encrypted app preferences `wails_secure`, key `life-token:<server URL>`).

### Files `life` uses

| Path (Linux) | Content |
| --- | --- |
| `~/.config/life/config.toml` | Settings (this page). Optional |
| `~/.config/life/dictionaries/<name>.aff`, `<name>.dic` | Your Hunspell dictionaries for the desktop app's spell checking (decision 0094), named by language (`fr_FR`); Settings → Editor → Add a dictionary… puts them here. They win over the system's (`/usr/share/hunspell`, `/usr/share/myspell`) and the bundled English one. Optional |
| `~/.config/life/words.txt` | Your words: right in every dictionary, one per line, `#` comments (the app rewrites the file sorted, without them). Optional |
| `~/.config/life/templates/<type>.md` | Your template for `life <type> new` (`memo`, `note`, `project`, `idea`, `article`, `bookmark`, `feed`). Optional |
| `~/.local/share/life/life.db` | The local database (plus `-wal` and `-shm` files while in use). It also holds the sync state (server, device, cursor, outbox, merge bases, recorded conflicts) and this device's default collections |
| `~/.local/share/life/life.db.lock` | Lock file next to the database: only one process syncs it at a time. Safe to delete when no `life` runs |
| `~/.local/share/life/backups/` | This device's backups (`life backups`, Settings → Backup; decision 0074), unless `life backups schedule --dir` names another folder: one folder per backup (`life.db`, `config.toml`, `blobs.txt`, `manifest.json`) and the attachment files they share in `blobs/` |
| `~/.local/share/life/life.db.backup.lock` | Lock file: one process backs up or restores at a time. Safe to delete when no `life` runs |
| `~/.local/share/life/life.db.before-restore-<time>` | The database a restore replaced (`life restore` it to undo). Delete it when you no longer need it |
| `~/.local/share/life/life.db.restoring` | The backup being restored, while `life restore` runs; removed after |
| `~/.local/share/life/blobs/` | Attachment files, named by SHA-256 (`blobs/ab/cd/<sha256>`). Always in the folder of the database, so `--db` and `LIFE_DB` move it too. A file is removed when its last attachment is deleted or replaced, here or on another device (at the next sync); once a day a sync also removes files no attachment has that are older than 24 hours |
| `~/.local/share/life/browser-extension/` | The Life bookmarks extension, written by `life bookmark sync install` (decision 0115): `chromium/` to load unpacked in the Chromium family, `firefox.zip` for Firefox. Written again by each install; safe to delete when no browser loads it from there |
| `~/.local/state/life/desktop.json` | The desktop app's own preferences (theme, `site_dir`: the folder of Settings → Website, `keep_quick_list`: Settings → Appearance → Keep the quick list open after opening an item, `palette_open`: `viewer` when Ctrl+K opens items in the quick viewer, absent for this window, `keep_viewers`: the quick viewers' pin, each item in a viewer of its own, `language`: Settings → Appearance → Language, absent for the system's, `system_languages`: the web view's languages, for notifications written while no page runs, `saved_filters`: the menu's saved filters, each an `id`, a `name`, a list `type` and its `query`, decision 0099). Written by the app |
| `~/.local/state/life/app.log`, `app.log.1` | The app's log (decision 0067): what the desktop or Android app reports about itself, sync runs that changed something or failed, and errors, one line each, shown in Settings → Logs. Past 256 KiB it becomes `app.log.1` and a new one starts. Written by the app; the CLI writes nothing to it. Safe to delete |
| `~/.local/state/life/favicons/` | The bookmarks' site icons (decision 0114): `<host>.icon` for a site's icon, `<host>.none` for a site that has none. An icon is fetched again after 30 days, a missing one after 7; with `app.favicons` off nothing is written. Safe to delete |
| `~/.local/state/life/previews/` | The bookmarks' page pictures (decision 0119): `<hash>.img`, the page's `og:image` (at most 1 MiB) as the last link check found it, fetched when Bookmarks shows it and kept 30 days; with `app.link_checks` off nothing is written. Safe to delete |
| `~/.local/state/life/edits/` | Edit buffers in progress: `<id>.md` and `<id>.json`. Kept after a crash until `life recover` handles them |
| `~/.local/state/life/open/<id>/<name>` | Copies of attachments opened in another program (`life attachment open`, the app's open), under their own names. A copy is removed with its attachment. Safe to delete |

On macOS and Windows the same files sit in the directories of the table above.
`life config path` prints the paths in use.

A template is a Life Markdown file. The keys it sets replace the defaults of a new
item, and its body becomes the starting body; `id`, `type`, `created`, `updated`
and `rev` in a template are ignored. A broken template makes `new` fail with the
template's path in the message.

### Browser bookmarks `life` reads

`life bookmark browsers` and `life bookmark import` (decision 0113) read the
browsers' own files and never write them; a Firefox database is read from a copy, so
the browser may stay open. They look in these folders:

| Browser | Linux (package, Flatpak, Snap) | Windows |
| --- | --- | --- |
| Firefox | `~/.mozilla/firefox`, `~/.config/mozilla/firefox`, `~/.var/app/org.mozilla.firefox/…`, `~/snap/firefox/common/.mozilla/firefox`: `profiles.ini` names the profiles, each with a `places.sqlite` | `%APPDATA%\Mozilla\Firefox` |
| Google Chrome | `~/.config/google-chrome`, `~/.var/app/com.google.Chrome/config/google-chrome` | `%LOCALAPPDATA%\Google\Chrome\User Data` |
| Chromium | `~/.config/chromium`, `~/.var/app/org.chromium.Chromium/config/chromium`, `~/snap/chromium/common/chromium` | `%LOCALAPPDATA%\Chromium\User Data` |
| Brave | `~/.config/BraveSoftware/Brave-Browser`, `~/.var/app/com.brave.Browser/config/BraveSoftware/Brave-Browser`, `~/snap/brave/current/.config/BraveSoftware/Brave-Browser` | `%LOCALAPPDATA%\BraveSoftware\Brave-Browser\User Data` |
| Microsoft Edge | `~/.config/microsoft-edge`, `~/.var/app/com.microsoft.Edge/config/microsoft-edge` | `%LOCALAPPDATA%\Microsoft\Edge\User Data` |
| Vivaldi | `~/.config/vivaldi`, `~/.var/app/com.vivaldi.Vivaldi/config/vivaldi` | `%LOCALAPPDATA%\Vivaldi\User Data` |

`~/.config` stands for `$XDG_CONFIG_HOME` when it is set, as the browsers read it.

`life bookmark sync install` (decision 0115) writes the extension's host manifest,
`org.lifesuite.bookmarks.json`, which tells a browser to start `life` for the Life
bookmarks extension:

| Browser | Linux | Windows |
| --- | --- | --- |
| Firefox | `~/.mozilla/native-messaging-hosts/` | `%LOCALAPPDATA%\life\browser\org.lifesuite.bookmarks.firefox.json`, named by the registry key `HKCU\Software\Mozilla\NativeMessagingHosts\org.lifesuite.bookmarks` |
| Chromium family | `NativeMessagingHosts/` in the browser's folder above (`~/.config/google-chrome/NativeMessagingHosts/`…) | `%LOCALAPPDATA%\life\browser\org.lifesuite.bookmarks.chromium.json`, named by `HKCU\Software\<vendor>\NativeMessagingHosts\org.lifesuite.bookmarks` (`Google\Chrome`, `Chromium`, `BraveSoftware\Brave-Browser`, `Microsoft\Edge`, `Vivaldi`) |

A browser counts as found when it has written its own files: `profiles.ini` for
Firefox, `Local State` for the others. `life bookmark sync uninstall` removes the
manifests and keys.
In the Chromium family each profile is a folder (`Default`, `Profile 1`…) with a
`Bookmarks` file; `Local State` names them and says which was used last, the default
one. The default browser is what `xdg-settings get default-web-browser` says, else
`x-scheme-handler/http` in `$XDG_CONFIG_HOME/mimeapps.list`; on Windows the
`UserChoice` of http links. macOS is not searched: import a file by its path.

### The editor setting

On Linux and macOS the editor value (from `editor`, `$VISUAL` or `$EDITOR`) is run
by `/bin/sh` with the file appended, as git does, so arguments and quotes work:

```toml
editor = "code --wait"
# or, with a path containing spaces:
# editor = "'/Applications/My Editor.app/Contents/MacOS/editor' -w"
```

On Windows the value is split on spaces, so a path with spaces is not supported
there yet. The editor must not return before the file is closed: GUI editors need
their "wait" flag (`code --wait`, `subl -w`).

### Editing the file

`life config edit` opens `config.toml` in the editor (creating a commented one if
it is missing) and checks it when you save. If it is invalid, the error is put at
the top as `# life:` lines and the editor opens again. `life config get [key]`
prints the effective values. `life config set` is *later*.

The desktop and Android apps change the file too: Settings → Configuration has
a field for each key (decision 0040). Saving one rewrites only that key's line:
a key already set keeps its spacing and trailing comment; a missing key replaces
its commented-out example (`# editor = …`) or goes at the end of its table; the
reset button removes the line. The result is checked before it is written, and
the change applies without restarting the app. A key inside an inline table
(`app = { editor = "vim" }`) cannot be changed there: write it as a table.

### Other environment variables

| Variable | Effect |
| --- | --- |
| `LIFE_DB` | Database path (see *Overrides*) |
| `LIFE_TOKEN` | Device token for the paired server, instead of the OS keyring (headless machines; get one with `life login --print-token`) |
| `SSL_CERT_FILE`, `SSL_CERT_DIR` | Extra trusted CA certificates on Linux, for a server certificate your system does not trust (Go standard behaviour) |
| `VISUAL`, `EDITOR` | Editor (see *Overrides*) |
| `NO_COLOR` | Any value turns off colours in `show --render` |
| `LC_ALL`, `LC_MESSAGES`, `LANG` | The desktop app's language when Settings → Appearance → Language is *System*: the first of them that is set (`fr_BE.UTF-8` → French), else the web view's languages; English when the app does not speak it (decision 0097). `life` and `lifed` are always in English |
| `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME` | Base directories (see *File locations*) |
| `APPDATA`, `LOCALAPPDATA` | Where Windows browsers keep their profiles (see *Browser bookmarks `life` reads*) |

### Website (`site.toml`)

Each site folder made by `life site init` has a `site.toml` with Life's
settings for it (decision 0042); Hugo's own settings are in `hugo.toml` next to
it (`config.yaml` with `layout = "domains"`). An unknown key is an error.

```toml
hugo         = "/usr/local/bin/hugo"   # optional: the hugo to run; default hugo on PATH
theme_source = "https://github.com/…"  # written by life site theme; used to reinstall
layout       = "single"                # single (default): one Hugo site; domains: a Hugo site per section

[[section]]                # one per part of the site, at /<name>/
name      = "notes"        # lower-case letters, digits, - and _
title     = "Notes"        # the section page's title and menu entry; default the name
kind      = "items"        # items (default): published items; page: no items, you write its content
types     = ["note"]       # memo, note, idea, project, article, news, work, gallery, whiteboard; empty or missing = every type
notebooks = []             # notebook slugs; empty or missing = every notebook
include_archived = false   # publish archived items too
menu      = false          # leave it out of the menu (still built and published); default: in the menu
port      = 1314           # layout domains: its preview port; default 1313 + its place in the list
```

An items section needs `types`, `notebooks` or both; a page section
(`kind = "page"`) takes neither, nor `include_archived`, and is always built:
the first build writes its `_index.md` with the title (or Settings → Website →
Edit page writes the text you give it), and that file is yours
from then on (a build never changes it again, nor removes it once you edited
it). With `layout = "domains"` no two sections may share a preview port. An item goes to the first section
whose types and notebooks both match, so put a narrow section before a broad
one; a published item that matches none is listed by each build and left out.
`whiteboard` takes whiteboards (notes drawn as a board); `note` takes them too
when no earlier section did, so a `whiteboards` section goes before `notes`.
An article is published by its status and date, a scheduled one (published with
a later date) waits for the first build on its day.
A section with no published item is left out of the site (no page, no folder).
`life site init` writes one section per type (`memos`, `whiteboards`, `notes`,
`projects`, `ideas`, `articles`, `news`, `work`, `galleries`); with `--notebook` it writes one per notebook instead;
each `--page <name>` adds a page section, and `--domains` sets
`layout = "domains"` with a page section `home` first. With `layout =
"domains"` the page section `home` is the site of the main domain (decision
0052): it is always first, may only be a page section, and a `site.toml`
without it, or with it elsewhere, gets it first again (the next build saves
that and says so; an existing `sections/home/` is kept as it is).

The site's name, slogan and license are Hugo settings in your Hugo config
(decision 0051), where each theme reads them its own way: `title`,
`params.description` and `params.license` (lunar shows "Released under the MIT
License." for `MIT`). `life site init --title --description --license` and the
app's "Create site" write them there. A `site.toml` of before still holding
`title`, `description` and `license` has them moved into the Hugo config by
the next build or preview, which says so; a key your Hugo config sets already
keeps its value there.

Each build writes a Hugo config, `.life-site/hugo.yaml`, with the menu:
`params.navigation` (a list of `name`, `identifier`,
`url`, as the lunar theme reads it) and `menus.main`, from the sections it
builds in `site.toml` order (a section with `menu = false` is left out of
both), with `layout = "domains"` `params.mainURL`, the address of the `home`
section's site (its preview server's in a preview), which lunar links the
site's title to (decision 0133), and `params.build`: `type` (`dev` for a
preview, `release` for a build), `number` (counts the builds, in
`.life-site/build-number`; a preview shows the last one's) and `commit` (the
site folder's short git commit, when the folder is a git repository), which
lunar shows with `params.showBuildVersion: true`. Hugo reads it before your config, so a key of
yours replaces it.

| Path in the site folder | Content |
| --- | --- |
| `site.toml` | The settings above |
| `hugo.toml` | Hugo's settings: written by `init` (base URL, taxonomies, title, slogan, license), yours afterwards. `life site theme` changes only its `theme` line; a build adds the title, slogan and license of an old `site.toml` once |
| `themes/<name>/` | Installed themes |
| `content/<section>/<slug>/` | Generated page bundles: `index.md` and the attachments it uses |
| `layouts/shortcodes/<kind>.html`, `layouts/partials/life-embed.html` | The app's attachment shortcodes (`image`, `audio`, `video`, `pdf`, `sheet`, `text`, `model`, `file`) and the partial they share. Rewritten by each build; a file of yours with one of these names stops the build |
| `content/<section>/<slug>/<file>.json` | A sheet's table, read from the CSV or XLSX next to it for the `sheet` shortcode. Rewritten by each build |
| `.life-site/generated.json` | Every file the last build wrote, with its SHA-256. Delete it and the next build treats those files as yours |
| `public/` | Hugo's output (`life site build`) |
| `.life-site/sites.json` | The Hugo sites of the last build (source, configs, output folder) and the versions of Hugo and Dart Sass that built them, for the build on GitHub. Rewritten by each build |
| `.life-site/github.json` | Written by `life site github`: the GitHub repository, each site's port in `compose.yaml`, and the SHA-256 of the files below as Life wrote them |
| `.github/workflows/site.yml`, `deploy/` | The workflow, the image and the server's files (`life site github`, see [setup](setup.md#publish-from-github-as-docker-images)). `life site push` keeps them up to date until you change them |
| `.life-site/build-number` | How many builds the site has had (`params.build.number`) |
| `.life-site/hugo.yaml` | The generated Hugo config: build and menu (`hugo-preview.yaml` for `life site serve` and the app's preview). Rewritten by each build |

An items section's page, `content/<name>/_index.md` (under
`sections/<name>/` with a site per section), is its introduction: the first
build with items for it writes it with the title, and from then on, or once
you write it (Settings → Website → the section's *Introduction*), it is
yours. Themes show its text before the list of items; lunar also on the
home of the section's own site.

A page section's files are yours, and Settings → Website → *Pages and files*
manages them: its page (`content/_index.md`), pages under it
(`content/cv/index.md`, served at `/cv/` with a site per section, else at
`/<name>/cv/`), the files a page shows (in the page's folder; a CSV or XLSX
added there gets its table as `<file>.json` for the `sheet` shortcode), and
data files in `data/` (`sections/<name>/data/`, or the site's `data/` in one
site, shared by every section). A build never writes or removes any of them
except the first `_index.md`.

With `layout = "domains"` every section is a Hugo site of its own, for a
(sub)domain each; Hugo merges three configs for it, each over the one before:
the generated config, the shared Hugo config (`config.yaml` for a new site;
a site switched from one site keeps its `hugo.toml`), the section's own
`config.yaml`. `life site layout` switches an existing site between the two
layouts (decision 0053).

| Path in a domains site folder | Content |
| --- | --- |
| `config.yaml` | Hugo settings every section shares (theme, params). `life site theme` changes only its `theme:` line |
| `sections/<name>/config.yaml` | The section's own Hugo settings, made when the section is new: `baseURL` (default `http://localhost:<port>/`) and `params.content: <name>`, which themes such as lunar use to show a site by kind (`home` shows its home page). The menu links to each section's `baseURL`; a section without one is left out of the built menu |
| `sections/<name>/content/` | The section's content: `_index.md` is its home page (written once for a page section); items go to `content/<name>/<slug>/`. A page section's pages under it are `content/<page>/index.md`, at `/<page>/`, with their files next to them |
| `sections/<name>/data/` | A page section's data files (JSON, YAML, TOML), `hugo.Data.<file>` in templates: `data/movies.json` feeds lunar's `{{< favorites type="movies" >}}` |
| `sections/home/data/feed.yaml` | Every published item of all sections, newest first, for the home site's feed; themes such as lunar read it as `hugo.Data.feed` (decision 0139). Rewritten by each build |
| `sections/<name>/layouts/shortcodes/<kind>.html`, `sections/<name>/layouts/partials/life-embed.html` | The attachment shortcodes of an items section. Rewritten by each build |
| `public/<name>/` | The section's built site (`life site build`). Each build removes everything else in `public/` (dot files stay), as Hugo cleans `public/` of a single site |

## Server: `lifed`

### Which file

1. `--config <path>`, which must exist.
2. Otherwise `LIFED_CONFIG`, which must exist.
3. Otherwise `/etc/lifed/lifed.toml` (`%ProgramData%\lifed\lifed.toml` on Windows),
   which may be missing.

Environment variables override the file. The file overrides the built-in defaults.

### `lifed.toml`

```toml
listen         = "127.0.0.1:5232"
data_dir       = "/var/lib/lifed"
metrics_listen = ""            # e.g. "127.0.0.1:9090"; empty = off
log_level      = "info"        # debug | info | warn | error
dav_trace_dir  = ""            # write every DAV request and response here; empty = off
trusted_proxies = []           # reverse proxies whose X-Forwarded-For is believed, e.g. ["192.168.1.55"]

[tls]
mode      = "off"              # off | files
cert_file = ""
key_file  = ""

[retention]
tombstone_days = 180

[limits]
dav_object_bytes = 1048576     # 1 MiB per iCalendar/vCard object (also the maximum)
item_body_bytes  = 5242880     # 5 MB per Markdown body
blob_bytes       = 52428800    # 50 MB per attachment

[feeds]
enabled         = true         # read the feed items' feeds (decision 0116)
refresh_minutes = 60           # how often, when a feed's own refresh is empty
keep_days       = 90           # entries are kept this long after they first arrive; starred ones always
workers         = 4            # feeds read at the same time
```

| Key | Environment variable | Default | Rules |
| --- | --- | --- | --- |
| `listen` | `LIFED_LISTEN` | `127.0.0.1:5232` | `host:port` |
| `data_dir` | `LIFED_DATA_DIR` | `/var/lib/lifed` (Windows: `%ProgramData%\lifed\data`) | Absolute path. The database is `lifed.db` in this directory |
| `tls.mode` | `LIFED_TLS_MODE` | `off` | `off` only with a loopback `listen` (`127.0.0.1`, `::1`, `localhost`); `files` needs both files |
| `tls.cert_file` | `LIFED_TLS_CERT_FILE` | | PEM certificate (chain) |
| `tls.key_file` | `LIFED_TLS_KEY_FILE` | | PEM private key |
| `retention.tombstone_days` | `LIFED_RETENTION_TOMBSTONE_DAYS` | `180` | ≥ 1 |
| `limits.dav_object_bytes` | `LIFED_LIMITS_DAV_OBJECT_BYTES` | `1048576` | 1 to 1048576 |
| `limits.item_body_bytes` | `LIFED_LIMITS_ITEM_BODY_BYTES` | `5242880` | ≥ 1 |
| `limits.blob_bytes` | `LIFED_LIMITS_BLOB_BYTES` | `52428800` | ≥ 1 |
| `feeds.enabled` | `LIFED_FEEDS_ENABLED` | `true` | `true` or `false`. Off: no feed is read, and `GET /api/v1/feeds` says so |
| `feeds.refresh_minutes` | `LIFED_FEEDS_REFRESH_MINUTES` | `60` | 15 to 10080. A feed's own `refresh` field wins |
| `feeds.keep_days` | `LIFED_FEEDS_KEEP_DAYS` | `90` | ≥ 1. An entry is removed when both its date and its arrival are older; starred entries stay. A feed's later reads skip new entries older than this |
| `feeds.workers` | `LIFED_FEEDS_WORKERS` | `4` | 1 to 32 |
| `metrics_listen` | `LIFED_METRICS_LISTEN` | empty | `host:port`, different from `listen` |
| `log_level` | `LIFED_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `dav_trace_dir` | `LIFED_DAV_TRACE_DIR` | empty | Absolute path. Debugging only: the files hold calendar and contact data (passwords and cookies are left out) |
| `trusted_proxies` | `LIFED_TRUSTED_PROXIES` (comma-separated) | empty | IP addresses or networks (`192.168.1.55`, `10.0.0.0/8`, `::1`), no host names. A request from one of them counts as coming from the address in its `X-Forwarded-For` header (the rightmost one that is not itself a trusted proxy), for the limit of failed logins and the request log |

Unlike the client, `lifed` rejects unknown keys, so a misspelt TLS or limit setting
stops the server instead of being silently ignored.

Every key is validated, and these take effect in `lifed serve`: `listen`,
`data_dir`, `tls.*`, `retention.tombstone_days` (expired tombstones are purged at
start and daily), `limits.item_body_bytes` (a larger item body is rejected),
`limits.dav_object_bytes` (a larger DAV `PUT` gets `413`, and `lifed import
radicale` rejects a larger file), `limits.blob_bytes` (a larger attachment upload
gets `413`), `dav_trace_dir`, `trusted_proxies`, `log_level` and `feeds.*` (the feed
reader looks once a minute for feeds that are due). Not used yet: `metrics_listen`
(`/metrics` is *later*; setting it logs a warning).

### Files `lifed` uses

| Path | Content |
| --- | --- |
| `<data_dir>/lifed.db` | The server database (plus `-wal` and `-shm`): items, notebooks, calendars, address books and their objects, the change log, devices and DAV app passwords (hashes only), pairing codes (hashes, 10 minutes) |
| `<data_dir>/lifed.lock` | Locked by `lifed serve` while it runs (an OS file lock, released when the process exits); `lifed restore` refuses to run while it is held (restore from an admin device instead) |
| `<data_dir>/lifed.db.restoring` | The backup being checked during a restore; removed when it ends |
| `<data_dir>/lifed.db.before-restore-<YYYYMMDDTHHMMSSZ>` | The database a restore replaced (plus `-wal`, `-shm`) |
| `<data_dir>/import-rejects/<YYYYMMDDTHHMMSS>/<collection>/` | Files `lifed import radicale` rejected, each with a `<file>.reason.txt` |
| `<dav_trace_dir>/` | One file per DAV request when `dav_trace_dir` is set |
| `<backup dir>/<YYYYMMDDTHHMMSSZ>/` | A backup (decision 0072): `lifed.db`, `lifed.toml`, `blobs.txt`, `manifest.json`; `<name>.partial` while it is written. The backup dir is `<data_dir>/backups` unless `lifed backups schedule --dir` moved it; the setting is kept in the database, not in `lifed.toml` |
| `<backup dir>/blobs/` | The attachment files of the backups, in the same layout as `blobs/`, each copied once |
| `<data_dir>/blobs/` | Attachment files, named by SHA-256 (`blobs/ab/cd/<sha256>`; uploads in progress in `blobs/tmp/`). Files no attachment has (a deleted one does not count) are deleted after 24 hours, daily. Back it up with the database |

### Nightly backup (`deploy/lifed-backup.sh`)

Set in `lifed-backup.service` (`Environment=`) or the environment:

| Variable | Default | Meaning |
| --- | --- | --- |
| `BACKUP_DIR` | `/var/backups/lifed` | Where `lifed-<YYYYMMDDTHHMMSSZ>.db` copies go |
| `EXPORT_DIR` | `$BACKUP_DIR/export` | The git repository `lifed export --git` commits to |
| `KEEP_DAYS` | `14` | Copies older than this are deleted (the export history is kept) |
| `LIFED` | `lifed` | The `lifed` binary |

`LIFED_*` variables and `/etc/lifed/lifed.toml` apply as for `lifed serve`, so
the script finds the same database.

## Installed files

Where a release puts each part ([setup.md](setup.md#install-from-a-release),
decision 0050). The configuration and data locations above do not depend on how
a part was installed.

| Part | Installed by | Files |
| --- | --- | --- |
| `life` | `install.sh` | `/usr/local/bin/life` as root, else `~/.local/bin/life`; `--dir DIR` or `LIFE_INSTALL_DIR`: `DIR/life` |
| `life` | `install.ps1` | `%LOCALAPPDATA%\Programs\life\life.exe` (or `$env:LIFE_INSTALL_DIR`), added to the user's `PATH` |
| `lifed` | `.deb`, `.rpm` (also through `install.sh`) | `/usr/bin/lifed`, `/usr/bin/lifed-backup`; `/usr/lib/systemd/system/lifed.service`, `lifed-backup.service`, `lifed-backup.timer`; `/usr/share/doc/lifed/LICENSE`; `/var/lib/lifed` and `/var/backups/lifed` (`lifed:lifed`, 0750), `/etc/lifed` (`root:lifed`, 0750) |
| `lifed` | `install.sh` without apt or dnf | the same with `/usr/local/bin` and `/etc/systemd/system` |
| `lifed` | `install.sh --no-service`, `--dir`, macOS | the binary only, as for `life` |
| `lifed` | image `ghcr.io/alexandrelamberty/lifed` | `/usr/local/bin/lifed`; data in the volume at `/var/lib/lifed`; TLS files from `/etc/lifed` |
| `life-desktop` | `.deb`, `.rpm` | `/usr/bin/life-desktop`, `/usr/share/applications/life-desktop.desktop`, `/usr/share/icons/hicolor/128x128/apps/life-desktop.png`, `/usr/share/doc/life-desktop/LICENSE` |
| `life-desktop` | `install.sh` without apt or dnf | `~/.local/bin/life-desktop`, `$XDG_DATA_HOME/applications/life-desktop.desktop` and its icon (as root or with `--dir`: the binary only) |
| `life-desktop` | `install.ps1`, `_setup.exe` | `%LOCALAPPDATA%\Programs\Life Suite`, a Start menu entry and an uninstaller in Settings → Apps |

`install.sh` and `install.ps1` read these variables:

| Variable | Meaning |
| --- | --- |
| `LIFE_VERSION` | The release to install (`v0.1.0`, `edge`); default: the release the script comes from |
| `LIFE_INSTALL_DIR` | Where the binaries go (as `--dir`) |
| `LIFE_COMPONENT` | `install.ps1` only: `life` (default), `lifed` or `desktop` |
| `LIFE_INSTALL_BASE` | Download from this location instead of GitHub (tests: a folder as `file:///…`) |
