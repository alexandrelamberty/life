# 0083 — Spike: Excalidraw and media capture in the apps

2026-12-15 · v0.7.0 (capture and attachments), phase A · Spec section 12

## Context

v0.7.0 embeds Excalidraw (MIT) for the drawing view and a new Whiteboards
section, and records photos and audio into items (user's choices,
2026-12-15). Before building on them: does Excalidraw run offline in the
desktop's WebKitGTK and Android's WebView, can a drawing be one SVG that
opens again, can files sit on the canvas as cards we control, and does
WebKitGTK give the page the camera and microphone?

## What was tried

A throwaway page in the desktop app (production build, Xvfb, WebKitGTK 6
on Debian 13): `@excalidraw/excalidraw` 0.18.1 with React 19, mounted from
a Svelte component with `createRoot`; `window.EXCALIDRAW_ASSET_PATH = "/"`
and the package's `dist/prod/fonts` copied into the app's `public/`.

## Results

- **Excalidraw runs offline.** Every tool draws (rectangle, text in
  Excalifont, freehand); the fonts come from the app, nothing from a CDN.
- **One SVG keeps the scene.** `exportToSvg` with `exportEmbedScene`
  wrote 7.9 KB for three elements, and `loadFromBlob` read the three
  elements back: a drawing stays one SVG attachment that opens again, as
  sketches are today (decision 0059).
- **File cards: image elements, not embeddables.** An `embeddable` with a
  custom link and `renderEmbeddable` was stored but never drawn. An
  `image` element whose file is an SVG card we draw (name, size) draws,
  exports, and carries a `link`; clicking it calls `onLinkOpen`, where the
  app opens its own preview. Preview mode swaps the card's image for the
  file's (images) or the viewer's rendering. Emoji do not draw inside an
  SVG image: the card draws its icon as paths.
- **Size.** The frontend grows by about 1.8 MB of script (lazy-loaded with
  the drawing view) and the fonts: 1 MB without Xiaolai, the 13 MB
  Chinese/Japanese/Korean font, which is left out (such text uses a
  system font).
- **Camera and microphone on the desktop.** Wails v3 answers WebKitGTK's
  permission requests and allows camera and microphone by default:
  `getUserMedia({audio})` gave a track; `{video}` failed with
  `OverconstrainedError` (no camera in the test session), not a refusal.
  `MediaRecorder` records `audio/webm;codecs=opus`, `audio/ogg;codecs=opus`
  and `audio/mp4`; not WAV.
- **Android.** The tablet's WebView is Chrome 159, which runs Excalidraw
  and records `audio/webm`. The app grants the page the camera only
  (decision 0071): audio needs `RECORD_AUDIO` and the grant extended to
  the microphone (phase E), checked on the devices.

## Decision

Go ahead with phases B–G as planned, with file cards as image elements
with links, recordings saved as WebM/Opus (OGG where WebM is missing), and
Xiaolai left out of the bundled fonts.
