# 0040 — The app changes config.toml, one key at a time

2026-12-08 · UI work on the desktop app, after decision 0039 · Spec sections 11, 12

## Context

Settings → Configuration only showed the values of `config.toml`; to change one
you ran `life config edit` or opened the file. The app was meant to be usable
without a terminal, and since decision 0039 it has settings of its own in the
file (`[app.run]`). The file is the user's: it has comments and an order they
chose, and the CLI on the same device reads it.

## Decision

The Configuration page is a form over every key of `config.toml` that this
device uses, and saving a field writes that key to the file.

- **Only the key's lines change.** `config.SetKeys` edits the file as text: a
  key that is set gets its new value in place (indentation, spacing and a
  trailing comment stay, the comment in its column when there is room); a
  missing key takes the place of its commented-out example (`# editor = …`),
  else goes after the last key of its table; a missing table is added at the
  end of the file. Removing a key (the reset button) deletes its lines, so its
  default applies. The file is never encoded again from the parsed values,
  which would lose comments.
- **Checked before written.** The result is loaded and validated as at start;
  a value the rules refuse (a date format without a day, a timeout over 24h, an
  `http://` server) changes nothing and its error shows under the field. A key
  the line edit cannot place safely (inside an inline table such as
  `app = { editor = "vim" }`) is refused with "edit config.toml by hand". The
  file is written to a temporary file and renamed, keeping its mode.
- **Applied at once.** The app reads the file again and `Client.Reconfigure`
  applies it without a restart: the zone, the editors, `sync.attachments`, the
  `[defaults]` the file sets, the week start and date format the screens use,
  and `[app.run]`. Paths and the database stay those of the start.
- **Changes from elsewhere.** A file changed by hand or by the CLI is read again
  the next time the settings are shown. If it no longer loads, the app keeps
  the settings in use, says so on the page, and refuses to save until the file
  is fixed.
- **What the form shows.** Dates and times (date format with a live preview,
  week start, time zone with the system's zones as suggestions, empty =
  automatic); on the desktop the editors (`app.editor`, `editor`); sync
  (`sync.attachments`, and `sync.auto`, which only the CLI uses); the server URL
  `life login` suggests; on the desktop the code blocks of decision 0039
  (`enabled`, `timeout`, and the languages: built-in ones can be changed or
  turned off, others added and removed). `[defaults]` keys the file sets are
  listed, and the Collections page removes one with "Remove from config.toml".
  The Android app shows the same form without the desktop-only groups.
- `life config get` also lists `app.run.enabled`, `app.run.timeout` and every
  language. `life config set` stays *later*, though `config.SetKeys` would serve
  it.

## Consequences

- The app and `life config edit` start a missing file from the same template
  (`config.Template`).
- `editflow.Flow.SetEditor` and `collections.Service.SetConfig` change those
  settings while the services are in use; reads of them are guarded.
- `Client.Cfg` is the configuration the client opened with; `Client.Config()`
  is the current one.
