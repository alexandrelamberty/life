# Android app checklist

What the tests cannot check in `life-android`: the phone's lifecycle (leaving
the app, the screen going off, the process being killed), Android's
background job, the Keystore, touch gestures, the keyboard, the file picker
and other apps opened from Life. Go through this list on a phone before
calling an Android change done. The behaviour behind these screens is tested
in `app/services` (Go), `frontend/src/lib` (Vitest) and `internal/synctest`
(`TestLongOffline`: a week offline at the engine level); see
[development.md](development.md).

Build and install a debug APK (see [setup.md](setup.md#android-app-life-android)):

```sh
cd app/wails
wails3 task phone && wails3 task phone:install
```

Pair with a test server, or use test items on your own server, since some
steps below complete, edit and delete. Note the date, the commit, the phone
and its Android version, and anything that fails.

## Install and pairing

- [x] An update installed with `wails3 task phone:install` keeps the
      database: the items and the pairing are still there.
- [x] Settings → Sync: pair with a new `lifed pair` code. A wrong code says
      so; an unreachable server says so instead of hanging.
- [x] Kill the app (swipe it away in recents) and open it again: still
      paired, and it syncs (the token came back from the Keystore).
- [x] Settings → Sync → Unpair, then pair again: the data syncs back.

## When it syncs

- [x] Opening the app syncs (More → Sync shows the time of the last sync).
- [x] A change syncs on its own a few seconds later; check it on another
      device.
- [x] A change made just before leaving the app (Home within 3 seconds of
      saving) still reaches the server: it is sent when the app goes to the
      background.
- [x] Coming back to the app after a change made elsewhere shows it.
- [x] With the app closed and the launcher in front, a change made elsewhere
      arrives within about 15 minutes (or longer if Android saves battery):
      `adb shell run-as org.lifesuite.android cat files/state/background.log`
      shows a line per run.
- [x] Flight mode on: a change is kept (More → Sync shows it waiting; the
      failed sync shows as an error there, not as a dialog); flight mode off:
      it is sent without opening Settings.
- [x] Change the phone's time zone (Settings → Date and time) and come back:
      times of events and tasks move with it.

## Screens

- [x] The tabs at the bottom sit above Android's navigation bar, and the
      top of each screen below the status bar.
- [x] Today, Items, Calendar and Tasks open from the tabs; Search opens the
      search full screen and Cancel closes it; More opens a sheet with
      Journal, Contacts, the item types, Conflicts, Settings and the sync
      state.
- [x] Items: a list, then the item full screen with "‹ Notes" back to the
      list; Details opens a sheet with the properties, attachments, links and
      Delete. Changing a tag or a flag in the sheet saves it.
- [x] Android's Back button goes back a page (item → list). With a sheet open,
      Back also leaves the page (the sheet does not close on its own first).
- [ ] Editor: the toolbar stays above the keyboard and every button keeps the
      keyboard up. Bold and italic wrap the selection, and a second tap
      unwraps it; H adds a heading level each tap; list and task toggle the
      lines. Typing `[[` and a few letters lists matching titles, and a tap
      inserts the link. Preview shows the rendered text, Text goes back to
      the editor. Save and Discard work; Discard of an unchanged
      text asks nothing. -> Toolbar is hidden when the keyboard is up.
- [x] Attachments: 📎 in the editor and Attach… in Details open the file
      picker; a photo attached shows in the text after saving. There is no
      Open or Save… on the phone.
- [x] Calendar: Day, Agenda (today and the next 13 days, days without events
      left out) and Month (dots on days with events; a tap opens the day);
      ‹ and › move by a day, two weeks or a month. New opens the event form.
- [x] Tasks: swiping a task to the right past about a third of its width
      completes it, a short swipe springs back, swiping a completed one
      reopens it (filter *All*); a vertical drag scrolls the list. The task
      opens full screen with "‹ Tasks". 
- [x] Contacts: a tap on a phone number opens the dialer with the number, on
      an e-mail address the mail app.
- [x] Journal: the day first, the list of entries under it; ‹ › move by a day.
- [x] Settings: the sections as tabs at the top; Configuration names the
      config file and the database in the app's storage and shows no
      external editor.
- [x] Dark and light themes (Settings → Appearance) both read well.
- [x] A tablet gets the same layout (side-by-side panes on a tablet are
      *later*).

## The redesigned screens on the phone (v0.9)

The v0.9 redesign (decisions 0098–0109) targets the desktop; the phone must
keep the layout above. Check each screen in both themes:

- [ ] More shows the menu's counts and saved filters; a tap filters.
- [ ] Today: the header stats, capture, the task tabs and the shopping card
      fit the width, nothing cut off; the task row actions work by tap.
- [ ] Items: the filter field and chips wrap; rows show the start of the
      text (links as titles); the item opens full screen, Details as a
      sheet.
- [ ] Tasks: the list (no board), the swipe to complete still works, a task
      with subtasks shows them in its page.
- [ ] Calendar: Day, Agenda and Month as before; a time block shows its
      task.
- [ ] Journal: today's entry with mood and tags; it saves on its own.
- [ ] Contacts: list, star, a contact's page with its typed numbers.
- [ ] Files: locations, the folder list, a file's preview.
- [ ] Whiteboards: the gallery and a board open; Export saves an attachment.
- [ ] Notes tree: the switch keeps the filter and chips; a tap opens a
      category, then an item full screen.

## Bookmarks and feeds on the phone (v0.10)

Update the server before the phone: an older phone stops syncing on the
first bookmark it pulls.

- [ ] Bookmarks: one pane at a time; views, folders (no root folders, no
      Mobile until shown in ⋯ → *View options*), a bookmark's details, triage
      with its actions at the bottom.
- [ ] Share a link from the browser or another app to Life: *Add bookmark*
      opens with the link, and it lands in *Unsorted*.
- [ ] *View options* on the phone: show Mobile there; the computer still
      leaves it out (the options do not sync).
- [ ] Feeds: the unread count in More, an entry opens full screen, read
      and starred follow to the desktop, *Read later* makes a bookmark.

## Conflicts

- [x] Edit the same field of an item on the phone (offline) and on the
      desktop, then sync both: a banner at the top of the phone's screens
      says "1 conflict: tap to resolve", and More shows a red dot.
- [x] The Conflicts screen shows both values; Resolve removes it and the
      banner goes away.
- [x] Edit the same line of a note on both: a conflict copy appears in the
      note's list; keep the text you want, delete the copy, and both devices
      end up with one note.

## The week offline (M6, done when)

The test the milestone ends on (section 17: "a week offline on the phone
syncs back cleanly; conflicts appear and resolve in the UI"). It uses your
real data, so sync everything before you start.

1. Sync the phone and the desktop; More → Sync on the phone shows nothing
   waiting. Note the number of items in Items and of events in the agenda.
2. Turn on flight mode on the phone (Wi-Fi off too) and keep it on for seven
   days. Use the phone as usual: memos, notes, tasks completed and added,
   events, photos attached, something deleted.
3. During the week, also change things on the desktop or with the CLI, and
   on purpose: edit an item on both (different fields), the same title on
   both, the same line of a note on both, and delete on one side something
   you edit on the other.
4. Turn the network back on and open the app. The first sync may take a
   while (it pulls the week); More → Sync then shows "Synced" with nothing
   waiting and no error.
5. Check on the desktop: everything made on the phone is there, the photos
   show, deleted objects are gone, and an object edited on one side and
   deleted on the other was kept.
6. The conflicts show as a banner on the phone and on the Conflicts screen of
   both apps; resolve them there; sync both; nothing is left open, and both
   devices show the same values.

Write the dates, the counts and any surprise in
[decisions/0034-android-app.md](decisions/0034-android-app.md).
