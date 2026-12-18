// Resizable and hideable side columns on the desktop (decision 0060): the
// list on the left of Items, Journal and Contacts, and the details on the
// right of an item and of a task. The rules, apart from the pointer events.

/** A column the user can resize; widths are in CSS pixels. */
export interface ColumnSpec {
  /** which edge the splitter is on: a left column grows to the right */
  side: 'left' | 'right'
  min: number
  max: number
}

export const columns = {
  'items.list': { side: 'left', min: 220, max: 720 },
  'journal.list': { side: 'left', min: 220, max: 720 },
  'contacts.list': { side: 'left', min: 240, max: 720 },
  'feeds.side': { side: 'left', min: 200, max: 480 },
  'feeds.list': { side: 'left', min: 300, max: 760 },
  'bookmarks.side': { side: 'left', min: 220, max: 480 },
  'bookmarks.details': { side: 'right', min: 320, max: 960 },
  'boards.list': { side: 'left', min: 240, max: 640 },
  'calendar.side': { side: 'left', min: 220, max: 520 },
  'board.details': { side: 'right', min: 260, max: 640 },
  'files.tree': { side: 'left', min: 180, max: 600 },
  'files.list': { side: 'left', min: 280, max: 960 },
  'item.details': { side: 'right', min: 220, max: 720 },
  'journal.details': { side: 'right', min: 260, max: 640 },
  'task.details': { side: 'right', min: 300, max: 960 },
} as const satisfies Record<string, ColumnSpec>

export type ColumnKey = keyof typeof columns

/** Which side a column is hidden by: every list column at once, every details column at once. */
export type Panel = 'list' | 'details'

/** A side column never takes more than this share of the window, so the middle keeps its room. */
export const maxShare = 0.5

/** Arrow keys on a splitter move it this far; with Shift, bigStep. */
export const step = 16
export const bigStep = 64

/**
 * clamp keeps a width within the column's limits and at most maxShare of
 * the window (when its width is known); the minimum wins over the share.
 */
export function clamp(key: ColumnKey, width: number, windowWidth = 0): number {
  const c: ColumnSpec = columns[key]
  let max = c.max
  if (windowWidth > 0) max = Math.min(max, Math.floor(windowWidth * maxShare))
  return Math.round(Math.max(c.min, Math.min(max, width)))
}

/**
 * dragWidth is the width after the pointer moved dx pixels from where the
 * drag started with the column at start: a left column follows the
 * pointer, a right column grows as the pointer moves left.
 */
export function dragWidth(key: ColumnKey, start: number, dx: number, windowWidth = 0): number {
  return clamp(key, columns[key].side === 'left' ? start + dx : start - dx, windowWidth)
}

/**
 * keyWidth is the width after an arrow key on the splitter, or null for a
 * key it does not take. Arrows move the splitter, so ← narrows a left
 * column and widens a right one; Home and End go to the limits.
 */
export function keyWidth(key: ColumnKey, width: number, k: string, shift: boolean, windowWidth = 0): number | null {
  const d = shift ? bigStep : step
  const grow = columns[key].side === 'left' ? 1 : -1
  switch (k) {
    case 'ArrowLeft':
      return clamp(key, width - grow * d, windowWidth)
    case 'ArrowRight':
      return clamp(key, width + grow * d, windowWidth)
    case 'Home':
      return clamp(key, columns[key].min, windowWidth)
    case 'End':
      return clamp(key, columns[key].max, windowWidth)
  }
  return null
}

const prefix = 'life.column.'

/** storageKey is where a column's width is kept in localStorage. */
export function storageKey(key: ColumnKey): string {
  return prefix + key
}

/** hiddenKey is where whether a panel is hidden is kept in localStorage. */
export function hiddenKey(p: Panel): string {
  return `life.panel.${p}.hidden`
}

/**
 * parseWidth reads a stored width: a positive number of pixels, else null
 * (the column's width from the stylesheet). It is not clamped here: the
 * window may have been smaller when it was saved.
 */
export function parseWidth(raw: string | null | undefined): number | null {
  if (!raw) return null
  const n = Number(raw)
  return Number.isFinite(n) && n > 0 ? Math.round(n) : null
}

/** readWidths reads every stored width from storage (a missing or bad one is left out). */
export function readWidths(get: (k: string) => string | null): Partial<Record<ColumnKey, number>> {
  const out: Partial<Record<ColumnKey, number>> = {}
  for (const key of Object.keys(columns) as ColumnKey[]) {
    const w = parseWidth(get(storageKey(key)))
    if (w !== null) out[key] = w
  }
  return out
}

/**
 * showList says whether a list column shows: always on the phone (it has
 * its own one-pane layout) and while nothing is open beside it, else
 * unless the user hid the lists. A hidden list with nothing to show beside
 * it would leave an empty window.
 */
export function showList(hidden: boolean, somethingOpen: boolean, mobile: boolean): boolean {
  return mobile || !hidden || !somethingOpen
}
