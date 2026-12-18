# 0114 — The Bookmarks screen

2026-12-18 · v0.10.0 (bookmarks and feeds), phase C · Spec section 12

> Superseded in part by [0119](0119-bookmarks-redesign.md): Bookmarks has its own screen (`#/bookmarks`)
> with views, triage and link checks; the list in Items below is gone. The Add dialog, import, export,
> browser sync and site icons stay as described here.

## Context

Bookmarks are items (decision 0112) and can be imported from the browsers
(decision 0113). The app needs a place for them between Contacts and Files,
as the roadmap asks, on the desktop and the phone. A list of thousands of
links reads differently from a list of notes: a link is recognised by its
site, opened in the browser rather than read in the app, and added by pasting
a URL rather than by writing.

## Decision

- **A screen, not a new list.** Bookmarks is an entry of the menu between
  Contacts and Files (and of the phone's More sheet) that opens the item list
  of type `bookmark` (`#/items/bookmark`). Everything the item lists do —
  filters, categories as a tree, selection, saved filters — works on it
  unchanged. The rows differ: the site's icon instead of the type's, the
  address instead of the excerpt, and an ↗ that opens the URL in the browser
  (on hover on the desktop, always on the phone). Enter and the row's menu
  open it too. The item's own page shows the link under its title.
- **Not in All items.** Bookmarks and feeds (`model.SeparateTypes`) are left
  out of the All list and its count (`ItemFilter.NotTypes`), since a browser
  import would bury the notes under thousands of links. A notebook's list,
  search and the palette still show them. The type's own list is unchanged.
- **Add bookmark** (`BookmarkService.Add`): a URL, and optionally a title, a
  category and *Read later* (`read_status: unread`). A bare host gets
  `https://`. Without a title the app reads the page's (`og:title` or
  `<title>`, the first MiB of the page, 10 s), else uses the URL. A URL saved
  already (`items.URLKey`) is shown as it is typed (`SameURL`), and adding it
  opens that bookmark instead of adding a second. It goes to the notebook of
  the list shown, else to `bookmarks`, the notebook imports go to (made when
  missing; `bookmarks.Save`, used by `life bookmark add` and MCP's
  `bookmark_create` too, which also take a notebook). The item list's text filter also
  matches the `url` field, so a pasted address finds its bookmark.
- **Import and export on the desktop.** Import lists the browser profiles
  (`BookmarkService.Browsers`, the system's default browser first) and *A
  file…*; choosing one runs the import dry (decision 0113) and shows its
  counts; *Import* runs it for real. Export saves the HTML bookmark file with
  `shell.SaveData`. Both need `Platform.browsers`, true on the desktop only:
  Android has no browser profiles to read and no file to save to.
- **Site icons** are fetched by the app, not loaded by the page: the page
  asks `/favicon/<host>`, which the app serves from its cache in the state
  directory (`favicons/<host>.icon`, or `.none` for a site without one) and
  otherwise fetches: the icon links of the site's home page (the one
  nearest 32 pixels, Apple touch icons last, SVG and mask icons skipped),
  else `/favicon.ico`, at most 256 KiB, https then
  http, six at a time, one fetch per host at once. An icon is kept 30 days, a
  miss 7; a stale icon is served when the site does not answer. The host must
  look like a host name (letters, digits, dots, dashes, a port). The page
  shows a globe while there is none.
- **`app.favicons`** (default on) turns this off: no request goes to the
  sites and a globe stands for every icon. Settings → Appearance has the
  switch.
- **Share to add on Android.** The activity takes `ACTION_SEND` of
  `text/plain`; the shared text arrives as `#/items/bookmark?add=<text>`, the
  page takes the first `http(s)` URL of it (`sharedURL`: browsers share the
  URL alone, other apps a title or sentence around it), replaces the address
  (Back does not open the dialog again) and opens Add bookmark with it.

## Why

- Reusing the item list keeps one code path for filters, categories,
  selection and the phone's layout; a separate screen would have duplicated
  them for a list that differs only in its rows.
- Leaving bookmarks out of All items rather than out of search: All is the
  list of things one writes; search is for finding anything.
- Icons fetched by Go and served from the app's own origin keep the page
  from loading anything from the web, send no referrer or cookies, and make
  one request per site rather than one per bookmark and per launch.
  Fetching is still a request to each bookmarked site, which says that this
  computer has the bookmark; hence the switch.
- Fetching the page title on Add saves typing the one thing a bookmark is
  known by; an import keeps the titles the browser had and fetches nothing.

## Consequences

- Phase D's browser sync (decision 0115) will add its state to this screen;
  the Feeds screen (decision 0117) will be a menu entry next to it in the
  same way.
- Opening the URL uses the shell's `OpenURL`, so on the desktop it is the
  system's default browser, not the one the bookmark came from.
- The cache grows by one small file per bookmarked host; it is safe to
  delete.
