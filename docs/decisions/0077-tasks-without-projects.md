# 0077 — Tasks without projects

2026-12-15 · v0.6.0 (tasks, projects and collections), phase A · Spec sections 5, 6, 11, 13

## Context

Since M4 a task belonged to a project when its `CATEGORIES` held
`project:<project-id>` (spec section 5). The task form had a Project
picker, the Tasks page a project filter, `life task add|list --project`,
`life project tasks`, the MCP tools a `project` field, and the links table
a `project` link from the task to the project. A project also had a
`task_list` field: the calendar its tasks went in.

The roadmap for v0.6.0 detaches tasks from projects: tasks stay plain
CalDAV, as every other CalDAV client sees them, and projects have no tasks
for now. The data model is settled before the features built on it.

## Decision

**A `project:<id>` category is an ordinary category.** Nothing reads it any
more: the task document has no `project` field (the category shows in
`categories`), `dav.Task` and `dav.TaskFilter` have no project, and no link
is indexed for it. The tasks are not rewritten: a raw object is never
re-serialised for a field nobody asked to change, and other clients may
still use the category. Tasks made before are found with
`life task list --category project:<id>`.

**Removed:** the Project picker of the task form and the project filter of
the Tasks page (with the project title on task rows), `life task add
--project`, `life task list --project`, `life project tasks`, and the
`project` filter and field of the MCP task tools.

**Added:** `life task list --category c`, which `dav.TaskFilter` already
supported.

**`task_list` is read, not shown.** Meta decoding refuses unknown keys, so
older clients and servers would reject a project whose meta they cannot
read, and this version must read what they wrote. `ProjectMeta.TaskList`
stays, tagged `meta:"-"`: `model.MetaFields` skips such fields, so it is
neither a frontmatter field nor a `set` key, and a project saved from its
document drops it (the document is parsed into a fresh meta).

**Migration 0006 (client and server)** deletes the links of kind `project`,
which only the task categories made. Data only: the schema does not change,
but the version does, so a build before v0.6.0 refuses the migrated
database (update `lifed` first, then the devices, as always).

## Consequences

- An edit buffer of a task written before v0.6.0, with a `project:` line,
  fails to parse (unknown key): drop the line, or add the category.
- A project's page no longer lists tasks among its backlinks.
- Projects with tasks of their own, if they come back, get a new design;
  this one is not kept for them.
