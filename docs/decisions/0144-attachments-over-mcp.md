# 0144 — Attachments over MCP, and deleting their files for real

2026-12-29 · v0.12.0 · Changes 0032, 0041, 0044 and 0134 · Spec sections 10, 11, 13, 14

## Context

An assistant asked to clean up a note found its limits: `life mcp` showed the
links to four files, but not what they were, and could not read, change or
delete them. One held a real password. Deleting it by hand would not have been
enough: clients never removed a file, and the server kept it as long as the
deletion record (180 days), copying it into every new backup. The files were
there because the importer attached everything it found next to a `README.md`.

## Decision

### An `attachments` toolset

- `<type>_get` of every item type lists the item's `attachments`: ID, name,
  media type, size, `created`, and `referenced` (an item links to it, or has it
  as its cover).
- `attachments_list`, `attachments_search` and `attachment_get` read;
  `attachment_create` writes; `attachment_update` and `attachment_delete` are
  `destructive`, the first tools that are, so a client can ask before it runs
  one. Archiving stays the only way to put an item away over MCP.
- **An attachment still never changes** (0032). `attachment_update` makes a new
  one in the old one's place and returns its ID. Changing a row in place would
  need a merge rule, and older clients and servers refuse it.
- **The ID is the check** that `updated` is elsewhere: it stands for one exact
  content, so an ID read before a change matches nothing after it.
- The server stays offline: a file not on the device is described, with the
  command that downloads it. Text is read up to 5 MB, searched up to 1 MB,
  without an index.

### Credentials are hidden by default

`core/secrets` finds what looks like a credential: values of keys that name one
(JSON, YAML, TOML, `.env`, XML, command lines, CSV columns, Kubernetes
secrets), passwords in URLs, private keys, known token formats.
`attachment_get` and `attachments_search` show `⟦secret 1⟧`, `⟦secret 2⟧`, … in
their place; `reveal: true` shows the values.

A change may use the placeholders: as the text to replace, a password is
swapped without entering the conversation; left in the new content, it keeps
its value. The search looks at the hidden text, so it cannot be used to guess a
value.

It goes by pattern. It hides too much rather than too little, and still misses
a secret that nothing names; the tool's description says so.

### Deleting an attachment deletes its file

- On the device that deletes or replaces it, at once, with the copy made to
  open it in another program (`core/attachfiles`).
- On the other devices, with the sync that brings the delete.
- On the server, with the daily cleanup: a deletion record no longer keeps its
  file. New backups leave it out for the same reason.
- A file stays while a live attachment has the same content, or while a change
  not sent yet needs it. The check and the removal share one write
  transaction, and attaching checks its file inside its own.
- Once a day a sync removes the files nothing needs that are older than 24
  hours: what a crash, a file in use, or a version before this one left.

This holds for every way to delete: MCP, the CLI and the app. A file deleted by
mistake comes back only from a backup.

`attachment_update` and `attachment_delete` answer with `file_removed` (from
this device), `same_content` and `may_remain_in`, so an assistant does not call
a secret gone when a backup has it.

### Replacing and deleting follow every reference

A replacement puts the new ID wherever an item names the old one: the owner's
body, as before, and now other items' bodies and cover pictures. Deleting with
its references (0134) also clears the owner's cover. Other items' links to a
deleted file stay and show it as missing.

### The importer attaches only linked files

`life import --markdown` and Settings → Import attach the files a note links
to, and list the others as left out (0041 attached them to the nearest note).
A linked file that may hold credentials is imported and named among the
problems, with the kind found and never the value.

## Consequences

- No migration, and no change to the sync protocol. A device or server still on
  an older version keeps its copy of a deleted file until it is updated.
- After the update, the first daily cleanup of the server and of each device
  removes the files of attachments deleted before it.
- Backups made before a delete, exports and copies made with other tools keep
  the file.
- Notes imported earlier keep their extra files; `attachments_list` with
  `unreferenced` finds those no item links to. The importer added links to the
  files it attached itself, so those count as referenced.
