# 0002 — Fixed-width millisecond timestamps

2026-11-23 · M0 · Spec sections 5, 6

## Decision

All stored and exchanged timestamps use exactly `2006-01-02T15:04:05.000Z`
(UTC, three fractional digits). `model.Timestamp` serialises this way in JSON,
text and SQL; `model.Now()` truncates to milliseconds so values round-trip.

## Why

Go's `RFC3339Nano` drops trailing zeros, so string lengths vary and
lexical order (used by `ORDER BY updated` on TEXT columns and the
`items_type` index) no longer matches time order. The format is still valid
RFC 3339.
