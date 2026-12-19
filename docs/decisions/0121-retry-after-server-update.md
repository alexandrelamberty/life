# 0121 — Rejected changes go again when the server is updated

2026-12-19 · v0.10.0 (bookmarks and feeds), rc.3 · Spec sections 6, 8, 9, 11 · Builds on 0041

## Context

A device that is newer than its server makes changes the server cannot
take yet. With v0.10, bookmarks imported on a desktop before the server was
updated were refused with `unknown item type "bookmark"`. A rejected outbox
row is never sent again until its object changes (section 8), so 3,399
imported bookmarks stayed on the device after the server was updated:

- every sync said it was idle, with nothing failing;
- the Conflicts screen listed 3,399 lines and said "fix the object";
- only the CLI had a way out, `life sync retry` (0041).

The upgrade notes say to update the server first, but a device updated
first, or a server restored from an older backup, ends the same way.

## Decision

- **The engine retries after an update.** Before it pushes, and only while
  rejected rows wait, the engine asks `GET /api/v1/health`. When the
  server's version is not the one in the sync state `server_version`, it
  clears every rejected mark (`store.RetryRejected`, as `life sync retry`)
  and records the version.
  - A change the server still refuses is rejected again and waits for the
    next version, so there is no loop.
  - The first time a device sees a version (no `server_version` yet), it
    also retries once: that heals devices stuck before this change.
  - A sync with nothing rejected makes no extra request.
  - The report gets a notice: "the server was updated (v): n rejected
    change(s) sent again".
- **Send again in the app.** `SyncService.RetryRejected()` does what `life
  sync retry` does and wakes the sync loop. Conflicts → *Rejected by the
  server* has the button, and groups the rows by kind and error: one line
  with a count, its first 20 objects and "and n more".
- The status JSON (`life sync status --json`, `client.Status`) is
  unchanged; the grouping is the app's.

## Consequences

- A development server that always reports `dev` does not trigger the
  automatic retry. Send again or `life sync retry` still work.
- Rejected rows go again at most once per server version. That is one
  extra failed push per update for changes that are really invalid.
