# 0022 — DAV in M3: scope, app passwords and stored formats

2026-12-04 · M3 · Spec sections 5, 6, 7

## Scope

- DAV objects are written only on the server in M3, through `/dav/` and the
  Radicale importer. `/api/v1/sync` (pull and snapshot) still sends only
  collections and items: calendars and address books reach clients as
  collections, their objects do not. M4 adds DAV objects to sync; clients
  then run one snapshot resync (decision 0016) to receive the objects written
  before.
- PROPFIND with `Depth: infinity` is answered as `Depth: 1`.
- Not supported, answered with the full object or no match:
  - `CALDAV:expand` and `limit-recurrence-set` (the full object is returned),
  - partial `calendar-data` and `address-data` (the full object is returned),
  - `RANGE=THISANDFUTURE` overrides (treated as single-instance overrides),
  - `time-range` on VALARM (never matches).

## App passwords

`lifed devices add-dav <name>` creates a `devices` row with scope `dav` and
prints its password once: 120 random bits as 24 lowercase Crockford base32
characters in four groups of six (`xxxxxx-xxxxxx-xxxxxx-xxxxxx`). It is hashed
like a pairing code (case and dashes ignored). Clients send it with HTTP
Basic; the user name is ignored. `/api` and `/dav` share one failure rate
limiter (10 failures per minute per IP). `last_seen` is written at most once
a minute.

## Stored formats

- **Collection colour:** `#RRGGBB` or `#RRGGBBAA`. Apple clients and DAVx⁵
  send the alpha form; Radicale stores it as received.
- **Dead properties** (`collections.props`): key `{namespace}local-name`,
  value an XML fragment, either escaped text or elements that declare their
  own namespaces, so it can be written back into a PROPFIND answer as it is.
- **Sync token:** `https://life.local/sync/<epoch>/<rev>`, where `rev` is the
  collection's newest `changes` row. `CS:getctag` is the same `rev`.

## Index columns

The columns of `dav_objects` are bounds for a coarse SQL filter, not the
event's exact times:

- `dtstart_utc`, `dtend_utc` bound the span of the first instance (RFC 4791
  §9.9 rules, so a VTODO's span may come from DUE, COMPLETED or CREATED).
  Floating times are widened by 14 hours on both sides, the widest UTC offset.
- `rrule_until_utc` is the end of the last instance; NULL when the rule is
  infinite or has more than 50,000 instances.
- The query is `(dtstart_utc IS NULL OR dtstart_utc <= :end) AND (dtend_utc IS
  NULL OR dtend_utc >= :start OR (has_rrule = 1 AND (rrule_until_utc IS NULL
  OR rrule_until_utc >= :start)))`, and every candidate is checked exactly in
  Go (`core/ical`).

## Time zones

A TZID is resolved in this order: IANA name (also with a vendor prefix such as
`/mozilla.org/20050126_1/` removed), the object's own VTIMEZONE, the Windows
zone name, else the time is treated as floating. Recurrence runs in wall-clock
time; an exact DTEND or DURATION keeps its length in absolute time, a DURATION
of whole days keeps its length in days.

## Request traces

`dav_trace_dir` (env `LIFED_DAV_TRACE_DIR`) writes each DAV request and its
response to one file, without the Authorization and Cookie headers. It is
off by default and meant for recording client sessions for
`server/dav/testdata/sessions/`.
