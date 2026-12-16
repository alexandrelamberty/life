# 0092 — Notifications in the desktop app

2026-12-16 · v0.8.0 (desktop and writing), phase C · Spec section 12 · builds on 0090, 0091

## Context

`core/remind` works out the reminders (decision 0091). The desktop app now
shows them as notifications, with sync problems too (the user's choice,
2026-12-16). The spike (decision 0090) showed that Wails' notifications
service works on Linux, buttons included. It also showed that the service
fails the app's start when there is no D-Bus session.

## Decision

- **The notifier lives in `app/services`** (`NotifyService`), the same on
  every platform. Each program brings a `Poster` that shows a notification:
  - on the desktop, Wails' notifications service: D-Bus on Linux, toasts
    on Windows;
  - on Android, its own (phase D).
  - The desktop registers the service only when a D-Bus session bus answers
    (Linux) or on Windows. Elsewhere the app runs without notifications, and
    Settings → Notifications says so.
- **Sending starts once the program says the poster is ready**
  (`App.NotificationsReady`), after Wails' service has started.
- **The loop.** While the app runs, the loop sends the pending reminders,
  marks them sent (decision 0091), then sleeps until the next reminder.
  - A write by the app or another process wakes it, and so does a change of
    `[notify]`. It looks again every 15 minutes at the latest.
  - A reminder that cannot be shown is marked sent all the same and logged.
    Otherwise, a computer without a notification server would try every
    reminder again and again.
- **Buttons.**
  - A click on the notification opens what it is about in the main window:
    the event, the task, the memo, Tasks for the past-due count, Conflicts.
  - *Snooze 10 min* shows it again 10 minutes later. The snoozed
    notification is kept in the device's settings, so it survives a restart.
  - A task's notification also has *Done*, which completes the task.
  - Opening works from the reminder's key alone, so a notification posted
    before the app restarted still opens.
- **Sync problems** are notified when `notify.sync` is on:
  - conflicts after a sync that found new ones;
  - sync failing for an hour without a success, told once until a sync
    works again;
  - a scheduled backup that failed, once a day.
- **Settings → Notifications** holds the `[notify]` keys:
  - each kind on or off;
  - the reminder before events without an alarm (none, 5 minutes to 1 day);
  - the time of a day's reminders.

  It also has *Send a test notification* and lists what is coming in the
  next two days. The keys change in `config.toml` as on the Configuration
  page (decision 0040).

## Consequences

- Notifications come only while the app runs. Closing the window keeps the
  app in the tray. A reminder missed while the app was closed comes when it
  starts, up to 12 hours late, unless its event is over (decision 0091).
- Wails' service keeps its button sets in
  `~/.config/life-desktop/notification-categories.json`.
- With the CLI and the app on one computer, only the app notifies:
  `life reminders` lists and sends nothing.
