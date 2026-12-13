# 0067 — The app's log, and Settings → Logs

2026-12-13 · v0.4.0 (views), phase H · Spec sections 11, 12

## Context

The desktop app wrote what it had to say (the tray, window placement) to
stderr, which nobody reads once the app is started from a menu or the
tray. Sync results showed only as the last one in Settings → Sync. The
Android background job kept its own `state/background.log`, readable only
through `adb shell run-as`. To understand why a sync failed last night, or
send a useful bug report, the user had nothing to look at.

## Decision

**One log file per device: `app.log` in the state directory**
(`~/.local/state/life/app.log` on Linux, `<files>/state/app.log` on
Android). The app writes it through `log/slog`: `services.New` opens it,
and the program makes it slog's default, so the standard `log` package's
lines (the tray, the windows) go there too. On the desktop the lines also
go to stderr. One line per record:

```
2026-12-13T09:30:00.123+01:00 INFO "sync" why=auto state=idle took=412ms pulled=3 pushed=1 merged=0 conflicts=0 rejected=0 pending=0
```

the time, the level, the message quoted, then `key=value` attributes, a
value quoted when it holds a space, `=`, a quote or a new line. The page
parses it; lines it cannot read (cut short, written by something else) are
skipped.

**Capped.** Past 256 KiB the file becomes `app.log.1`, the one before is
dropped, and a new `app.log` starts: never more than about 512 KiB.

**What is written.** The opening of the app (program, version); every sync
run with why it ran (`auto`, `now`, `full`, `background, headless`…), its
state, its counts and how long it took: an error as `ERROR`; conflicts,
rejected changes and a locked database as `WARN`; a run that changed
something as `INFO`. A run that changed nothing and one without a server
("not paired") are `DEBUG` lines, which the log leaves out: a sync every few
minutes would fill it with nothing. The Android job's runs are logged by the
services like the app's; a failure before the job can sync (tokens, opening
the database, a panic) is written with `services.LogTo`. `background.log`
is no longer written.

**Settings → Logs** (desktop and phone) shows the newest 500 lines, newest
first, with the time, the level and the message: a level filter
(everything, warnings and errors, errors), Read again (it also reads again
after each sync), Copy (the lines shown, oldest first, as the file has
them) and, on the desktop, Open the log file in the system's program.
`LogService`: `Entries(level, limit)`, `File()`, `Open()`.

## Why

A file in the state directory needs no new storage, survives restarts,
and can be attached to a bug report as it is. A line format of our own,
rather than slog's text or JSON, stays readable in a text editor and is
simple to parse back. The CLI writes nothing to it: its errors go to the
terminal that ran it.

## Consequences

- The log may hold server URLs and error messages, never tokens or item
  content: nothing logs them.
- An old `background.log` stays on a phone until the app is removed.
