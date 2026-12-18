# 0115 — Syncing bookmarks with browsers

2026-12-18 · v0.10.0 (bookmarks and feeds), phase D · Spec sections 6, 11, 12

## Context

The roadmap asks for bookmarks that "sync automatically to the chosen (or
default) browser". Bookmarks are items (decision 0112) and come in from the
browsers by import (decision 0113), once. Keeping both sides the same needs
something that runs inside the browser: no browser lets another program
change its bookmarks while it runs (Firefox keeps `places.sqlite` open and
overwrites outside writes; Chromium rewrites `Bookmarks` from memory). The
plan (decision 0112) chose a WebExtension with a native messaging host,
both ways, the whole bookmark tree, for Firefox and the Chromium family
(Chrome, Chromium, Brave, Edge, Vivaldi) on Linux and Windows.

## Decision

### The pieces

- **The extension** (`extension/`) is one code base for both families, with
  a manifest each (Manifest V3; Firefox 115+, Chromium 110+). It reads the
  tree with `bookmarks.getTree`, starts the host with
  `runtime.connectNative("org.lifesuite.bookmarks")`, sends every bookmark
  (ID, title, URL, folder path from the root's key: `toolbar`, `menu`,
  `other`, `mobile`), does the changes the host sends back, and reports each
  one's result with the bookmark as it ended. It syncs when the browser
  starts, three seconds after the last bookmark change (its own changes do
  not count), every five minutes (`alarms`: native messaging cannot reach
  the extension from outside, so changes made in Life wait for this), and
  from its popup's *Sync now*. Each profile gets a random install ID, kept in
  `storage.local`: the *target*.
- **The host is `life`.** A browser starts the program a manifest names with
  its own arguments (Chromium: the extension's origin; Firefox: the
  manifest's path and the extension's ID); `life` sees them
  (`browsersync.IsHostCall`) and runs `browsersync.Session` on stdin and
  stdout instead of a command. It works on the same database as the CLI, so
  the desktop app notices the changes (`PRAGMA data_version`) and syncs them
  to the server. No server sync runs from the host: the browser has closed
  the port by then.
- **Messages** are native messaging's: a 32-bit length in the machine's byte
  order, then JSON. A browser takes at most 1 MiB from the host, so the
  host's changes come in pages of at most 768 KiB; the extension answers
  each page with its results in one message and gets the next page.
- **Registration**: `life bookmark sync install` writes the host manifest
  where each browser looks (files on Linux; files and `HKCU` registry keys on
  Windows), naming the running `life` program, and writes the extension to
  `browser-extension/` in the data folder. A browser counts as present when
  its own files are there (`profiles.ini`, `Local State`), since writing the
  manifest makes its folder. The desktop app's Browser sync dialog does the
  same with the `life` program found next to the app or on `PATH`; the app
  cannot be the host itself, as a GUI program's standard streams are not
  dependable on Windows.
- **The extension's IDs** are fixed: Firefox's in its manifest
  (`bookmarks@lifesuite.org`); Chromium's by a public key in its manifest
  (`goegjadgikeonmogaffgdklceihanopj`), so an unpacked copy loaded from any
  folder has it and the host manifest can allow it. The private key was not
  kept: unpacked loading needs none. A Chrome Web Store listing would get
  its own ID, to add to `allowed_origins` then.

### The merge

`browsersync.Merge` is pure and table-tested. For each browser profile the
client keeps pairs of a browser bookmark and a bookmark item, each with the
title, URL and category both sides had when they last agreed (migration
0008, client-only: browser sync is per device). Each side keeps its own
values in the base, so a browser that tidies a URL (`https://go.dev` →
`https://go.dev/`) or a category written without a root (`Dev`, which lives
in *Other bookmarks › Dev*, read back as `Other / Dev`) is not a change.

- **Fields merge one by one** against the base: a side that changed a field
  gives its value; when both changed it, Life wins (the store is the
  record, and a conflict needs someone to see it; Life's value wins and the
  browser gets it).
- **Folders are categories**: a path from a root key is the root's name and
  the folders (`Toolbar / Dev`), as in an import. A category goes under its
  root; one that starts with no root, or with one the browser lacks
  (Chromium has no bookmarks menu), goes under *Other bookmarks* with all
  its levels. The extension makes the folders it needs and, after a sync,
  removes the folders its moves and removals left empty, and no others.
- **Removing**: a bookmark removed in the browser is archived in Life, not
  deleted (reversible, and the item may have notes). An item archived or
  deleted in Life is removed from the browser. If the other side changed it
  since the last sync, the change wins over the removal: the item is
  unarchived, or a new one made, or the bookmark made again.
- **Pairing** a browser bookmark not paired yet: with the item that has its
  URL (`items.URLKey`), Life's title and category winning, but an item
  without a category takes the browser's folder (a bookmark added in Life
  with no category should not pull the browser's copy out of its folder); an
  archived item comes back with the browser's values (it was added again
  there); a URL another bookmark already has is left alone (the browser's
  second copy: an item per URL, decision 0112); else it becomes a new item
  in the notebook `bookmarks`. An item not paired yet becomes a browser
  bookmark. So a first sync, with nothing paired, removes nothing.
- **Pairs are written when both sides have the values**: at once for pairs
  whose browser side needs nothing; for browser changes, when the extension
  reports them done, with the bookmark as the browser ended it. A change the
  extension did not report is computed again by the next sync (a bookmark
  made but not reported pairs by URL then).
- **Held back**: a sync that would remove more than 20 bookmarks and more
  than a tenth of the pairs (browser removals and Life archives together)
  changes nothing and records why, as a browser that lost its bookmarks (a
  new profile, a reset) would otherwise empty Life, and the other way round.
  `life bookmark sync allow` or the app's *Allow* lets the next sync go
  ahead once. A profile can also be paused, or forgotten (its next sync
  pairs by URL again).

### Not synced

Separators, the order inside a folder (new bookmarks go at the end), Firefox
tags (the WebExtension API does not show them), descriptions, and
`place:` queries. Flatpak and Snap browsers cannot start `life` from their
sandbox. macOS is not a target for browser sync yet.

## Why

- A WebExtension is the only way both families allow live changes to their
  bookmarks; native messaging is the only way an extension reaches a local
  program without a server. Polling every five minutes is the price of the
  browser starting the conversation.
- Using `life` as the host keeps one program that writes the database the
  way every other command does, with outbox rows, so the server sync needs
  nothing new.
- The base per side, rather than one shared value, makes the merge robust to
  each browser's own normalising, which no list of rules would cover.

## Consequences

- Firefox's release builds install only signed extensions. Signing needs an
  addons.mozilla.org account (the project owner's); until then Firefox loads
  the zip as a temporary add-on or, in Developer Edition and Nightly, with
  signatures off (docs/setup.md, *Bookmarks in the browser*). The Chromium
  family loads it unpacked with Developer mode on.
- A browser that also syncs its bookmarks across computers itself should be
  synced with Life on one computer only, or both would add each other's
  bookmarks again.
- Updating Life means running `life bookmark sync install` again (the
  extension's files) and reloading the extension in the Chromium family.
