// Which layout the app uses: the phone's (tabs, sheets, the plain editor)
// or the desktop's. The services say what the device is (Settings.platform,
// decision 0034); until they answer, an Android web view counts as a phone,
// so the first screen does not flash the desktop layout.

import type { Insets, Platform } from './api'

/** guessMobile: the web view runs on Android. */
export function guessMobile(userAgent: string): boolean {
  return /\bAndroid\b/i.test(userAgent)
}

/** isMobile: the phone layout, from the platform once known. */
export function isMobile(p: Platform | null | undefined, userAgent: string): boolean {
  return p ? p.mobile : guessMobile(userAgent)
}

/**
 * safeAreaVars are CSS variables for the room the system bars take
 * (--safe-top…), from insets in device pixels.
 */
export function safeAreaVars(i: Insets | null | undefined, ratio: number): Record<string, string> {
  const r = ratio > 0 ? ratio : 1
  const px = (n: number | undefined) => `${Math.max(0, Math.round((n ?? 0) / r))}px`
  return { '--safe-top': px(i?.top), '--safe-bottom': px(i?.bottom), '--safe-left': px(i?.left), '--safe-right': px(i?.right) }
}

/**
 * keyboardHeight is how much of the page the phone's keyboard covers at the
 * bottom, in CSS pixels, from the "common:keyboard" event ({visible, height}
 * in device pixels); 0 when it is hidden. shrunk is how much shorter than
 * the screen the page already is: where the system still resizes the page
 * for the keyboard, that part is not covered.
 */
export function keyboardHeight(k: { visible?: boolean; height?: number } | null | undefined, ratio: number, shrunk = 0): number {
  if (!k?.visible || !k.height || k.height <= 0) return 0
  return Math.max(0, Math.round(k.height / (ratio > 0 ? ratio : 1) - Math.max(0, shrunk)))
}
