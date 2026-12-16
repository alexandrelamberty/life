# 0096 — Linux applications in the palette

2026-12-16 · v0.8.0 (desktop and writing), phase G · Spec section 12 · builds on 0048, 0090

## Context

The user asked for "Linux apps in the palette" (2026-12-16). With it, Ctrl+K
or the palette window (`life-desktop --palette`) can open any application
of the desktop's menu, as a launcher does. The menu is the `.desktop` files
of the XDG data directories, described by two freedesktop.org standards:

- the Desktop Entry Specification 1.5 (names, `Exec`, `TryExec`,
  `NoDisplay`, `OnlyShowIn`);
- the Icon Theme Specification (where a named icon is).

No Go library reads both without cgo, so a small pure package does.

## Decision

- **An option, off by default.** `app.palette_apps` in `config.toml`
  turns it on; so does Settings → Appearance → *Open your applications
  from the palette*. It exists on Linux only (`Platform.Apps`). Elsewhere
  the setting is hidden and the service answers "not available on this
  device".
- **Reading the menu: `app/xdgapps`.** It is pure Go and tested on its own.
  - Directories: `$XDG_DATA_HOME/applications` (`~/.local/share`), then
    each of `$XDG_DATA_DIRS` (`/usr/local/share:/usr/share`) followed by
    `/applications`. The first file of a desktop file ID wins. So does a
    hidden one: that is how a user hides a system application.
  - The ID is the path under the folder with `/` turned into `-`
    (`org/vendor-x.desktop` → `org-vendor-x.desktop`).
  - These entries are left out: `Type` other than `Application`,
    `NoDisplay` or `Hidden`, `OnlyShowIn`/`NotShowIn` against
    `$XDG_CURRENT_DESKTOP`, and a `TryExec` that is not installed.
  - Names, generic names, comments and keywords are taken in the locale of
    `LC_ALL`, `LC_MESSAGES` or `LANG` (`Name[fr_BE]`, `Name[fr]`, then
    `Name`). The list is sorted in that language's collation (É with E).
  - `Exec` is unescaped as the specification says. String escapes come
    first (`\s \n \t \r \\`), then the quoting rules of the argument
    split. The file and URL field codes are dropped; `%i`, `%c`, `%k` and
    `%%` are expanded.
  - Icons follow the user's theme: `gtk-icon-theme-name` in GTK 4 or GTK 3
    `settings.ini`, else `Theme` under `[Icons]` in KDE's `kdeglobals`.
    The search covers `~/.icons` and each data directory's `icons`. It
    goes through the theme, its parents and `hicolor`, takes the size
    nearest to 48 px, then looks in `pixmaps`. Only SVG and PNG are used,
    also for an absolute `Icon=` path; XPM cannot be shown.
- **The service (`AppsService`).**
  - `List` scans again when the last scan is more than 30 s old.
  - `Launch(id)` starts the program found on `PATH`:
    - in a session of its own (`setsid`), so closing Life leaves it
      running;
    - without input or output, in the entry's `Path` or in the home
      folder.
  - A `Terminal=true` application runs in `$TERMINAL -e …`, else in
    `x-terminal-emulator -e …`. With neither, the palette says "no
    terminal found: set $TERMINAL".
  - The log notes each application opened.
- **Icons over HTTP.** The app's asset handler serves
  `/appicon/<desktop file ID>`. Only an ID from the scan is served, so a
  request cannot name a file. An application without an icon keeps an
  empty slot, so the names line up.
- **In the palette.**
  - Applications need two letters, in mixed mode and after `>` alike.
  - They rank with the commands, the best match first. Their group is
    *App*, so "app fire" works too.
  - They match by name first, then by generic name and keywords. The
    comment is not matched: letters scattered over a sentence matched
    nearly every query.
  - At most five are shown, before the search results. An application
    opened recently goes first among equal matches.
  - Enter opens the application and closes the palette.

## Consequences

- The palette window bound to a desktop shortcut works as an application
  launcher besides Life's own commands.
- Applications installed while the app runs show within 30 s.
- Flatpak and Snap applications show when their export folders are in
  `$XDG_DATA_DIRS`, as their packages set it up.
- Not done: opening a file or URL with an application (`%f`, `%u`), the
  `Actions` of an entry (New Window…), and DBus activation
  (`DBusActivatable`). The `Exec` line is used for those entries too.
