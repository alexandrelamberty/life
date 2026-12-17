// What the whiteboard screen reads from a board's scene (decision 0108),
// kept apart from Excalidraw so it can be tested: the words written on it
// (stored beside the picture for search), the order Present shows its
// frames in, the dotted grid under the canvas and export file names.

/** The parts of an Excalidraw element these rules read. */
export interface SceneElement {
  id: string
  type: string
  x: number
  y: number
  width: number
  height: number
  isDeleted?: boolean
  text?: string
  originalText?: string
  name?: string | null
}

/**
 * boardText is the words on a board, one line each, in reading order (top
 * to bottom, then left to right): its texts (labels of shapes and arrows
 * are text elements too) and the names of its frames. Repeated lines and
 * runs of spaces go, so the text stays small.
 */
export function boardText(elements: readonly SceneElement[]): string {
  const live = elements.filter((e) => !e.isDeleted && (e.type === 'text' || ((e.type === 'frame' || e.type === 'magicframe') && e.name)))
  live.sort((a, b) => a.y - b.y || a.x - b.x)
  const seen = new Set<string>()
  const out: string[] = []
  for (const e of live) {
    const raw = e.type === 'text' ? (e.originalText ?? e.text ?? '') : (e.name ?? '')
    for (const line of raw.split('\n')) {
      const s = line.replace(/\s+/g, ' ').trim()
      if (s && !seen.has(s)) {
        seen.add(s)
        out.push(s)
      }
    }
  }
  return out.join('\n')
}

/**
 * frameOrder is the order Present shows a board's frames in: in rows from
 * the top, each row from the left. A frame starts a new row when its top
 * is below the middle of the row's first frame.
 */
export function frameOrder<T extends SceneElement>(elements: readonly T[]): T[] {
  const frames = elements.filter((e) => !e.isDeleted && (e.type === 'frame' || e.type === 'magicframe'))
  frames.sort((a, b) => a.y - b.y || a.x - b.x)
  const rows: T[][] = []
  for (const f of frames) {
    const row = rows[rows.length - 1]
    if (row && f.y < row[0].y + row[0].height / 2) row.push(f)
    else rows.push([f])
  }
  return rows.flatMap((r) => r.sort((a, b) => a.x - b.x))
}

/** The grid's step in scene units: a dot every GRID units. */
export const GRID = 24

/**
 * gridStyle places the dotted grid drawn under the canvas so it moves and
 * scales with the board: Excalidraw shows scene point p at (p + scroll) ×
 * zoom. Far out, the dots would crowd, so their step doubles until it is
 * at least 12 pixels.
 */
export function gridStyle(scrollX: number, scrollY: number, zoom: number): { size: number; x: number; y: number } {
  let size = GRID * zoom
  while (size < 12) size *= 2
  const mod = (v: number) => ((v % size) + size) % size
  return { size, x: mod(scrollX * zoom), y: mod(scrollY * zoom) }
}

/** exportName is the file name an export is offered under: the board's title, made safe, and ext. */
export function exportName(title: string, ext: string, part = ''): string {
  const base =
    title
      .replace(/[\\/:*?"<>|\u0000-\u001f]+/g, ' ')
      .replace(/\s+/g, ' ')
      .trim()
      .slice(0, 80)
      .replace(/^\.+/, '') || 'whiteboard'
  return `${base}${part ? ` - ${part}` : ''}.${ext}`
}
