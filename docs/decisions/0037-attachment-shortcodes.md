# 0037 — Attachment shortcodes: embed audio, video, PDF, sheets and text

2026-12-07 · after M6 phase G (UI work on the desktop app) · Spec sections 10, 12, 13

## Context

An attachment showed in a body only as an image (`![name](attachment:<id>)`)
or as a link to open in another program. Audio, video, PDF, spreadsheets and
text files could not be read or played inside the note. The app's web views
have no PDF viewer of their own (WebKitGTK on Linux, Android's WebView), and
`AttachmentHandler` sent audio and video as downloads. Other kinds of media
(3D models, diagrams) should be addable later without new syntax.

## Decision

### Syntax: Hugo-style shortcodes, one per line

```
{{< attachment <id> >}}                   the viewer is chosen from the file's type
{{< audio <id> start=1:30 loop >}}        or named: image, audio, video, pdf, sheet, text (model: 0038)
{{< sheet attachment:<id> sheet="Budget 2026" rows=200 header=false >}}
```

A shortcode stands alone on its line (up to three spaces of indent, as other
blocks); inline, in a code span or block, or with an unclosed quote it stays
text. Arguments after the ID are `key=value` (double quotes for spaces, `\"`
and `\\` inside) or bare flags. The text keeps the shortcode as written: the
CLI, export and other Markdown tools see it as text. `![name](attachment:<id>)`
stays the way to show an image.

### Go renders a placeholder, the app mounts a viewer

`core/render` parses shortcodes as a block and renders
`<div class="life-embed" data-kind data-id data-mime data-args>` around a
plain link to the file. `Options.AttachmentInfo` gives the file name and media
type; an unknown name, a shortcode without an ID and a missing attachment
render a visible error line instead. The sanitiser allows these four data
attributes on `div` only, each against a strict pattern, and nothing else: a
body never yields an `iframe`, `audio` or `video` element itself.

The app has a registry of viewers by kind (`frontend/src/lib/embeds/viewers.ts`),
each a component loaded the first time it is needed. `Markdown.svelte` mounts
them into the placeholders; when the same text is rendered again (the editor's
preview), a viewer whose placeholder is still there is moved, not remounted,
so a video keeps playing. A new kind of media is a component in the registry
and its name in `render.Kinds`.

| Kind | Viewer | Arguments |
| --- | --- | --- |
| image | `<img>` | `width`, `alt`, `caption` |
| audio | `<audio controls>` | `start`, `loop`, `caption` |
| video | `<video controls>` | `width`, `start`, `loop`, `muted`, `poster=<image id>`, `caption` |
| text | text files highlighted as code, or Markdown rendered, both by Go (`ItemService.Preview`); the first MB | `lang`, `height`, `caption` |
| pdf | pdf.js (legacy build) in a sandboxed iframe; the first 200 pages | `page`, `height`, `caption` |
| sheet | `core/sheet` reads CSV (comma, semicolon or tab) and XLSX (excelize); a table with tabs per sheet; 500 rows × 50 columns | `sheet`, `rows`, `header=false`, `height`, `caption` |

Lengths accept a number with px, rem, em, %, vh or vw, and nothing else, so an
argument cannot write CSS. Formulas in XLSX are not evaluated: a cell shows the
value saved with the file. ODS, DOCX and ODT are links for now.

### PDF runs in a sandbox

pdf.js has had a flaw that ran script from a crafted PDF (CVE-2024-4367).
It runs in an iframe with `sandbox="allow-scripts"` and no
`allow-same-origin`: an opaque origin with no access to the app's bindings or
storage. The frame cannot fetch from the app, so the parent posts it pdf.js,
its worker and the PDF's bytes; the frame imports them from blob URLs it
creates. `isEvalSupported` is off. Android's WebView refuses to start a
worker in that frame, so the frame waits for the worker's first message and,
when the worker fails instead, imports its code and lets pdf.js parse in the
frame itself: slower on long files, but still inside the sandbox.

### Frames, icons and file links (2026-12-08)

Every viewer sits in one frame (`EmbedFrame.svelte`): a header with the
file's icon, name, size and what the viewer knows (pages, length,
dimensions, rows, lines, a model's size), the viewer's own buttons and an
Open button; the `caption` argument under the viewer. The icon comes from
the file's kind (`lib/embeds/filekind.ts`: image, audio, video, PDF, sheet,
code, text, 3D model, archive, document, other), tinted per kind, and is the
same in the Attachments panel. The placeholder carries the file's size
(`data-size`). A Markdown link to an attachment is rendered as
`<a class="life-file" data-mime data-size>` (goldmark drops `data-*` on
links, so the renderer swaps such a link for a node of its own); the app
adds the icon and size, making it a chip. Error lines are framed alike, with
a warning icon. PDF pages are fitted to the frame's width by CSS; the
width measured when the PDF loads only sets their resolution.

### Serving and references

`AttachmentHandler` serves audio (MP3, M4A/AAC, Ogg/Opus, WAV, FLAC, WebM)
and video (MP4, WebM, Ogg, QuickTime) inline; media cannot run script, and
ranges work (`http.ServeContent`), so seeking does. On Linux, WebKitGTK plays
through GStreamer: MP3 and H.264 need its plugins (`gstreamer1.0-libav`,
`gstreamer1.0-plugins-good`); a file that cannot play shows a note and stays
openable.

`items.Reference`, used by `life <type> attach`, `--insert`, the app's attach,
paste, drop, the Attachments panel's Insert and dragging a file onto the text,
writes `{{< attachment <id> >}}` for a file a viewer shows, `![…](…)` for
images and `[…](…)` otherwise. In the editor, `{{<` at the start of a line
offers the item's attachments.

## Why

One generic placeholder keeps Go's output and the sanitiser fixed while the
set of viewers grows, and Go still decides what a body means for every
client. Hugo's syntax is familiar, survives every Markdown tool as plain text,
and leaves room for arguments that image syntax has none of. Reading
spreadsheets in Go (`core/`) keeps it offline and the same on every client;
excelize is pure Go. The PDF sandbox costs a little plumbing but means a
malicious PDF in a synced note cannot reach the user's data.

## Audio and video on Linux

WebKitGTK's media player cannot load the app's `wails://` scheme (it fails at
once with a format error), so the players fetch the file and play it from a
`blob:` URL, once they come into view. GStreamer 1.26 (Debian 13) still stalls,
without an error, on MP4 files whose audio and video are interleaved in long
runs; neither a `blob:` nor an `http:` source avoids it, while the same file
rewritten by `ffmpeg -c copy` plays. The app cannot fix the platform's
GStreamer, so a player with no metadata after 10 seconds says the file does
not load here and offers to open it.
