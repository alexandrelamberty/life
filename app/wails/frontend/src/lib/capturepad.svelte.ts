// The capture dialog's request (decision 0087): a photo or a recording, and
// what saving it does. App.svelte shows the dialog while one is set, as the
// sketch pad (sketchpad.svelte.ts).
import type { CaptureKind } from './capture'

export interface CaptureRequest {
  kind: CaptureKind
  /** stores the file; the dialog closes when it resolves, and stays open with the error when it throws */
  save(file: File): Promise<unknown>
}

export const capturepad = $state<{ request: CaptureRequest | null }>({ request: null })

export function openCapture(r: CaptureRequest) {
  capturepad.request = r
}
