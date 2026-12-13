// The sketch pad's request (decision 0059): who opened it, with which
// sketch, and what saving does. App.svelte shows the pad while one is set.
import type { Sketch } from './sketch'

export interface SketchRequest {
  /** the sketch to edit; none for a new one */
  sketch?: Sketch
  /** stores the drawing; the pad closes when it resolves, and stays open with the error when it throws */
  save(svg: string): Promise<unknown>
}

export const sketchpad = $state<{ request: SketchRequest | null }>({ request: null })

export function openSketch(r: SketchRequest) {
  sketchpad.request = r
}

/** utf8Base64 encodes text for ItemService.AttachData and ReplaceAttachment. */
export function utf8Base64(s: string): string {
  const bytes = new TextEncoder().encode(s)
  let out = ''
  for (let i = 0; i < bytes.length; i += 0x8000) out += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  return btoa(out)
}
