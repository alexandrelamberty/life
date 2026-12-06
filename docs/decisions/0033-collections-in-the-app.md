# 0033 — Collections in the app: device defaults, a choice instead of an error

2026-12-06 · M5 phase H · Spec sections 4, 6, 7, 11, 12

## Context

When several calendars take tasks (or journal entries, events, contacts in
several address books) and `config.toml` names no default, every creation
failed with "4 calendars take tasks…: choose one with --list, or set
defaults.task_list in config.toml". The CLI user can pass a flag or edit the
file; the desktop app can do neither, so it could not create a task at all.
The app also had no way to create, change or delete a collection.

## Decision

### Defaults live in the client database

A new client-only table, `settings (key, value)` (migration 0005), holds
this device's default collections: keys `default.notebook`, `default.event`,
`default.task`, `default.journal`, `default.contact`, each a collection ID.
An ID, not a slug, so a renamed collection stays the default. The CLI and the
desktop app on one database share them. Settings are local: they do not sync
and write no outbox row (they are not data). Updating a collection so that
it no longer takes a purpose, or deleting it, drops that default in the same
transaction.

### Precedence

The collection a new object goes to (`core/collections`, `Service.For`):

1. The collection named by the command (`--list`, `--calendar`…) or picked in
   the form.
2. `[defaults]` in `config.toml`, but only a key the file itself sets
   (`Loaded.FileDefaults`); built-in values do not count.
3. The default stored on this device.
4. The only collection that takes the object.
5. Items only: the `inbox` notebook, created on first use (decision 0012).
6. When there is no collection of the kind at all: `personal` (calendar) or
   `contacts` (address book) is created, as before (decision 0026).
7. Otherwise: `collections.ChooseError`, listing the candidates.

`config.toml` stays first because it is what a user wrote by hand; the app
shows such a default read-only and says that the file wins.

### Asking instead of failing

The CLI prints the choose error with one line per candidate and the command
that makes one the default, and exits 5:

```
life: 2 calendars take tasks and none is the default; choose one with --list:
  home                  Home
  work                  Work
or make one the default: life collections default <slug> --for task
```

`life collections default [<slug>] [--for …] [--clear]` shows or sets the
defaults; `life collections list` gains a DEFAULT FOR column.

The app's services return the error as `ChooseCollectionError` (code
`choose_collection`, purpose, candidates). The frontend (`withCollection`)
turns it into a dialog: pick a collection, optionally "Use it from now on"
(stores the default), and the write is retried with the choice. Cancel
leaves the form as it was. The task, event, journal and contact pickers show
which collection is the default.

### Collections page; calendars can change what they hold

The desktop app's Collections page creates, edits and deletes notebooks,
calendars and address books and sets the defaults (`CollectionService`). A
calendar's components (events, tasks, journal entries) can be changed after
creation. Removing a component is refused while the calendar holds live
objects of that kind ("Work [work] holds 3 tasks: move or delete them
before it stops taking tasks"). A collection is deleted only when empty, as before.

Another device can still add such an object between the check and the
change. So the components limit what can be **added**: `PutDavObject`
accepts a write to an object the collection already holds with the same
component, even when the collection no longer takes it (section 7, write
rule 3), and `lifed check` asks only that every live object is in a live
collection of its kind. Such objects stay readable and editable; they can
be moved or deleted.

### No slug rename in the app

The slug is part of the DAV URL (`/dav/calendars/<user>/<slug>/`); renaming
it breaks every DAV client that has the collection. The app changes only the
display name, description and colour. `life collections rename` keeps the
slug rename and warns about DAV clients in its help.

## Consequences

- The app works with any number of collections without `config.toml`.
- A device's defaults are not on the other devices; each asks once.
- `core/collections` replaces the default resolution that lived in
  `core/dav` and `core/items`.
