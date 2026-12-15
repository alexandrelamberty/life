import { describe, expect, it } from 'vitest'
import { editable, fromSVG, isDrawingSVG, sketchElements, sketchName, swapFonts, type Sketch, type Stroke } from './sketch'

const pen = (points: [number, number, number][], extra: Partial<Stroke> = {}): Stroke => ({
  tool: 'pen',
  color: '#1f1f1d',
  size: 4,
  pressure: true,
  points,
  ...extra,
})

// An SVG as the old sketch pad wrote it (decision 0059).
const wrap = (o: unknown) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><metadata id="life-sketch"><![CDATA[${JSON.stringify(o)}]]></metadata><rect width="100%" height="100%" fill="#ffffff"/></svg>`
const ok: Sketch = { version: 1, width: 10, height: 10, background: '#ffffff', strokes: [pen([[1, 2, 0.5]])] }

// The start of an SVG Excalidraw exported with its scene.
const drawing = '<svg version="1.1" xmlns="http://www.w3.org/2000/svg"><!-- svg-source:excalidraw --><metadata><!-- payload-type:application/vnd.excalidraw+json --><!-- payload-version:2 --><!-- payload-start -->eyJ9<!-- payload-end --></metadata></svg>'

describe('fromSVG (old sketches)', () => {
  it('reads only what the old pad wrote, and only valid data', () => {
    expect(fromSVG('<svg><circle r="3"/></svg>')).toBeNull()
    expect(fromSVG(wrap(ok))).toEqual(ok)
    for (const bad of [
      { ...ok, version: 2 },
      { ...ok, width: 0 },
      { ...ok, height: 1e6 },
      { ...ok, background: 'red" onload="x' },
      { ...ok, strokes: [pen([[1, 2, 0.5]], { color: 'url(javascript:x)' })] },
      { ...ok, strokes: [pen([[1, 2, 0.5]], { tool: 'laser' as never })] },
      { ...ok, strokes: [pen([[1, 2]] as never)] },
      { ...ok, strokes: [pen([[1, 'x', 0.5]] as never)] },
      { ...ok, strokes: [pen([[1, 2, 0.5]], { size: 1000 })] },
    ]) {
      expect(fromSVG(wrap(bad))).toBeNull()
    }
    expect(fromSVG('<svg><metadata id="life-sketch"><![CDATA[{nope]]></metadata></svg>')).toBeNull()
  })
})

describe('isDrawingSVG and editable', () => {
  it.each([
    [drawing, true, true],
    [wrap(ok), false, true],
    ['<svg><circle r="3"/></svg>', false, false],
  ])('%#', (svg, isDrawing, canEdit) => {
    expect(isDrawingSVG(svg)).toBe(isDrawing)
    expect(editable(svg)).toBe(canEdit)
  })
})

describe('sketchElements', () => {
  it('turns strokes into freehand lines in place', () => {
    const els = sketchElements({
      ...ok,
      strokes: [
        pen([
          [10, 20, 0.4],
          [30, 25, 0.8],
          [20, 40, 0.6],
        ]),
        pen([[5, 5, 0.5]], { tool: 'marker', color: '#d4a72c', size: 8, pressure: false }),
        pen([
          [0, 0, 0.5],
          [10, 0, 0.5],
        ], { pressure: false, size: 2 }),
        pen([]),
      ],
    })
    expect(els).toHaveLength(3)
    expect(els[0]).toMatchObject({
      type: 'freedraw',
      x: 10,
      y: 20,
      width: 20,
      height: 20,
      points: [
        [0, 0],
        [20, 5],
        [10, 20],
      ],
      pressures: [0.4, 0.8, 0.6],
      simulatePressure: false,
      strokeColor: '#1f1f1d',
      strokeWidth: 0.94,
      opacity: 100,
    })
    // A marker: three times as wide, see-through, an even width.
    expect(els[1]).toMatchObject({ strokeColor: '#d4a72c', strokeWidth: 5.65, opacity: 35, pressures: [0.5], simulatePressure: false })
    // A mouse or finger stroke: pressure simulated, as it was drawn.
    expect(els[2]).toMatchObject({ pressures: [], simulatePressure: true, strokeWidth: 0.47 })
    expect(new Set(els.map((e) => e.id)).size).toBe(3)
  })
})

it('names a sketch by its time', () => {
  expect(sketchName(new Date(2026, 11, 13, 14, 30))).toBe('sketch-2026-12-13-1430.svg')
})

it('swapFonts shows text before the embedded font loads', () => {
  const css = '<style>@font-face { font-family: Excalifont; src: url(data:x); } @font-face{font-display: block; font-family: B}</style>'
  expect(swapFonts(css)).toBe('<style>@font-face { font-display: swap; font-family: Excalifont; src: url(data:x); } @font-face{font-display: block; font-family: B}</style>')
  expect(swapFonts('<svg/>')).toBe('<svg/>')
})
