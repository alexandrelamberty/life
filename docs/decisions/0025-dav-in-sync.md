# 0025 — DAV objects in `/api/sync`, and how they merge

2026-12-06 · M4 · Spec sections 6, 7, 8, 9

## Decision

### Protocol

- Pull, snapshot and push carry DAV objects as entity `dav`. The object is
  the `model.DavObject` JSON: `raw` (the source of truth), `href`,
  `collection_id`, `uid`, `component` and the index columns. Snapshots send
  collections, then items, then DAV objects.
- The outbox payload of a DAV change is that JSON too, not the bare raw text
  that section 6 first named: a push needs the href and the collection.
- A pushed DAV object goes through the write rules of section 7, like a DAV
  `PUT`, with the base-rev check of section 8. It is identified by its ID; its
  href may change (a move). New reject codes:
  - `uid_taken`: another live object of the collection has the UID or href;
  - `component`: the calendar does not take this component.
  An object that does not parse is `invalid`; a missing or deleted calendar is
  `collection`.
- Calendars and address books are pushed like notebooks. A client deletes one
  only when it is empty, locally and on the server (`not_empty` otherwise); a
  DAV `DELETE` on the server still takes the objects with it. A collection
  never changes kind.
- The server keeps the `updated` time a client pushes (a DAV `PUT` gets the
  server's time), so clients and server hold identical rows.
- `Life-Protocol` stays at 1: older clients skip entities they do not know.
- A client that synced before M4 has no DAV objects. Its first sync with an M4
  build runs a snapshot resync (reason `dav`); `sync_state.dav_synced = 1`
  records that it happened.
- `MOVE` over `/dav/` is a delete and a new object (new ID), as before.
- When a never-synced local calendar is merged into the server's calendar of
  the same slug (decision 0015), its DAV objects move too.

### Merging (`core/merge.Dav`)

The merge starts from the remote raw text and rewrites only what changed
(`core/ical/lines.go` edits content lines; untouched lines keep their bytes).

- Components are matched by name and `UID` + `RECURRENCE-ID` (events, tasks,
  journals), `TZID` (time zones), `UID` or else content (alarms, others). A
  component one side added is added; one side deleted is deleted unless the
  other side changed it (then remote wins and it is a conflict).
- Properties merge by name, with the vCard group (`item1.EMAIL`). Repeated
  properties merge as sets of lines: `ATTACH`, `ATTENDEE`, `CATEGORIES`,
  `COMMENT`, `CONTACT`, `EXDATE`, `RDATE`, `RELATED-TO`, `RESOURCES`,
  `REQUEST-STATUS`, `IMAGE`, `CONFERENCE`, `EMAIL`, `TEL`, `ADR`, `URL`,
  `IMPP`, `NICKNAME`, `MEMBER`, `RELATED`, `X-SOCIALPROFILE`, `LANG`.
  Attendees are matched by address, so a changed `PARTSTAT` is a change of
  that attendee, not a new one.
- `DTSTAMP`, `LAST-MODIFIED`, `PRODID` and `REV` change with every save and
  never conflict (remote wins). `SEQUENCE` and `X-MOZ-GENERATION` take the
  larger number.
- Without a base (the client never saw the server version), any difference
  is a conflict that remote wins, except that lines and components present on
  one side only are kept.
- A conflict records the whole local object (`conflicts.losing_version`:
  `properties`, `local`, `remote_rev`). If a side does not parse, or the
  result is not a valid object with the remote UID, the remote text wins
  whole and the local one is the conflict.
- Where the object lives (collection and href) merges like a field: a local
  move wins when the server did not move it too.
- Delete versus edit follows section 9: the edit wins.

## Why

The spec named the merge unit ("each property of each component") but not
how repeated properties, attendees or metadata behave. Without these rules,
every two saves from two devices would conflict on `DTSTAMP`, and an
attendee's reply would duplicate the attendee. The simulation
(`internal/synctest`) now runs a fifth of its operations on events, by the
clients and by a phone writing over `/dav/`, and checks that no pending edit
is lost.
