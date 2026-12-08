# 0038 — 3D models: the `model` shortcode viewer for STL files

2026-12-08 · UI work on the desktop app, after decision 0037 · Spec sections 12, 13

## Context

Decision 0037 made attachments viewable in a note through shortcodes and left
room for new kinds of media. STL files (3D printing models) were links: to see
one you opened it in another program.

## Decision

A seventh viewer kind, `model`, shows an STL file in 3D. `stl` is another name
for it, and `{{< attachment <id> >}}` picks it for an STL file:

```
{{< model <id> >}}
{{< stl <id> view=top color=#e0a040 wireframe height=24rem caption="Bracket v2" >}}
```

| Argument | Effect |
| --- | --- |
| `view` | the starting camera: `iso` (default), `front`, `top` or `side`; STL files are Z-up |
| `color` | `#rgb` or `#rrggbb` only, so an argument cannot write CSS |
| `wireframe` | draws the triangle edges over the model |
| `height` | the viewer's height (default 20rem) |
| `caption` | text before the file name |

- Files ending in `.stl` are attached as `model/stl`. `render.KindOfFile`
  also knows an STL by its extension when it was stored with a generic type
  (`application/octet-stream`, or `text/plain` for an ASCII STL), so files
  attached before this change get the viewer without being migrated.
- The viewer draws with three.js (MIT): its STL loader (binary and ASCII)
  and orbit controls. three.js is loaded only when a note shows a model,
  as a chunk of its own (about 140 KB gzipped).
- Drag turns the model, right-drag or two fingers pan, a pinch zooms. The
  wheel zooms only after the model was clicked, until the pointer leaves it,
  so scrolling a note over a model still scrolls the note. A button puts the
  camera back.
- The model loads when it first comes into view and is drawn only when
  something changes (a drag, a zoom, a resize), so an idle model costs no
  CPU. Leaving the note frees its WebGL context (a page has about 16).
- Normals are computed from the triangles, since many files store zeros.
- The caption line adds the bounding box in millimetres (STL has no unit;
  slicers read millimetres) and the number of triangles.
- A file that is not an STL or holds no triangles, and a web view without
  WebGL, show a note under the viewer; the file's name still opens it.

## Why

three.js is the common, maintained way to draw WebGL and brings tested STL
parsing and mouse and touch controls; a hand-written viewer would need the
same camera, lighting and gesture code. An STL file is geometry only: it
cannot carry script, so the viewer needs no sandbox (unlike PDF, decision
0037). A generic name, `model`, leaves room for OBJ, 3MF or glTF later
without another shortcode.

## Later

A thumbnail in the Attachments panel; OBJ, 3MF and glTF files; measuring.
