# 0123 — A share can be hidden from Files

2026-12-19 · v0.10.0 · Spec sections 11, 12 · Builds on 0075, 0076

## Context

Files lists every network share of the device (0076). The share the
backups are copied to (0075) is one of them, so Files showed a folder of
dated backup files next to the shares people browse, and a click there
could move or delete a backup by mistake.

## Decision

- A share has a `hidden` flag, kept with it in the settings table
  (`share.<name>`, this device only). Hidden, it is left out of Files'
  locations, and so are the folders pinned in it; an address naming it
  goes to the first share shown.
- The flag is set apart from the share's address and password: *Hide in
  Files* / *Show in Files* on its row in Settings → Network shares, or
  `life shares hide|show <name>`, without connecting to it. Saving the
  share again keeps it.
- Nothing else changes: the backups, `life restore <share>:…`, `life
  shares ls` and the settings page still use and list a hidden share;
  `life shares` shows it in a FILES column (shown, hidden).

## Consequences

- Any share can be hidden, not only the backups' one: no automatic rule,
  the user decides.
- With every share hidden, Files says there are no shares, as with none.
