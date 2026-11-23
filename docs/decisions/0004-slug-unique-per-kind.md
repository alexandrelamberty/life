# 0004 — Collection slugs are unique per kind

2026-11-23 · M0 · Spec sections 5, 6, 7

## Decision

- `collections` has `UNIQUE (kind, slug)` instead of a global `UNIQUE (slug)`.
  A calendar, an address book and a notebook may all be called `work`.
- DAV references in item `links` include the kind:
  `dav:calendars/<slug>/<uid>` and `dav:addressbooks/<slug>/<uid>`, matching
  the `/dav/` URL layout (section 7) and the export layout (section 10). The
  old form `dav:<collection>/<uid>` would be ambiguous.

## Consequences

- Tombstoned collections keep their row (section 6), so a deleted collection's
  slug cannot be reused for the same kind until the tombstone is purged.
  Revisit in M2/M3 if that is a problem (for example a partial unique index
  `WHERE deleted = 0`).
