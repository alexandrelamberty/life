// The drawing pad's request (decisions 0059, 0088): who opened it, with
// which drawing, and what saving does. App.svelte shows the pad while one is set.

export interface SketchRequest {
  /** the drawing to edit, as its SVG (a drawing or an old sketch); none for a new one */
  svg?: string
  /** a whiteboard (decision 0089): the note whose files the pad places, as cards or previews */
  board?: { id: string }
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
