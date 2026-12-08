// The 3D model viewer's arguments and caption (decision 0038). These helpers
// are pure; scene.ts draws the model with three.js.

/** View is where the camera starts. STL files are Z-up, as 3D printers use them. */
export type View = 'iso' | 'front' | 'top' | 'side'

/** Camera is a starting position as a direction from the model, and which way is up. */
export interface Camera {
  dir: [number, number, number]
  up: [number, number, number]
}

const cameras: Record<View, Camera> = {
  iso: { dir: [1, -1, 0.8], up: [0, 0, 1] },
  front: { dir: [0, -1, 0], up: [0, 0, 1] },
  top: { dir: [0, 0, 1], up: [0, 1, 0] },
  side: { dir: [1, 0, 0], up: [0, 0, 1] },
}

/** cameraOf is the starting camera of a view argument; iso for anything else. */
export function cameraOf(v: string | undefined): Camera {
  const name = (v ?? '').trim().toLowerCase()
  return name in cameras ? cameras[name as View] : cameras.iso
}

/** defaultColor is the model's colour without a color argument. */
export const defaultColor = '#8fa3b8'

/** modelColor is a #rgb or #rrggbb colour argument, else the default: an argument never writes other CSS. */
export function modelColor(v: string | undefined): string {
  const s = (v ?? '').trim()
  return /^#([0-9a-f]{3}|[0-9a-f]{6})$/i.test(s) ? s.toLowerCase() : defaultColor
}

/** length writes one side: a decimal below 10, whole numbers above. */
function length(n: number): string {
  const r = n < 10 ? Math.round(n * 10) / 10 : Math.round(n)
  return String(r)
}

/**
 * modelSize is the caption's size of a bounding box, in millimetres: STL
 * files carry no unit and slicers read them as mm.
 */
export function modelSize(x: number, y: number, z: number): string {
  return `${length(x)} × ${length(y)} × ${length(z)} mm`
}

/** triangleCount is "1 triangle" or "12,480 triangles". */
export function triangleCount(n: number): string {
  return n === 1 ? '1 triangle' : `${n.toLocaleString('en-US')} triangles`
}
