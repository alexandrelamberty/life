# 0087 — A photo or a recording into the item being edited

2026-12-15 · v0.7.0 (capture and attachments), phase E · Spec section 12 · builds on decisions 0059, 0071, 0083

## Context

The user chose, for v0.7.0, to take photos and record sound straight into
an item, on the phone, the tablet and the desktop. The spike (decision
0083) found that Wails grants WebKitGTK's page the camera and microphone,
that `MediaRecorder` records WebM, Ogg and MP4 there, and that the Android
app granted the page the camera only (the pairing QR scanner, decision
0071).

## Decision

- **In the app, on every platform.** The editor's toolbar has a camera and
  a microphone button beside the sketch pen. Each opens a dialog
  (`CaptureDialog`, requested like the sketch pad) that uses `getUserMedia`:
  one way on the desktop and the phone, with the picture or the recording
  checked before it is inserted. On Android this is the app's own WebView,
  not the system camera app: that would need a capture bridge in Go and
  Java and a round trip through another activity; it can come *later* if
  the WebView's photos are not good enough.
- **Photo:** the back camera when there is one (`facingMode: environment`),
  asked for 2048×1536 (`PHOTO_SIDE`); *Switch* goes to the next camera;
  *Take photo* (or Space) keeps the frame, scaled down to 2048 pixels on its
  longest side, as a JPEG (quality 0.85), with *Taking…* while it is
  encoded; *Retake* or *Insert*. The first build asked for 4096×3072 at
  quality 0.92: on the phone taking and inserting were slow (a full-sensor
  JPEG of several megabytes through the bridge as base64). 2048 pixels still
  reads a page or a whiteboard.
- **Sound:** *Record* / *Stop* (or Space) with the time, and a level meter
  once the engine's Web Audio gives one (WebKitGTK's gave nothing from the
  microphone in the test session: the meter stays hidden, recording works);
  then a player, *Record again* or *Insert*. The container is the first the
  engine records of Ogg/Opus, WebM/Opus, MP4 (`recordingType`): Ogg first
  because `MediaRecorder`'s WebM has no duration, so players showed a wrong
  length (34:27:00 for three seconds); Android's WebView records no Ogg and
  gets WebM, saved as `.weba` so it is sound (`audio/webm`, added to the
  media types) and not a video. An engine may write another container than
  the one asked for: WebKitGTK 2.54 writes MP4 (Opus) when asked for Ogg.
  The recording is named and typed by its first bytes (`recordedType`:
  `OggS` → `.ogg`, EBML → `.weba`, `ftyp` → `.m4a`).
- **Inserting** attaches the file (`ItemService.AttachData`, as a pasted
  file; its base64 is made by the engine's `FileReader`, `fileBase64`, which
  pasted and dropped files use too) and inserts its reference at the cursor: an image for a photo, an
  `attachment` shortcode (the audio player) for a recording. Names say when:
  `photo-2026-12-15-221032.jpg`, `recording-2026-12-15-221032.m4a`.
- **Not losing a take:** Escape or the backdrop with a photo or recording
  not inserted warns first; once more discards it. During a recording it
  stops the recording. *Cancel* closes at once.
- **Errors** say what to do (`mediaError`): not allowed (the system's
  settings), no camera or microphone (attach a file instead), in use.
- **Linux desktop camera: PipeWire.** WebKitGTK 6 runs the page in a
  bubblewrap sandbox and finds cameras through PipeWire's GStreamer device
  provider (≥ 0.3.64, the camera portal); its plain V4L2 fallback found 0
  devices in the sandbox although `/dev/video0` was there (no `/run/udev`).
  Without PipeWire the photo dialog says no camera was found and names the
  packages (Debian 13: `pipewire wireplumber gstreamer1.0-pipewire`). The
  sandbox is not turned off for it. The microphone works through PulseAudio.
- **Android:** the manifest asks `RECORD_AUDIO`, and `onPermissionRequest`
  grants the page video and audio each once the app has `CAMERA` or
  `RECORD_AUDIO` (asked the first time); any other resource is denied.
  The WebView also needs `MODIFY_AUDIO_SETTINGS` (a normal permission,
  granted at install): without it Chromium logs "Requires
  MODIFY_AUDIO_SETTINGS and RECORD_AUDIO. No audio device will be available
  for recording" and the dialog said the microphone could not start
  (0.7.0-edge.184 on the phone).

## Consequences

- Checked on the desktop (Xvfb, a private PulseAudio with a sine source):
  a recording with the tone in it (ffprobe), inserted at the cursor and
  played by the text's audio viewer. It was first saved as `.ogg` but held
  MP4 (WebKitGTK's container), now `.m4a`. In that session the first three
  seconds or so of a take were missing (a nine-second take kept 6.2 s): the
  fake source or WebKitGTK's recorder starting late, to be checked with a
  real microphone. With no camera (no PipeWire), the photo dialog says so.
- On the phone (0.7.0-edge.183) photos worked but taking and inserting were
  slow; the smaller photo and `fileBase64` are the answer, checked again on
  the devices.
- A long recording is one file in memory until it is inserted; the
  attachment limit (50 MB) holds about three hours of Opus.
- Dialog panels take a `width` (MoveToFolder's folder list had overflowed
  the 26rem panel).
