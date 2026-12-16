// Where a popover goes (decision 0098): next to the element that opened it,
// on the side asked for when it fits there, on the other side when it does
// not, and always inside the window. Pure, so it is tested without a page.

export type Side = 'bottom' | 'top' | 'right' | 'left'
export type Align = 'start' | 'center' | 'end'

export interface Rect {
  left: number
  top: number
  width: number
  height: number
}

export interface Size {
  width: number
  height: number
}

export interface Placement {
  left: number
  top: number
  side: Side
}

const opposite: Record<Side, Side> = { bottom: 'top', top: 'bottom', right: 'left', left: 'right' }

/** placePopover puts a popover of size pop next to anchor in a window of
 * size view, gap pixels away from the anchor and at least margin pixels
 * from the window's edges. */
export function placePopover(
  anchor: Rect,
  pop: Size,
  view: Size,
  side: Side = 'bottom',
  align: Align = 'start',
  gap = 6,
  margin = 8,
): Placement {
  const room: Record<Side, number> = {
    bottom: view.height - (anchor.top + anchor.height) - gap - margin,
    top: anchor.top - gap - margin,
    right: view.width - (anchor.left + anchor.width) - gap - margin,
    left: anchor.left - gap - margin,
  }
  const needed = (s: Side) => (s === 'top' || s === 'bottom' ? pop.height : pop.width)
  // The side asked for when it fits; else the other side when it fits;
  // else whichever has more room.
  let s = side
  if (room[s] < needed(s)) {
    const o = opposite[s]
    s = room[o] >= needed(o) || room[o] > room[s] ? o : s
  }

  let left: number
  let top: number
  if (s === 'top' || s === 'bottom') {
    top = s === 'bottom' ? anchor.top + anchor.height + gap : anchor.top - gap - pop.height
    left = alignOn(anchor.left, anchor.width, pop.width, align)
  } else {
    left = s === 'right' ? anchor.left + anchor.width + gap : anchor.left - gap - pop.width
    top = alignOn(anchor.top, anchor.height, pop.height, align)
  }
  return { left: clamp(left, margin, view.width - pop.width - margin), top: clamp(top, margin, view.height - pop.height - margin), side: s }
}

function alignOn(start: number, length: number, size: number, align: Align): number {
  if (align === 'center') return start + (length - size) / 2
  if (align === 'end') return start + length - size
  return start
}

/** clamp keeps v between lo and hi; when the popover is larger than the
 * window (hi < lo), it starts at lo. */
function clamp(v: number, lo: number, hi: number): number {
  return Math.max(lo, Math.min(v, Math.max(lo, hi)))
}

/** nextIndex moves through n tabs or options by key, wrapping around, as
 * the WAI-ARIA tabs and radio group patterns do: arrows, Home and End.
 * It returns -1 for any other key. */
export function nextIndex(key: string, i: number, n: number, vertical = false): number {
  if (n <= 0) return -1
  const back = vertical ? 'ArrowUp' : 'ArrowLeft'
  const fwd = vertical ? 'ArrowDown' : 'ArrowRight'
  if (key === fwd) return (i + 1) % n
  if (key === back) return (i - 1 + n) % n
  if (key === 'Home') return 0
  if (key === 'End') return n - 1
  return -1
}
