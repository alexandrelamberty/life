# 0032 — Attachments: immutable rows, upload before push, lazy download

2026-12-06 · M5 · Spec sections 6, 8, 10, 11, 12, 13

## Decision

### An attachment never changes

An `attachments` row (owner item, file name, media type, size, SHA-256) is
written once and then only deleted. A put on a live row with other content is
refused (`store.PutAttachment`). There is nothing to merge: when a sync finds
both sides changed an attachment, the server's delete wins, a local delete is
rebased on the server's rev and pushed again, and otherwise the server's row
is taken. To replace a file, attach the new one and delete the old.

The row syncs like any object, as entity `attachment`, with
`collection_id` NULL in `changes`. The snapshot order is collections, items,
attachments, DAV objects, so an owner arrives before its files. Deleting an
item keeps its attachments; `life doctor` lists them as orphans.

### Files are content-addressed and uploaded before their row

Clients and the server keep files in `blobs/ab/cd/<sha256>` (the first two
byte pairs of the hex digest as folders). A write goes to `blobs/tmp/` and is
renamed into place after its digest was checked, so a file in place is
always complete. The client's store is `blobs/` next to its database.

Before a sync pushes an attachment row it uploads the file: `HEAD
/api/v1/blobs/<sha256>`, then `PUT` when the server lacks it. The server
checks the digest (`400` on a mismatch) and the size limit (`413`, 50 MB by
default, `[limits] blob_bytes`). A `PUT` of a file the server already has
answers `204` and refreshes the file's age. The server refuses an attachment
row whose file it does not have, or whose size differs, with the new reject
code `blob`; the client keeps the op and tries again after the next pull.
When the file is not on the client either (attached on a device that has not
uploaded it yet), the op waits in the outbox.

After a resync caused by an epoch change (the server was restored from a
backup), the client uploads every file of a live attachment the server
lacks, so a restore without its blob folder heals itself from the devices.

### Files are downloaded when needed

By default a client downloads a file when it is first needed: `life
attachment get` and `open`, the item view's open and save, or an image shown
in a rendered body. `sync.attachments = "all"` downloads every missing file
after each sync instead, for a device that must work offline. Clients never
delete files from their own store in v1.

### The server deletes unused files after a grace period

Once a day, after purging tombstones, `lifed serve` deletes files that no
`attachments` row names (tombstones count, so a file lives as long as its
row's tombstone) and that are older than 24 hours. The grace period covers a
file uploaded whose row has not been pushed yet. `lifed check` checks that
every live attachment's file is present with the right size; `--blobs` also
reads each file and checks its digest.

### The app shows only safe types inline

The desktop app serves files at `/attachment/<id>` from its own origin. Only
PNG, JPEG, GIF, WebP and PDF are served inline; every other type, SVG and
HTML included, is sent as a download (`Content-Disposition: attachment`,
`application/octet-stream`). Every answer has `X-Content-Type-Options:
nosniff` and a `sandbox` Content-Security-Policy, so no file can run script
with the app's rights.

### Export format 2

The archive gains `attachments/attachments.json` (the live rows) and one file
per digest, `attachments/<sha256>`. `manifest.json` has `"format": 2` and
lists in `missing_files` the digests it could not include (a file not on
this device and not downloadable). Import checks each file's size and digest
before it adds the row; a row whose file is missing or wrong is skipped and
reported. Format 1 archives import unchanged.

## Why

Immutable rows keep attachments out of the merge code, which stays pure and
small; editing a binary file in place is not a use case. Uploading before
pushing means the server never names a file it cannot serve, so a client
that pulls a row can always fetch its bytes. Content addressing makes
uploads idempotent and stores a file attached twice once. Lazy download is
the right default for phones and small disks; the setting covers laptops
that travel. A file served from the app's origin could otherwise run script
(an SVG or HTML file can hold one) with access to every service binding.
