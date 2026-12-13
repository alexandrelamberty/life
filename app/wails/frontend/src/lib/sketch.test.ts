import { describe, expect, it } from 'vitest'
import { History, fromSVG, hit, newSketch, outline, pathData, round, sketchName, toSVG, type Stroke } from './sketch'

const pen = (points: [number, number, number][], extra: Partial<Stroke> = {}): Stroke => ({
  tool: 'pen',
  color: '#1f1f1d',
  size: 4,
  pressure: true,
  points,
  ...extra,
})

describe('toSVG and fromSVG', () => {
  it('round-trips the strokes, rounded', () => {
    const sk = newSketch(800.4, 600)
    sk.strokes = [
      pen([
        [10.123, 20.456, 0.5123],
        [30, 40, 0.7],
        [50, 45, 0.6],
      ]),
      pen([[100, 100, 0.5]], { tool: 'marker', color: '#d4a72c', size: 8, pressure: false }),
    ]
    const svg = toSVG(sk)
    expect(svg).toContain('viewBox="0 0 800 600"')
    expect(svg).toContain('<rect width="100%" height="100%" fill="#ffffff"/>')
    expect(svg).toContain('fill-opacity="0.35"')
    expect(svg.match(/<path /g)?.length).toBe(2)
    const back = fromSVG(svg)
    expect(back?.width).toBe(800)
    expect(back?.strokes[0].points[0]).toEqual([10.1, 20.5, 0.51])
    expect(back?.strokes[1]).toMatchObject({ tool: 'marker', color: '#d4a72c', size: 8, pressure: false })
  })
  it('an empty sketch is a blank page', () => {
    const svg = toSVG(newSketch(100, 50))
    expect(svg).not.toContain('<path')
    expect(fromSVG(svg)?.strokes).toEqual([])
  })
  it('reads only what it wrote, and only valid data', () => {
    expect(fromSVG('<svg><circle r="3"/></svg>')).toBeNull()
    const wrap = (o: unknown) => `<svg><metadata id="life-sketch"><![CDATA[${JSON.stringify(o)}]]></metadata></svg>`
    const ok = { version: 1, width: 10, height: 10, background: '#ffffff', strokes: [pen([[1, 2, 0.5]])] }
    expect(fromSVG(wrap(ok))).not.toBeNull()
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

describe('outline and pathData', () => {
  it('outlines a stroke as a closed path', () => {
    const d = pathData(outline(pen([[0, 0, 0.5], [10, 0, 0.5], [20, 5, 0.5]])))
    expect(d).toMatch(/^M[-\d.]+,[-\d.]+Q/)
    expect(d.endsWith('Z')).toBe(true)
  })
  it('a single point is a dot', () => {
    expect(pathData([[5, 5]])).toBe('M4,5a1,1 0 1,0 2,0a1,1 0 1,0 -2,0Z')
    expect(pathData([])).toBe('')
  })
  it('rounds', () => {
    expect(round([1.04, 2.06, 0.333])).toEqual([1, 2.1, 0.33])
  })
})

describe('hit', () => {
  const s = pen([
    [0, 0, 0.5],
    [100, 0, 0.5],
  ])
  it('finds a stroke near a point, by its width', () => {
    expect(hit(s, 50, 3, 2)).toBe(true) // 3 from the line: within 2 + 4/2
    expect(hit(s, 50, 5, 2)).toBe(false)
    expect(hit(s, 104, 0, 2)).toBe(true) // past the end, within reach
    expect(hit(pen([[10, 10, 0.5]]), 12, 12, 1)).toBe(true)
  })
  it('a marker is wider', () => {
    expect(hit({ ...s, tool: 'marker' }, 50, 7, 2)).toBe(true) // within 2 + 4*3/2 = 8
    expect(hit(s, 50, 7, 2)).toBe(false) // a pen of the same size: 4
  })
})

describe('History', () => {
  it('undoes and redoes, and a change drops the redo', () => {
    const a = pen([[1, 1, 1]])
    const b = pen([[2, 2, 1]])
    const h = new History()
    h.set([a])
    h.set([a, b])
    expect(h.undo()).toBe(true)
    expect(h.strokes).toEqual([a])
    expect(h.canRedo).toBe(true)
    expect(h.redo()).toBe(true)
    expect(h.strokes).toEqual([a, b])
    h.undo()
    h.set([b])
    expect(h.canRedo).toBe(false)
    h.undo()
    h.undo()
    expect(h.undo()).toBe(false)
    expect(h.strokes).toEqual([])
  })
})

it('names a sketch by its time', () => {
  expect(sketchName(new Date(2026, 11, 13, 9, 5))).toBe('sketch-2026-12-13-0905.svg')
})
