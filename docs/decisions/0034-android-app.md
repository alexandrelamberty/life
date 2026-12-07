# 0034 — Android app: checks on the phone, background sync with WorkManager

2026-12-07 · M6 phase A · Spec sections 8, 12

## Context

Decision 0019 chose Wails for Android, with one check left open: sync over
HTTPS with a trusted certificate from the phone. M6 also needs sync "in OS
background tasks when the OS allows" (section 8), and Wails v3.0.0 has no
background tasks of its own. Go on Android keeps `time.Local` at UTC
(`zoneinfo_android.go`), so the app must find the device's zone itself.

Before writing the app, the M2 spike app (`spikes/mobile/app`) got three
checks, run on 2026-12-07 on the Xiaomi phone of decision 0019 (HyperOS 2,
Android 15) against the production `lifed`.

## Results

| Check | Result |
| --- | --- |
| Sync over HTTPS with the production `lifed` (trusted certificate) | **yes**: full resync after the epoch change, 19 items and 287 DAV objects, live data equal to the server's |
| A WorkManager job runs Go with no activity (process started by the OS for the job, app never opened) | **yes**: `SyncWorker` loads `libwails.so` and calls a function exported from Go |
| `application.Mobile.StoragePath()` in that process | **no**: `""` |
| `application.Mobile.SecureGet` in that process | **no**: "bridge call failed" (the bridge needs the activity) |
| Reading the token in Java from the encrypted preferences the bridge writes (`wails_secure`) and passing it to Go | **yes** |
| Device zone from `getprop persist.sys.timezone`, loaded by Go | **yes**: `Europe/Brussels` |

Notes from the run:

- Go resolves names on Android with the system resolver (cgo), so it sees
  what the phone sees, VPN DNS included.
- The home network's IPv6 router advertises its own DNS server, which Android
  prefers and which does not know the `home.eevos.link` names. The phone
  reaches `lifed` through Twingate, at home and away; the app has nothing to
  do with it.
- WorkManager skips a periodic job forced (`cmd jobscheduler run -f`) before
  its period ends and schedules it again under a new job ID; to test it by
  hand, wait out the 15 minutes first.

## Decision

- **Background sync:** a periodic WorkManager job (15 minutes, network
  required) in Java calls one Go function exported from the app. Java passes
  the storage directory and the device token; Go opens the client, syncs
  under the sync lock (decision 0018) and closes it. The Go side never uses
  the Wails bridge in this path.
- **Time zone:** the app reads `persist.sys.timezone` at start and on resume
  and sets the client's zone from it.
- **Token:** in the Android Keystore through the Wails secure storage while
  the app is open, read by Java for the background job.
- **Editor:** a plain Markdown textarea with a toolbar on the phone, as
  section 12 says; CodeMirror stays on the desktop.
- **App id** `org.lifesuite.android`, installed next to the spike app;
  releases signed with a key kept outside the repository.
- **Attachments on the phone:** attaching and showing images in M6; opening
  other files in other apps needs a FileProvider and comes *later*.

## Changes in `core` (phase B)

- `config.Options.Root`: every file in one directory (`<Root>/config`,
  `<Root>/data`, `<Root>/state`) instead of the platform's locations, which
  need `HOME`; the Android app passes its private storage. `--db` and
  `LIFE_DB` still win.
- `dav.Local` holds the local zone and can change while the client runs;
  `dav.Service` and `editflow.Flow` read it each time, so a phone that
  travels gets the new zone without reopening the database.
  `client.Options.Zone` is the device's zone, below `timezone` in
  `config.toml`; `Client.SetZone` changes it (and does nothing when
  `config.toml` names the zone). A zone that cannot be named still follows
  `time.Local`, as before.
- CI and `task cross` vet and link every package for `android/arm64`.

## Changes in `app/services` (phase C)

- The sync planner knows when the app is off the screen: `App.Foreground`
  (the activity's resume and pause) and `App.NetworkChanged`. Paused, the
  app does not poll the database and plans no periodic sync or retry, but a
  local change syncs at once instead of after the 3-second debounce, since
  Android may end the process. Resume syncs at once. A network change after
  a failed sync tries again at once.
- `SecureTokens` keeps device tokens in the Wails secure storage under
  `life-token:<server URL>`; the background job reads them by that prefix.
- `Platform` (in `Settings.Get`) says what works on the device: the Android
  app has no external editor and opens no attachment in another program
  (`ErrNotOnPlatform`), and uses the touch layout.
- `ParseZone` reads the output of `getprop persist.sys.timezone`;
  `App.SetZone` switches the zone and refreshes the screens.

## The Android program (phase D)

- `app/wails` builds for both platforms: `main_desktop.go` and
  `shell_desktop.go` (tray, quick capture, dialogs) behind `!android`,
  `main_android.go` and `shell_android.go` behind `android`. The bound
  `UIService` methods are declared once in `shell.go` and call
  per-platform helpers, because the Android build regenerates the bindings
  too: with methods declared per platform, their doc comments (and so the
  generated files) differed between the two builds.
- Wails calls `main` again for every new activity in the same process (after
  Back, then reopening). The services are opened once per process and kept;
  each activity only builds a new Wails app around them, and the event
  emitter switches to it. Closing is left to the process's end (SQLite WAL).
- App id `org.lifesuite.android`; the Java package stays `com.wails.app`,
  because Wails exports its JNI functions under that name. `minSdk` is 23:
  the Keystore-backed secure storage needs it.
- Pairing without a device name uses the phone's marketing name
  (`ro.product.marketname`), since the host name on Android is `localhost`.
- Checked on the phone on 2026-12-07: install keeping data, pairing over
  HTTPS, first sync (19 items, 287 DAV objects), a fresh process syncing with
  the token from the Keystore, a quick memo synced, a sync on returning to
  the app and none while away.

## Background sync (phase E)

- `SyncWorker.java` (in `app/wails/build/android`) is scheduled when the
  activity starts (unique periodic work, kept if already scheduled). It
  reads every `life-token:` entry from the encrypted preferences and calls
  `nativeBackgroundSync(filesDir, tokens)`.
- The Go side (`background_android.go`) uses the app's services when an
  activity runs in the process, else opens the database for that run only
  (no watcher, no loop) and closes it. It syncs with the tokens from Java
  (`services.StaticTokens`, read-only) through `App.SyncInBackground`, never
  through the Wails bridge, and appends a line to `state/background.log`.
- When the activity shuts down the event emitter is cleared, so a later
  background sync in the same process emits into no dead Wails app.
- Checked on the phone on 2026-12-07: with the app's process killed and the
  launcher in front, Android ran the job at the end of its period in a new
  process; it opened the database headless and pulled a memo written
  meanwhile on another device (242 ms).

## The phone layout (phase F)

- One frontend: `app.mobile` is `Settings.platform.mobile` (true on Android;
  before the first answer an Android user agent counts as a phone, so the first
  screen does not flash the desktop layout). `App.svelte` then shows a phone
  shell: a conflict banner, the screen, and `TabBar` (Today, Items, Calendar,
  Tasks, Search, More). `<html class="mobile">` drives the CSS of the shared
  screens; they keep one markup.
- The system bars: the app draws edge to edge (Android 15 enforces it), so
  `UIService.SafeArea()` returns the insets (`Mobile.SafeAreaJSON`, in device
  pixels; zero on the desktop) and the frontend sets `--safe-top` and
  `--safe-bottom` from them on start and on resize.
- Section 12's mobile column: lists then a full-screen detail with a link
  back (items, tasks, contacts); item properties, attachments and links in a
  *Details* sheet; `PlainEditor` (a text area, a toolbar from
  `lib/mdtoolbar.ts`, `[[` completion by title through `ItemService.Complete`,
  a file button), with the same props and `insert`/`set` as the CodeMirror
  editor; the calendar's Day, Agenda (14 days) and a month overview with dots;
  swipe to complete (`lib/swipe.ts`); `tel:` and `mailto:` links through
  `UI.OpenURL` (an `ACTION_VIEW` intent); Search full screen; sync state in the
  More sheet and in Settings.
- Attachments without paths: Android has no file dialog for `UI.AttachFiles`,
  so the phone picks files with the web view's `<input type="file">` (Wails'
  activity implements `onShowFileChooser`) and sends the bytes.
  `ItemService.AttachData` gained an `insert` flag: false for the editor, which
  puts the reference at the cursor; true for the Details sheet, which adds it
  at the end of the body as `Attach` does.
- Checked on the phone (Android 15) and a tablet (Samsung SM-X230, Android 16)
  on 2026-12-07, screens through DevTools screenshots and the gestures by hand:
  swipe to complete and reopen, toolbar with the keyboard up, `[[` completion,
  attaching a photo from the editor and from Details, the dialer from a
  contact, Back from an item to its list, agenda and month.
- Not done here, for the checklist or *later*: Back closes no sheet (it goes
  back a page, and the sheet closes with it); a tablet gets the phone layout
  (the desktop's side-by-side panes would suit landscape, *later*).
- Noticed while pairing the tablet, not an M6 change: lifed rate-limits failed
  logins per remote address, and behind a reverse proxy every client has the
  proxy's address, so one client failing ten times in a minute would lock all
  out for that minute (HTTP 429). Fixed in decision 0035 (`trusted_proxies`).
  The outage seen that day was something else (the tablet had been given the
  server's IP address).

## The week offline (phase G)

- `TestLongOffline` (`internal/synctest/offline_test.go`) is the milestone's
  criterion at the engine level, against the real server: the phone pairs,
  shares items, events and an attachment with a desktop, then goes offline
  for seven days. Each day it adds memos and edits a note, and four sync
  attempts fail without changing its outbox; the desktop adds 70 notes over
  the week (more than one page of 50 to pull) and syncs. Both also change the
  same objects: different fields and lines of a note (merged), the same title
  (a field conflict), the same line (a conflict copy), delete against edit
  both ways (the edit wins), an event changed by a CalDAV app and the phone
  (different properties merged, the same one a conflict), an event deleted on
  the desktop, a new calendar with an event and a photo on the phone. One
  sync after the network returns leaves nothing pending, uploads the photo
  once, and every device matches the server. The phone then resolves the
  conflicts the way the Conflicts screen does (mark resolved, keep one text,
  delete the copy) and both devices converge again.
- `docs/android-checklist.md` holds what only the phone can check, and the
  week-offline steps that end M6.

## SQLite busy timeout on clients

Client databases wait up to 30 seconds (was 5) for another connection's
write lock; the server keeps 5. `TestConcurrentWriters` (two clients writing
back to back) failed in about one full `go test -race ./...` run in three:
SQLite's busy handler polls with growing sleeps, so a connection that writes
again at once can keep a waiting one out past the timeout. On the phone the
sync (a snapshot applies hundreds of objects in one transaction) runs in the
same process as the screens; a save that waits is better than one that fails
with "database is locked".

## Why

The job and the open app share one database and one lock file, as the CLI
and the desktop app do, so the background path needs no new sync logic. Using
WorkManager instead of a foreground service keeps the phone free of a
permanent notification and lets Android choose when to run it.
