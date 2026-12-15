// Taking a photo or recording sound into the item being edited (decision
// 0087): the parts the capture dialog decides with, pure and tested here.

export type CaptureKind = 'photo' | 'audio'

/** A recording's container: the MIME type MediaRecorder is asked for, and the file's extension. */
export interface RecordingType {
  mime: string
  ext: string
}

// Ogg/Opus first: MediaRecorder's WebM has no duration, so players show a
// wrong length until played through (seen in WebKitGTK); Ogg's is read from
// the file. Then WebM/Opus (Chromium's WebView records no Ogg; decision
// 0083), saved as .weba so it is sound, not video; then MP4 (AAC), which
// some engines record only.
const recordingTypes: RecordingType[] = [
  { mime: 'audio/ogg;codecs=opus', ext: 'ogg' },
  { mime: 'audio/webm;codecs=opus', ext: 'weba' },
  { mime: 'audio/mp4', ext: 'm4a' },
  { mime: 'audio/webm', ext: 'weba' },
]

/** recordingType is the first container the engine records, or null when it records none. */
export function recordingType(supported: (mime: string) => boolean): RecordingType | null {
  return recordingTypes.find((t) => supported(t.mime)) ?? null
}

/** captureName names a photo or recording by when it was taken: photo-2026-12-15-2210.jpg. */
export function captureName(kind: CaptureKind, ext: string, d = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0')
  const stamp = `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}${p(d.getSeconds())}`
  return `${kind === 'photo' ? 'photo' : 'recording'}-${stamp}.${ext}`
}

/** clock is a length of time as the recorder shows it: 0:07, 1:05, 1:02:03. */
export function clock(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const ss = String(s % 60).padStart(2, '0')
  return h ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`
}

/** mediaError says why the camera or microphone could not be used, from getUserMedia's error. */
export function mediaError(kind: CaptureKind, e: unknown): string {
  const device = kind === 'photo' ? 'camera' : 'microphone'
  const name = e && typeof e === 'object' && 'name' in e ? String((e as { name: unknown }).name) : ''
  switch (name) {
    case 'NotAllowedError':
    case 'SecurityError':
      return `Life may not use the ${device}: allow it in the system's settings, or attach a file instead.`
    case 'NotFoundError':
    case 'OverconstrainedError':
      return `No ${device} found: attach a file instead.`
    case 'NotReadableError':
    case 'AbortError':
      return `The ${device} is in use by another program, or could not start.`
    default:
      return `Cannot use the ${device}: ${e instanceof Error ? e.message : String(e)}`
  }
}
