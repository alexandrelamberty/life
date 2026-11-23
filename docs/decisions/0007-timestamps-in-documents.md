# 0007 — Timestamps in Life Markdown

2026-11-23 · M1 · Spec sections 5, 10

## Decision

- In the editor buffer and in `life <type> show`, `created` and `updated` are
  rendered in the local time zone with offset and milliseconds:
  `2026-11-23T19:20:00.000+01:00`.
- In the export archive they are rendered in UTC in the stored format
  (`2026-11-23T18:20:00.000Z`, decision 0002).
- The parser accepts both forms (any RFC 3339 offset) and converts to UTC.

## Why

- Milliseconds are kept so that rendering never loses information: a parsed
  document gives back the stored value exactly.
- An export must not depend on the time zone of the machine that wrote it,
  otherwise moving a laptop between zones would rewrite every file in a
  `--git` export.
