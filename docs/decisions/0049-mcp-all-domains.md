# 0049 — MCP toolsets for every domain

2026-12-10 · Outside the milestones, alongside M5/M6 · Spec sections 10, 11 · Extends decision 0044

## Context

Decision 0044 built `life mcp` with the `notes` and `articles` toolsets and
listed the next ones: memos, ideas, projects, then tasks, calendar, journal
and contacts. The user wants an assistant to read and change all of them.
The item types reuse the generic tools of `items.go`; the DAV kinds
(events, tasks, journal entries, contacts) need their own, since their
source of truth is raw iCalendar or vCard that must not be re-serialised
(D2).

## Decision

**Memos, ideas and projects** are toolsets on the generic item tools
(list, search, get, create, update, archive). `ideas_list` and
`projects_list` filter by status. `idea_promote` calls `items.Promote`. A
memo needs no title, so the create tools' `title` is optional in the schema;
the item's own validation still asks one of the other types.

**The DAV kinds share `dav.go`**: `<kind>_get`, `<kind>_create` and
`<kind>_update` with the fields of the editor (spec section 10: `summary`,
`due`, `rrule`, `emails`, `addresses`, …), as a `fields` map of document
values (strings, numbers, booleans, lists, null to clear).

- The values go through the editor's own parser (`davdoc.Parse`) over the
  fields the object has, and the change through `davdoc.Apply`. So the tools
  and the editor accept the same values and give the same errors, and only
  the properties whose field changed are rewritten: alarms, photos, custom
  properties and exceptions keep their bytes. Writing back the fields read
  changes nothing, not even `updated`.
- An update carries the `updated` value the model read and is compared in
  the same transaction, as for items.
- Date fields also take words (`tomorrow 9:00`, `fri`, `+3d`), read like the
  CLI's flags in the client's zone; list results carry the current local day
  or time, since the model may not know it.
- A task's `project` may be a project title and its `parent` a task summary:
  the tool stores the project ID and the parent's UID.
- `event_create` gives a timed event without an end one hour, as `life cal
  add` does. A change to a recurring event changes the series; `event_get`
  notes how many occurrences were changed on their own.
- `journal_write` adds text to the day's entry or starts it, without an
  `updated` value (it only adds), as `article_set_status` and `task_done`
  touch only their fields.
- `calendars_list` is shared by `tasks`, `calendar` and `journal`;
  `contacts` has `addressbooks_list`.

**Still no delete tool.** A task or an event is cancelled with its status;
removing an event, a journal entry or a contact through MCP is *later*,
behind an option, as decision 0044 says.

## Consequences

- Toolsets: `articles`, `calendar`, `contacts`, `ideas`, `journal`, `memos`,
  `notes`, `projects`, `tasks`; `[mcp] toolsets` empty offers all of them.
- With every toolset, `tools/list` is one line of about 60 kB on stdio.
- Completing one occurrence of a recurring task stays *later* (decision
  0026), as in the CLI.
