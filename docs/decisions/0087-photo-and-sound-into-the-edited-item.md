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
  asked for up to 4096×3072; *Switch* goes to the next camera; *Take photo*
  (or Space) keeps the frame as a JPEG (quality 0.92); *Retake* or *Insert*.
- **Sound:** *Record* / *Stop* (or Space) with the time, and a level meter
  once the engine's Web Audio gives one (WebKitGTK's gave nothing from the
  microphone in the test session: the meter stays hidden, recording works);
  then a player, *Record again* or *Insert*. The container is the first the
  engine records of Ogg/Opus, WebM/Opus, MP4 (`recordingType`): Ogg first
  because `MediaRecorder`'s WebM has no duration, so players showed a wrong
  length (34:27:00 for three seconds); Android's WebView records no Ogg and
  gets WebM, saved as `.weba` so it is sound (`audio/webm`, added to the
  media types) and not a video.
- **Inserting** attaches the file (`ItemService.AttachData`, as a pasted
  file) and inserts its reference at the cursor: an image for a photo, an
  `attachment` shortcode (the audio player) for a recording. Names say when:
  `photo-2026-12-15-221032.jpg`, `recording-2026-12-15-221032.ogg`.
- **Not losing a take:** Escape or the backdrop with a photo or recording
  not inserted warns first; once more discards it. During a recording it
  stops the recording. *Cancel* closes at once.
- **Errors** say what to do (`mediaError`): not allowed (the system's
  settings), no camera or microphone (attach a file instead), in use.
- **Android:** the manifest asks `RECORD_AUDIO`, and `onPermissionRequest`
  grants the page video and audio each once the app has `CAMERA` or
  `RECORD_AUDIO` (asked the first time); any other resource is denied.

## Consequences

- Checked on the desktop (Xvfb, a private PulseAudio with a sine source):
  three seconds recorded as Ogg/Opus with the tone in it (ffprobe), inserted
  at the cursor and played by the text's audio viewer; with no camera, the
  photo dialog says "No camera found". The photo itself, and the phone and
  tablet (the new permission, WebM recordings), are checked on the devices.
- A long recording is one file in memory until it is inserted; the
  attachment limit (50 MB) holds about three hours of Opus.
- Dialog panels take a `width` (MoveToFolder's folder list had overflowed
  the 26rem panel).
