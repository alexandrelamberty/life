# 0093 — Notifications in the Android app

2026-12-16 · v0.8.0 (desktop and writing), phase D · Spec sections 8, 12 · builds on 0034, 0091, 0092

## Context

The desktop app shows reminders and sync problems while it runs (decision
0092). Its loop sleeps until the next reminder. Android cannot keep such a
loop alive: the activity's process is stopped soon after the app leaves
the screen, and WorkManager runs at most every 15 minutes (decision 0034).
A reminder must still come on time when the app is closed.

Wails has no Go-to-Java call for an app's own code. One of its bridges,
`Android.Notify` (WailsBridge `postNotification`), reaches Java with a JSON
string.

## Decision

- **Go plans and Android sets alarms.** `App.NotificationPlan(horizon)`
  returns two lists:
  - the notifications to post now: pending reminders (they count as sent),
    snoozes whose time has passed, and the app's own notifications;
  - the notifications of the horizon, each with its time.

  `Reminders.java` posts the first list and sets an `AlarmManager` alarm
  for each item of the second (36 hours, at most 200). A plan replaces the
  alarms of the last one; their ids are kept in the app's preferences.
- **An alarm posts its notification** (`ReminderReceiver`). It then tells Go
  through `nativeShown`: the reminder is marked sent, or the snooze is
  removed.
- **Exact alarms.** The app declares `USE_EXACT_ALARM` (Android 13 and
  later; Life is a calendar and reminders app) and `SCHEDULE_EXACT_ALARM`
  up to Android 12L. When Android refuses exact alarms, the alarm is
  inexact (`setAndAllowWhileIdle`), and Doze may delay it by minutes.
- **When plans are made:**
  - when the app starts and when it leaves the screen;
  - when its data or settings change while it runs. The services ask Java
    through `Android.Notify({"life":"plan"})`, at most once every two
    seconds;
  - after each background sync (`SyncWorker`);
  - every 12 hours, by an alarm;
  - after a reboot, an update of the app, or a change of time or time zone
    (`BootReceiver`, exported for these broadcasts; it only plans).
- **The app's own notifications wait in the settings.** Android's `Poster`
  is `services.QueuePoster`. It keeps a notification as
  `notify.queue.<id>` and asks for a plan. These notifications are sync
  problems, a failed backup and the test notification.
- **Sync failures in a row are kept in the settings**
  (`notify.sync.failed`, `notify.sync.told`), on every platform. A
  background sync opens the services for one run, so memory would forget
  them.
- **Buttons.** *Snooze 10 min* and a task's *Done* go to `ReminderReceiver`,
  which is not exported. It hands the notification as JSON to Go
  (`App.NotificationActionFor`) and makes a new plan, so a snooze becomes
  an alarm. A tap opens the app at the notification's page:
  - from a closed app, the page is in the first URL;
  - in a running app, `location.hash` changes.
- **The JNI calls** (`nativePlan`, `nativeShown`, `nativeAction`) use the
  process's services when the activity runs. Otherwise they open the
  services for the call, as the background sync does. Plans, alarms and
  buttons run on one Java thread, and plans and `ReminderShown` hold one
  Go lock. A reminder is never posted twice in one process.
- **Permission.** Android 13 and later ask the user once, when the app
  starts. No plan is made while notifications are not allowed, because a
  plan marks what it posts as sent. Once they are allowed, the next plan
  posts the reminders of the last 12 hours (decision 0091's catch-up).
- **Channel.** Notifications use one channel, "Reminders", with high
  importance, so they show as heads-up notifications. Android's settings
  can change that. The status bar icon is a bell.

## Consequences

- Reminders come on time while the app is closed, after a reboot too.
  Phones that stop apps hard may hold back alarms until the app is opened.
  Some Xiaomi and other phones need *Autostart* allowed for Life.
- Data that arrives by sync while the app is closed is planned after that
  sync, so its reminders can be up to 15 minutes late (WorkManager's
  period), within the 12-hour catch-up of decision 0091.
- Wails' `Android.Notify` keeps its own behaviour for other JSON. Life's
  copy of `WailsBridge.java` handles `{"life": …}` first.
