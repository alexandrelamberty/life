// Audio and video in shortcode viewers (decision 0037). On Linux the app's
// page is served from wails://, and WebKitGTK's media player cannot load
// that scheme (it fails at once with a format error), while fetch() can. So
// a player gets the file as a blob: URL, fetched when it first comes into
// view, so a long note does not load every video at once.
//
// GStreamer can also stall on a file without an error: GStreamer 1.26
// (Debian 13) never gets an MP4 whose audio and video are interleaved in
// long runs (some cameras and phones write them so) ready to play. A player
// that has no metadata after stallAfter says so instead of staying blank.

/** stallAfter is how long a player waits for the file's metadata, in ms. */
export const stallAfter = 10_000

/** stalled is the note a player shows when it got no metadata in time. */
export const stalled = 'this file does not load here: open it'

/** blobURL fetches src and returns an object URL for it (revoke it when done). */
export async function blobURL(src: string): Promise<string> {
  const res = await fetch(src)
  if (!res.ok) throw new Error((await res.text()) || res.statusText)
  return URL.createObjectURL(await res.blob())
}

/** whenVisible runs fn once el is in view; the returned function stops watching. */
export function whenVisible(el: Element, fn: () => void): () => void {
  if (typeof IntersectionObserver === 'undefined') {
    fn()
    return () => {}
  }
  const io = new IntersectionObserver((entries) => {
    if (entries.some((e) => e.isIntersecting)) {
      io.disconnect()
      fn()
    }
  })
  io.observe(el)
  return () => io.disconnect()
}

/** duration writes a length in seconds as 0:42, 3:05 or 1:02:03; '' when unknown. */
export function duration(s: number): string {
  if (!Number.isFinite(s) || s < 0) return ''
  const t = Math.round(s)
  const h = Math.floor(t / 3600)
  const m = Math.floor((t % 3600) / 60)
  const sec = String(t % 60).padStart(2, '0')
  return h ? `${h}:${String(m).padStart(2, '0')}:${sec}` : `${m}:${sec}`
}

/** mediaProblem says why a player failed, from its MediaError code. */
export function mediaProblem(code: number | undefined): string {
  switch (code) {
    case 2:
      return 'the file could not be loaded'
    case 3:
      return 'this file cannot be decoded here: open it'
    case 4:
      return 'this format cannot be played here: open it'
    default:
      return 'cannot play this file here: open it'
  }
}
