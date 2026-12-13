// Sketches (decision 0059): drawings made with a pen, a finger or a mouse,
// kept as one SVG attachment. The SVG draws the strokes, so the note, the
// CLI's exports and the website show it as an image; its <metadata
// id="life-sketch"> holds the strokes themselves as JSON, so the sketch can
// be opened again and edited stroke by stroke. Strokes are outlines from
// perfect-freehand: pressure makes a pen line thinner or thicker.

import { getStroke } from 'perfect-freehand'

export type Tool = 'pen' | 'marker'

/** A point: x, y in the sketch's units, and the pen's pressure (0–1). */
export type Point = [number, number, number]

export interface Stroke {
  tool: Tool
  color: string
  /** the width in the sketch's units */
  size: number
  /** points carry real pressure (a pen); else it is simulated from speed */
  pressure: boolean
  points: Point[]
}

export interface Sketch {
  version: 1
  width: number
  height: number
  background: string
  strokes: Stroke[]
}

export const colors = ['#1f1f1d', '#22639b', '#c0392b', '#2f6f5e', '#d4a72c', '#8250df', '#ffffff']
export const sizes = [2, 4, 8, 16]
export const paper = '#ffffff'
/** a marker is this many times as wide as a pen, and this opaque */
export const marker = { scale: 3, opacity: 0.35 }

const color = /^#[0-9a-fA-F]{6}$/

export function newSketch(width: number, height: number): Sketch {
  return { version: 1, width: Math.round(width), height: Math.round(height), background: paper, strokes: [] }
}

/** round keeps a coordinate to 1 decimal and pressure to 2: smaller files, no visible change. */
export function round(p: Point): Point {
  return [Math.round(p[0] * 10) / 10, Math.round(p[1] * 10) / 10, Math.round(p[2] * 100) / 100]
}

/** outline is the polygon a stroke fills. */
export function outline(s: Stroke): number[][] {
  const width = s.tool === 'marker' ? s.size * marker.scale : s.size
  return getStroke(s.points, {
    size: width,
    thinning: s.tool === 'marker' ? 0 : 0.6,
    smoothing: 0.5,
    streamline: 0.5,
    simulatePressure: !s.pressure && s.tool !== 'marker',
    last: true,
  })
}

/** pathData is an outline as SVG path data: quadratic curves through the midpoints. */
export function pathData(points: number[][]): string {
  const n = points.length
  if (n === 0) return ''
  const f = (v: number) => (Math.round(v * 100) / 100).toString()
  if (n < 3) {
    // a dot: a small circle around the first point
    const [x, y] = points[0]
    return `M${f(x - 1)},${f(y)}a1,1 0 1,0 2,0a1,1 0 1,0 -2,0Z`
  }
  let d = `M${f(points[0][0])},${f(points[0][1])}Q`
  for (let i = 0; i < n; i++) {
    const [x0, y0] = points[i]
    const [x1, y1] = points[(i + 1) % n]
    d += `${f(x0)},${f(y0)} ${f((x0 + x1) / 2)},${f((y0 + y1) / 2)} `
  }
  return d.trimEnd() + 'Z'
}

/** toSVG writes a sketch as an SVG image holding its strokes. */
export function toSVG(sk: Sketch): string {
  const paths = sk.strokes
    .map((s) => {
      const opacity = s.tool === 'marker' ? ` fill-opacity="${marker.opacity}"` : ''
      return `<path d="${pathData(outline(s))}" fill="${s.color}"${opacity}/>`
    })
    .join('\n')
  // The JSON holds numbers, the two tool names and #rrggbb colours: never "]]>".
  const data = JSON.stringify({ ...sk, strokes: sk.strokes.map((s) => ({ ...s, points: s.points.map(round) })) })
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${sk.width} ${sk.height}" width="${sk.width}" height="${sk.height}">\n` +
    `<metadata id="life-sketch"><![CDATA[${data}]]></metadata>\n` +
    `<rect width="100%" height="100%" fill="${sk.background}"/>\n` +
    paths +
    (paths ? '\n' : '') +
    `</svg>\n`
  )
}

/** fromSVG reads the strokes back from an SVG toSVG wrote; null for any other SVG. */
export function fromSVG(svg: string): Sketch | null {
  const m = /<metadata id="life-sketch"><!\[CDATA\[([\s\S]*?)\]\]><\/metadata>/.exec(svg)
  if (!m) return null
  try {
    return valid(JSON.parse(m[1]))
  } catch {
    return null
  }
}

/** valid checks what a file holds, as it may come from anywhere. */
function valid(v: unknown): Sketch | null {
  const o = v as Sketch
  if (!o || o.version !== 1 || !(o.width > 0 && o.width <= 10000) || !(o.height > 0 && o.height <= 10000)) return null
  if (!color.test(o.background) || !Array.isArray(o.strokes)) return null
  for (const s of o.strokes) {
    if ((s.tool !== 'pen' && s.tool !== 'marker') || !color.test(s.color) || !(s.size > 0 && s.size <= 200)) return null
    if (typeof s.pressure !== 'boolean' || !Array.isArray(s.points)) return null
    for (const p of s.points) {
      if (!Array.isArray(p) || p.length !== 3 || !p.every((n) => typeof n === 'number' && Number.isFinite(n))) return null
    }
  }
  return { version: 1, width: o.width, height: o.height, background: o.background, strokes: o.strokes }
}

/** hit says whether a stroke passes within r of (x, y): what the eraser removes. */
export function hit(s: Stroke, x: number, y: number, r: number): boolean {
  const reach = r + (s.tool === 'marker' ? s.size * marker.scale : s.size) / 2
  const pts = s.points
  if (pts.length === 1) return Math.hypot(pts[0][0] - x, pts[0][1] - y) <= reach
  for (let i = 1; i < pts.length; i++) {
    if (segmentDistance(x, y, pts[i - 1], pts[i]) <= reach) return true
  }
  return false
}

function segmentDistance(x: number, y: number, a: Point, b: Point): number {
  const dx = b[0] - a[0]
  const dy = b[1] - a[1]
  const len = dx * dx + dy * dy
  const t = len === 0 ? 0 : Math.max(0, Math.min(1, ((x - a[0]) * dx + (y - a[1]) * dy) / len))
  return Math.hypot(a[0] + t * dx - x, a[1] + t * dy - y)
}

/** sketchName is a new sketch's file name: sketch-2026-12-13-1430.svg. */
export function sketchName(d = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `sketch-${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}.svg`
}

/** History keeps the strokes before each change, for undo and redo. */
export class History {
  private past: Stroke[][] = []
  private future: Stroke[][] = []
  constructor(public strokes: Stroke[] = []) {}
  /** set makes strokes the current ones, after a change the user made */
  set(strokes: Stroke[]) {
    this.past.push(this.strokes)
    if (this.past.length > 200) this.past.shift()
    this.future = []
    this.strokes = strokes
  }
  undo(): boolean {
    const prev = this.past.pop()
    if (!prev) return false
    this.future.push(this.strokes)
    this.strokes = prev
    return true
  }
  redo(): boolean {
    const next = this.future.pop()
    if (!next) return false
    this.past.push(this.strokes)
    this.strokes = next
    return true
  }
  get canUndo() {
    return this.past.length > 0
  }
  get canRedo() {
    return this.future.length > 0
  }
}
