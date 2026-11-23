# 0011 — `core/items` and `core/editflow` packages

2026-11-23 · M1 · Spec sections 4, 10, 12

## Decision

Two packages are added to `core/`:

- `core/items`: the item service (create, update, delete, archive, convert,
  promote, `set` expressions, reference resolution). The CLI and the Wails
  services call it; neither adds business logic of its own.
- `core/editflow`: edit buffers in `edits/`, launching the editor, the
  validate-and-reopen loop and `recover`. The desktop app's "Edit in $EDITOR"
  uses the same code.

## Why

Section 12 says the Wails side only wraps `core`. Logic placed in `cmd/life`
would have to be written again for the app.
