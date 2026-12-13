import { describe, expect, it } from 'vitest'
import { bigStep, clamp, columns, dragWidth, hiddenKey, keyWidth, parseWidth, readWidths, showList, step, storageKey } from './columns'

describe('clamp', () => {
  const cases: [string, Parameters<typeof clamp>, number][] = [
    ['inside the limits', ['items.list', 400], 400],
    ['below the minimum', ['items.list', 50], columns['items.list'].min],
    ['above the maximum', ['items.list', 5000], columns['items.list'].max],
    ['rounded', ['items.list', 300.6], 301],
    ['half the window at most', ['task.details', 900, 1200], 600],
    ['the window does not limit a narrow column', ['item.details', 300, 1920], 300],
    ['the minimum wins over the share', ['task.details', 500, 400], columns['task.details'].min],
    ['an unknown window width is ignored', ['item.details', 700, 0], 700],
  ]
  for (const [name, args, want] of cases) it(name, () => expect(clamp(...args)).toBe(want))
})

describe('dragWidth', () => {
  it('a left column follows the pointer', () => {
    expect(dragWidth('items.list', 300, 40)).toBe(340)
    expect(dragWidth('items.list', 300, -40)).toBe(260)
  })
  it('a right column grows as the pointer moves left', () => {
    expect(dragWidth('item.details', 300, -40)).toBe(340)
    expect(dragWidth('item.details', 300, 40)).toBe(260)
  })
  it('stays within the limits', () => {
    expect(dragWidth('items.list', 300, -1000)).toBe(columns['items.list'].min)
    expect(dragWidth('item.details', 300, -1000, 1000)).toBe(500)
  })
})

describe('keyWidth', () => {
  const cases: [string, Parameters<typeof keyWidth>, number | null][] = [
    ['→ widens a left column', ['items.list', 300, 'ArrowRight', false], 300 + step],
    ['← narrows a left column', ['items.list', 300, 'ArrowLeft', false], 300 - step],
    ['← widens a right column', ['item.details', 300, 'ArrowLeft', false], 300 + step],
    ['→ narrows a right column', ['item.details', 300, 'ArrowRight', false], 300 - step],
    ['Shift moves further', ['items.list', 300, 'ArrowRight', true], 300 + bigStep],
    ['Home goes to the minimum', ['items.list', 300, 'Home', false], columns['items.list'].min],
    ['End goes to the maximum', ['items.list', 300, 'End', false], columns['items.list'].max],
    ['End within the window', ['items.list', 300, 'End', false, 1000], 500],
    ['other keys are not taken', ['items.list', 300, 'Enter', false], null],
  ]
  for (const [name, args, want] of cases) it(name, () => expect(keyWidth(...args)).toBe(want))
})

describe('parseWidth', () => {
  const cases: [string | null | undefined, number | null][] = [
    [null, null],
    [undefined, null],
    ['', null],
    ['abc', null],
    ['0', null],
    ['-20', null],
    ['Infinity', null],
    ['320', 320],
    ['320.4', 320],
  ]
  for (const [raw, want] of cases) it(`${JSON.stringify(raw)} → ${want}`, () => expect(parseWidth(raw)).toBe(want))
})

describe('readWidths', () => {
  it('keeps only valid stored widths', () => {
    const store: Record<string, string> = {
      [storageKey('items.list')]: '360',
      [storageKey('item.details')]: 'wide',
      'life.column.unknown': '200',
    }
    expect(readWidths((k) => store[k] ?? null)).toEqual({ 'items.list': 360 })
  })
  it('keys', () => {
    expect(storageKey('task.details')).toBe('life.column.task.details')
    expect(hiddenKey('list')).toBe('life.panel.list.hidden')
  })
})

describe('showList', () => {
  const cases: [boolean, boolean, boolean, boolean][] = [
    // hidden, something open, mobile → shown
    [false, true, false, true],
    [true, true, false, false],
    [true, false, false, true], // nothing open: an empty window otherwise
    [true, true, true, true], // the phone has its own layout
  ]
  for (const [hidden, open, mobile, want] of cases)
    it(`hidden=${hidden} open=${open} mobile=${mobile}`, () => expect(showList(hidden, open, mobile)).toBe(want))
})
