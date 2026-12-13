# Changelog

What changed in each release of Life Suite, for the people who use it. One
version covers the whole suite: `lifed`, `life`, the desktop app and the
Android app. The section of a version is the text of its GitHub release
(decision 0069); its pre-releases (`-rc.1`, …) use the same section.

## v0.4.0 — Editor, preview and views

The first release after v0.1.0-rc.1. It holds the work planned as v0.2.0
(website), v0.3.0 (editor and preview) and v0.4.0 (views).

### Website

- The site's name, slogan and license live in the Hugo config, not in the
  app (decision 0051).
- With a site per section, "home" is the main domain's site (decision 0052).
- Switch an existing site between one site and a site per section, with
  `life site layout` or Settings → Website (decision 0053).

### Editor and preview

- A reading layout for the rendered text: GitHub alerts, code with its
  language and a Copy button, heading anchors (decision 0055).
- Tick checklists in the text and in the editor's preview (decision 0054).
- Mermaid and Graphviz diagrams and TeX math, in the app and on the website
  (decision 0056).
- ODS, XLS (Excel 97–2003), DOCX and ODT files shown in the app and on the
  website (decision 0057).
- Render HTML, Markdown and SVG code blocks and files (decision 0058).
- Sketches: draw in an item with a pen (pressure, palm rejection, eraser end),
  saved as an editable SVG (decision 0059).

### Views

- Side columns that resize and hide (decision 0060).
- Item lists sort six ways, with pinned items on top and a status filter
  (decision 0061).
- Ctrl+K opens an item in the window or in the quick viewer (decision 0062);
  the viewers' pin keeps several open (decision 0068).
- Open an attachment in its program, or pop its viewer out into a window of its
  own (decision 0063). A long attachments list scrolls under its heading.
- The calendar shows a range of hours; on the phone, tasks name their list
  (decision 0064).
- Projects list several source code URLs and websites (decision 0065). Update
  `lifed` before the clients: an older server refuses these fields.
- Shopping lists on Today, as task lists (decision 0066).
- Settings → Logs shows the app's log (decision 0067).

## v0.1.0-rc.1 — first public pre-release (2026-12-12)

- `lifed`, the server: sync, CalDAV/CardDAV, backups, Radicale import.
- `life`, the offline-first CLI, with an MCP server (`life mcp`).
- The desktop app for Linux and Windows, and the Android app.
- A Hugo website from published items.
- Install scripts, `.deb`/`.rpm` packages, the `ghcr.io` image and a signed APK.
