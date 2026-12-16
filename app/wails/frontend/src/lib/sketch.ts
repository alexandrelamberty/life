// Drawings (decisions 0059, 0088): one SVG attachment that shows as an
// image in the note, the CLI's exports and the website, and opens again in
// the drawing pad. Since v0.7.0 the pad is Excalidraw: its SVG carries the
// scene (exportEmbedScene). Sketches made before (decision 0059) carry their
// strokes as JSON in <metadata id="life-sketch">; fromSVG reads them and
// sketchElements turns them into Excalidraw freehand lines when one is
// opened, so it is saved as a drawing from then on.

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

/** An old sketch (decision 0059). */
export interface Sketch {
  version: 1
  width: number
  height: number
  background: string
  strokes: Stroke[]
}

/** a marker was this many times as wide as a pen, and this opaque */
export const marker = { scale: 3, opacity: 0.35 }

const color = /^#[0-9a-fA-F]{6}$/

/** isDrawingSVG: the SVG carries an Excalidraw scene, so the pad opens it again. */
export function isDrawingSVG(svg: string): boolean {
  return svg.includes('payload-type:application/vnd.excalidraw+json')
}

/** editable: the pad can open this SVG, a drawing or an old sketch. */
export function editable(svg: string): boolean {
  return isDrawingSVG(svg) || fromSVG(svg) !== null
}

/** fromSVG reads the strokes back from an old sketch; null for any other SVG. */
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

/**
 * Excalidraw draws a freehand line perfect-freehand's size wide at
 * strokeWidth × 4.25, as the old pad drew a stroke `size` wide.
 */
const freehandScale = 4.25

/** A freehand element as Excalidraw stores it; restoreElements fills in the rest. */
export interface FreeDraw {
  type: 'freedraw'
  id: string
  x: number
  y: number
  width: number
  height: number
  points: [number, number][]
  pressures: number[]
  simulatePressure: boolean
  strokeColor: string
  backgroundColor: 'transparent'
  fillStyle: 'solid'
  strokeWidth: number
  strokeStyle: 'solid'
  roughness: 0
  opacity: number
  angle: 0
  seed: number
  version: 1
  versionNonce: number
  isDeleted: false
  groupIds: string[]
  frameId: null
  roundness: null
  boundElements: null
  link: null
  locked: false
}

/**
 * sketchElements turns an old sketch's strokes into Excalidraw freehand
 * lines, in its place and order: the pen's pressure stays, a marker is a
 * wider, see-through line.
 */
export function sketchElements(sk: Sketch): FreeDraw[] {
  return sk.strokes
    .filter((s) => s.points.length > 0)
    .map((s, i) => {
      const xs = s.points.map((p) => p[0])
      const ys = s.points.map((p) => p[1])
      const x = Math.min(...xs)
      const y = Math.min(...ys)
      const width = s.tool === 'marker' ? s.size * marker.scale : s.size
      return {
        type: 'freedraw',
        id: `sketch-${i}`,
        x,
        y,
        width: Math.max(...xs) - x,
        height: Math.max(...ys) - y,
        points: s.points.map((p) => [p[0] - x, p[1] - y] as [number, number]),
        // A marker kept an even width; a pen without pressure has it simulated.
        pressures: s.tool === 'marker' ? s.points.map(() => 0.5) : s.pressure ? s.points.map((p) => p[2]) : [],
        simulatePressure: !s.pressure && s.tool !== 'marker',
        strokeColor: s.color,
        backgroundColor: 'transparent',
        fillStyle: 'solid',
        strokeWidth: Math.round((width / freehandScale) * 100) / 100,
        strokeStyle: 'solid',
        roughness: 0,
        opacity: s.tool === 'marker' ? Math.round(marker.opacity * 100) : 100,
        angle: 0,
        seed: i + 1,
        version: 1,
        versionNonce: i + 1,
        isDeleted: false,
        groupIds: [],
        frameId: null,
        roundness: null,
        boundElements: null,
        link: null,
        locked: false,
      }
    })
}

/**
 * swapFonts lets an exported drawing's text show at once in a fallback font
 * while its embedded font loads (font-display: swap). WebKit draws an SVG
 * image before its fonts load and does not draw it again, so with the
 * default (block) the text of a drawing just saved stayed invisible.
 */
export function swapFonts(svg: string): string {
  return svg.replace(/@font-face\s*\{(?![^}]*font-display)/g, '@font-face { font-display: swap;')
}

/** sketchName is a new drawing's file name: sketch-2026-12-13-1430.svg. */
export function sketchName(d = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `sketch-${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}.svg`
}
