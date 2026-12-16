// Taking a photo or recording sound into the item being edited (decision
// 0087): the parts the capture dialog decides with, pure and tested here.

export type CaptureKind = 'photo' | 'audio'

/** A recording's container: the MIME type MediaRecorder is asked for, and the file's extension. */
export interface RecordingType {
  mime: string
  ext: string
}

// Ogg/Opus first: MediaRecorder's WebM has no duration, so players show a
// wrong length until played through; Ogg's is read from the file. An engine
// may still write another container (WebKitGTK: MP4), which recordedType
// finds in the bytes. Then WebM/Opus (Chromium's WebView records no Ogg; decision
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

/**
 * recordedType is the container a recording really is, from its first
 * bytes: engines may write another than the one asked for (WebKitGTK writes
 * MP4 when asked for Ogg), and the file is named and typed by what it holds.
 * fallback is kept for bytes it does not know.
 */
export function recordedType(head: Uint8Array, fallback: RecordingType): RecordingType {
  const at = (i: number, ...b: number[]) => b.every((v, j) => head[i + j] === v)
  if (at(0, 0x4f, 0x67, 0x67, 0x53)) return { mime: 'audio/ogg', ext: 'ogg' } // OggS
  if (at(0, 0x1a, 0x45, 0xdf, 0xa3)) return { mime: 'audio/webm', ext: 'weba' } // EBML
  if (at(4, 0x66, 0x74, 0x79, 0x70)) return { mime: 'audio/mp4', ext: 'm4a' } // ftyp
  return { mime: fallback.mime.split(';')[0], ext: fallback.ext }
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

/**
 * PHOTO_SIDE is a photo's longest side in pixels: enough to read a page or a
 * whiteboard, and small enough (well under a megabyte) to take and insert at
 * once on a phone; a full-sensor picture took seconds through the bridge.
 */
export const PHOTO_SIDE = 2048

/** PHOTO_QUALITY is the photo's JPEG quality. */
export const PHOTO_QUALITY = 0.85

/** fitWithin scales width×height down so the longest side is at most max, keeping the ratio; never up. */
export function fitWithin(width: number, height: number, max: number): { width: number; height: number } {
  const s = Math.min(1, max / Math.max(width, height, 1))
  return { width: Math.max(1, Math.round(width * s)), height: Math.max(1, Math.round(height * s)) }
}

/** linuxDesktop: the web view runs on Linux, not Android (WebKitGTK). */
export function linuxDesktop(userAgent: string): boolean {
  return /\bLinux\b/.test(userAgent) && !/\bAndroid\b/i.test(userAgent)
}

/**
 * mediaError says why the camera or microphone could not be used, from
 * getUserMedia's error. On a Linux desktop a missing camera is most often
 * a missing PipeWire: WebKitGTK reaches cameras through it (decision 0087).
 */
export function mediaError(kind: CaptureKind, e: unknown, linux = false): string {
  const device = kind === 'photo' ? 'camera' : 'microphone'
  const name = e && typeof e === 'object' && 'name' in e ? String((e as { name: unknown }).name) : ''
  switch (name) {
    case 'NotAllowedError':
    case 'SecurityError':
      return `Life may not use the ${device}: allow it in the system's settings, or attach a file instead.`
    case 'NotFoundError':
    case 'OverconstrainedError':
      if (linux && kind === 'photo')
        return 'No camera found: the app reaches cameras through PipeWire (packages pipewire, wireplumber and gstreamer1.0-pipewire). Attach a file instead.'
      return `No ${device} found: attach a file instead.`
    case 'NotReadableError':
    case 'AbortError':
      return `The ${device} is in use by another program, or could not start.`
    default:
      return `Cannot use the ${device}: ${e instanceof Error ? e.message : String(e)}`
  }
}
