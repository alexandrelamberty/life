# 0018 — Sync in the CLI; the edit flow merges

2026-11-24 · M2 · Spec sections 8, 9, 10, 11; replaces decision 0008

## Decision

- **Automatic sync** runs after a command that wrote to the outbox (the newest
  outbox `seq` grew), when the device is logged in, `sync.auto` is on and
  `--no-sync`/`--offline` is not given. It runs inline after the command's
  output, with a 2-second deadline. A failure is silent (recorded for
  `life sync status`); the command still exits 0, because the change is saved.
  Notices (conflicts, restored items) are printed to stderr.
- **Exit code 6** comes from `life sync` and `life login` only.
- **One sync at a time per database:** an exclusive OS file lock on
  `<database>.lock` (flock / LockFileEx), released by the OS if the process
  dies. The desktop app (M5) takes the same lock.
- **Edit flow, step 7:** when the item changed while the editor was open, the
  buffer is merged with `core/merge` (base: the rendered text, stored in the
  sidecar since M1; local: the buffer; remote: the current item). Conflicting
  fields keep the current value and are recorded (decision 0014); an
  unmergeable body becomes a conflict copy. An item deleted during the edit is
  restored with the edit (an edit beats a delete). Decision 0008 is replaced.
- **diff3 is in-house** (`core/merge`): Myers' line diff with the linear-space
  bisection, then the classic diff3 chunking. Changes on adjacent lines count
  as overlapping, as in diff3 and git. No dependency fitted: the available Go
  libraries diff characters, not lines.

## Why

The spec asks for a background sync "with a 2-second timeout" after write
commands and says sync failures never block local work. Detecting writes by
the outbox avoids marking every command by hand.
