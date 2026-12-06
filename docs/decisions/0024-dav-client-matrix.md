# 0024 — DAV compatibility matrix: DAVx⁵ and Thunderbird only

2026-12-06 · M3 · Spec sections 1, 3, 7, 16, 17

## Decision

The compatibility matrix that must pass before Radicale is switched off
(section 7) covers two third-party clients:

- **DAVx⁵** on Android, with the Android calendar and contacts apps, and
  **Tasks.org** for tasks;
- **Thunderbird** for events, tasks and contacts.

**jtx Board** and the **macOS** Calendar, Reminders and Contacts apps are no
longer required. They may well work (the server follows the same RFCs and the
hand-written `macos.txt` session stays in the replay tests), but they are not
tested before the cut-over.

## Why

Life Suite is meant to replace these apps, not to keep them working: the
`life` CLI (M4), the desktop app (M5) and the Android app (M6) take over
calendars, tasks, journal and contacts. Third-party DAV clients stay for what
the suite does not do itself, which is the phone's calendar and contacts
through DAVx⁵, and Thunderbird on the desktop.

- jtx Board needs a paid version to sync with a server, and it is the only
  Android app that shows journals. Journals are covered without it: by the
  automated tests and by create/read/refuse/delete checks with curl against
  the test server. D9 is unchanged: journals stay VJOURNAL.
- No Mac is in daily use. macOS stays a supported platform for `life` and the
  desktop app (decision 0020); only the macOS DAV apps leave the matrix.

## Results that led to M3's check (2026-12-05 and 06)

Test server: `lifed` in an LXC container behind Traefik, with a fresh import
of the Radicale data (284 objects, 0 rejects).

- DAVx⁵ 4.5.21: account set up from the URL alone; calendars, task lists and
  address book listed and synced.
- Thunderbird: calendars and address book added and synced.
- The hand checks of `docs/dav-compat.md` (changes made in one client reach
  the other, in both directions, for events, tasks and contacts; renaming and
  recolouring a collection): all passed.
- `scripts/dav-smoke.sh` through Traefik: every check passed (discovery,
  collections, ETags and preconditions, recurrence with exceptions, all-day and
  time zones, tasks, multiget, MOVE, contacts, sync-collection).
- Journals with curl: create, byte-for-byte read, duplicate refused, list,
  delete.
