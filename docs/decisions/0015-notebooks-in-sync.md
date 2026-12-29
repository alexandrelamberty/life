# 0015 — Notebooks in sync: slugs, adoption, deletes

2026-11-24 · M2 · Spec sections 6, 8, 9

## Decision

Slugs are unique per kind (decision 0004) on every database, while IDs are
chosen by clients. So:

- **Adoption.** When a pulled notebook takes a slug held by a local notebook
  the server has never seen (rev 0), the local one is merged into it: its
  items move to the remote notebook (with new outbox rows) and it is deleted
  outright. Two devices that each created the default `inbox` offline end up
  with one. Outbox rows already sent that still name the local notebook are
  dropped: the server cannot have applied them. Deletes are kept
  (2026-12-28): the entry may be on the server, in its former notebook.
- **Tombstones give up their slug.** On the server, and when a client applies
  server state, a deleted collection holding the slug is renamed to
  `<slug>~<id>`; the new collection keeps its own ID. A client still revives a
  tombstone's row when the user creates a *new* notebook with its slug
  (decision 0012).
- **A live local notebook the server knows** gives up its slug to a pulled one
  the same way; its own change later in the same pull gives it its new slug.
- **Delete versus edit for notebooks.** New or edited items in a notebook count
  as an edit of it, so they beat its delete (section 9): a notebook deleted
  remotely while this device has live items in it is kept and pushed again; a
  local delete is dropped when items arrive from the server, or when the
  server answers `not_empty`.
- **Repairable rejects.** `collection`: the client pulls (bringing the
  notebook's tombstone, which the item then keeps alive) and pushes again.
  `slug_taken` for a notebook the server never had: the next pull adopts it.
  If it was deleted here meanwhile there is nothing to adopt: its outbox rows
  and those that put entries into it are dropped (2026-12-28).
  `slug_taken` for a known notebook renamed here: it is renamed to
  `<slug>-2` (or the next free number) and the user is told.
- Calendars and address books are rejected (`entity`) until M3/M4.

## Why

Without these rules the default notebook, created on first use on every
device, would collide on the second device's first sync, and notebook deletes
could strand items. The simulation exercises all of them.
