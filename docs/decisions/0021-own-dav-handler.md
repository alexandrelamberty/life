# 0021 — Own CalDAV/CardDAV handler instead of go-webdav

2026-12-04 · M3 · Spec sections 4, 7

## Decision

`server/dav` is lifed's own `http.Handler` for CalDAV, CardDAV and
sync-collection. It does not use `github.com/emersion/go-webdav`. The
libraries that only parse are kept: `emersion/go-ical` and `emersion/go-vcard`
read objects, and `teambition/rrule-go` expands recurrence rules, all inside
`core/ical`.

## Why

The spec (section 4) named go-webdav as a starting point to check at the
start of M3 (open question in section 18). Version v0.8.0 fails on points
the spec requires:

| Requirement | go-webdav v0.8.0 server |
| --- | --- |
| Store and serve objects byte for byte (D2) | `PutCalendarObject` receives a decoded `*ical.Calendar`; GET re-encodes it, so the bytes a client wrote are not the bytes it reads back, and the ETag of a re-encoded body changes |
| `REPORT sync-collection` (RFC 6578) | Not implemented on the server side |
| `PROPPATCH` (displayname, colour, dead properties) | Answers 501 |
| `calendar-query` with recurrence | Filter helpers do not expand overrides, EXDATE or VTIMEZONE, and do not apply the RFC 4791 §9.9 VTODO table |
| Preconditions (`no-uid-conflict` with href, `max-resource-size`, `supported-calendar-component`) | Partly or not reported |

Working around D2 alone would mean keeping the raw text beside go-webdav's
decoded objects and bypassing its GET and PUT paths, which is most of the
server. The protocol surface lifed needs (one principal, PROPFIND
depth 0/1, PROPPATCH, MKCALENDAR/MKCOL, GET/PUT/DELETE/MOVE, four REPORTs) is
small enough to write and test directly.

## Consequences

- `server/dav` holds the XML handling (`xml.go`), properties, and one file per
  method group; `core/ical` holds parsing, zones, recurrence, filters and index
  extraction, so clients can reuse them offline in M4.
- Client compatibility is covered by HTTP-level tests and replayed sessions
  (`server/dav/testdata/sessions/`), and by the manual matrix in
  `docs/dav-compat.md`.
- `go-webdav` is not a dependency.
