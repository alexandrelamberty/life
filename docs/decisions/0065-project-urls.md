# 0065 — Projects list their source code URLs and websites

2026-12-13 · v0.4.0 (views), phase F · Spec sections 5, 11, 12

## Context

A project had a status, dates, an area and a task list. Software projects
live in one or more repositories (a forge, a mirror) and have sites (the
product, its documentation); the user kept those URLs in the body, where
no tool could find them. Every type field was a single value: text, a date
or a number.

## Decision

**Two lists of URLs.** A project has `sources` (where its source code is)
and `websites`, each a list of absolute `http://` or `https://` URLs, at
most 20, without duplicates. In the frontmatter they are YAML lists,
written like tags (`[]` when empty; on one line while short, one URL a
line when long):

```yaml
sources:
  - https://git.example.org/me/life-suite
  - https://github.com/me/life-suite
websites: ['https://life.example.org']
```

**A list kind of type field.** `model.FieldList` is a field of type
`[]string`. Its `Value()` is a `[]any` of strings (as JSON and YAML decode
a list), so converting between types, extra keys, the CLI's JSON output,
MCP and the website treat it like any decoded list. As text (`set`, the
MCP fields, `String()`) its values are separated by spaces; a comma at the
end of a value is dropped, so `a, b` works. URLs have no spaces.

**Set like tags.** `life project set <ref> sources+=<url>` adds,
`sources-=<url>` removes, `sources=<url> <url>` replaces and `sources=`
clears; `+=` and `-=` now work on every list field, not only tags and
links. There are no `--source` or `--website` flags on `life project new`:
like the other type fields, they are set with `set` (the plan had flags).

**Everywhere a field shows.** The app's properties column lists each URL,
host and path, opening in the browser, with × to remove it and a field to
add one (`Field.kind` "list", `Field.values`). `life project show` prints
them; MCP's project tools take them as text separated by spaces; the
website's page has them in `params.sources` and `params.websites`, for a
theme to show.

## Compatibility

Meta refuses keys it does not know (`DecodeMeta`), so that an older client
cannot drop a newer field. A project with `sources` or `websites` is
therefore unreadable to an older `lifed` or client: an older server
rejects that change (it shows in Conflicts as rejected, and the others
sync), and an older client stops at it when it pulls. Update the server
and every device before setting these fields. No migration and no
`SchemaVersion` bump: the fields are optional and absent from every
existing project.
