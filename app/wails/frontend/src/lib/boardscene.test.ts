import { describe, expect, it } from 'vitest'
import { boardText, exportName, frameOrder, gridStyle, type SceneElement } from './boardscene'

const el = (id: string, type: string, x: number, y: number, extra: Partial<SceneElement> = {}): SceneElement => ({
  id,
  type,
  x,
  y,
  width: 100,
  height: 100,
  ...extra,
})

describe('boardText', () => {
  it('reads texts and frame names in reading order, once each', () => {
    const els = [
      el('a', 'text', 300, 10, { text: 'Detail  drawer', originalText: 'Detail  drawer' }),
      el('b', 'text', 10, 10, { text: 'Today view' }),
      el('c', 'frame', 0, 0, { name: 'Notes screen' }),
      el('d', 'rectangle', 0, 50),
      el('e', 'text', 0, 200, { text: 'Questions\n\n• Same drawer?' }),
      el('f', 'text', 0, 300, { text: 'Today view' }),
      el('g', 'text', 0, 400, { text: 'gone', isDeleted: true }),
      el('h', 'frame', 0, 500, { name: null }),
    ]
    expect(boardText(els)).toBe('Notes screen\nToday view\nDetail drawer\nQuestions\n• Same drawer?')
  })
  it('is empty for a board without words', () => {
    expect(boardText([el('a', 'ellipse', 0, 0)])).toBe('')
  })
})

describe('frameOrder', () => {
  it('goes by rows from the top, each from the left', () => {
    const els = [
      el('r2a', 'frame', 500, 400),
      el('r1b', 'frame', 400, 20),
      el('r1a', 'frame', 0, 0),
      el('x', 'rectangle', -100, -100),
      el('r2b', 'frame', 0, 420),
      el('del', 'frame', 0, 0, { isDeleted: true }),
    ]
    expect(frameOrder(els).map((f) => f.id)).toEqual(['r1a', 'r1b', 'r2b', 'r2a'])
  })
  it('has none without frames', () => {
    expect(frameOrder([el('a', 'text', 0, 0)])).toEqual([])
  })
})

describe('gridStyle', () => {
  const cases: [string, [number, number, number], { size: number; x: number; y: number }][] = [
    ['at rest', [0, 0, 1], { size: 24, x: 0, y: 0 }],
    ['scrolled', [30, -10, 1], { size: 24, x: 6, y: 14 }],
    ['zoomed in', [10, 0, 2], { size: 48, x: 20, y: 0 }],
    ['far out: the step doubles', [0, 0, 0.25], { size: 12, x: 0, y: 0 }],
  ]
  it.each(cases)('%s', (_, args, want) => expect(gridStyle(...args)).toEqual(want))
})

describe('exportName', () => {
  const cases: [string, string, string, string, string][] = [
    ['plain', 'Life Suite redesign', 'png', '', 'Life Suite redesign.png'],
    ['unsafe characters', 'a/b: c?', 'svg', '', 'a b c.svg'],
    ['empty', '  ', 'pdf', '', 'whiteboard.pdf'],
    ['a part', 'Plan', 'png', 'Frame 2', 'Plan - Frame 2.png'],
    ['a leading dot', '.hidden', 'svg', '', 'hidden.svg'],
  ]
  it.each(cases)('%s', (_, title, ext, part, want) => expect(exportName(title, ext, part)).toBe(want))
})
