# 0105 — Tags of a share's files and what they are linked to

2026-12-17 · v0.9.0 (redesign), phase I · Spec section 12 · builds on decisions 0076, 0104

## Context

The redesigned Files (decision 0104) shows, under a file's preview, what it
is linked to (a note, a task, an event) and its tags, and has *Link to…* on
the file, its row and the selection. The user kept both in (decision
0098).

A file of a share is not an object of the database: it has no ID, is not
synced, and its share's name only means something on the device that has
the share (decision 0075). *Attach to an item* copies a file into Life; a
link must not.

## Decision

- **Kept on the device, in the settings table**, as the shares are: the key
  `file.<share>:<path>` holds `{"tags": [...], "links": [...]}` (share
  names have no `:`). Not synced and no outbox row: settings are device
  data (decision 0033). `Client.FileMeta`, `SetFileMeta` (tags normalised and
  checked as item tags, `#` dropped, links without repeats, at most 50 tags
  and 100 links; an empty meta deletes the key), `FileMetas` (a share's, by
  path).
- **Links are refs**, as an item's `links` field: an item ID or a `dav:`
  ref (events, tasks, journal entries, contacts). `FileService.Link(share,
  paths, ref)` takes what the search returns (a DAV object's ID becomes its
  `dav:` ref) and refuses a ref that names nothing; `Unlink` removes one.
  `Info` resolves them to a kind and title for the pane; one whose target is
  gone shows as "Missing item" with ×.
- **Link to…** reuses the item chooser (`ChooseItem`), which now offers
  every kind of result when asked (`any`) and names its button.
- **Tags** are edited under the preview (+ Tag, ×) through
  `FileService.SetTags`. `List` adds each file's tags and number of links
  to its entry, so the folder's search finds `#tag`.
- **They follow the file in Life.** `Rename`, `Move` and `Remove` call
  `MoveFileMeta` or `DropFileMeta`, which move or drop the key of the path
  and every key under it (a folder) in one transaction, with the pins
  (decision 0104). Removing a share forgets them. A failure there is logged:
  the file has moved anyway.

## Consequences

- Tags and links live on one device: another device, or the CLI on another
  machine, does not see them. Syncing them needs a share identity across
  devices; *later*.
- A file renamed or moved by another program loses them (they stay under
  the old path, unused).
- The item does not list the files linked to it yet (a reverse lookup over
  the settings); *later*.
- Item tags and file tags are separate: a file's tag does not appear in the
  menu's tag counts or `life search`.
