import { describe, expect, it } from 'vitest'
import { nextIndex, placePopover } from './popover'

const view = { width: 1000, height: 800 }
const pop = { width: 200, height: 100 }

describe('placePopover', () => {
  it('goes under the anchor, aligned on its start', () => {
    expect(placePopover({ left: 100, top: 100, width: 50, height: 20 }, pop, view)).toEqual({ left: 100, top: 126, side: 'bottom' })
  })
  it('goes above when there is no room below', () => {
    expect(placePopover({ left: 100, top: 750, width: 50, height: 20 }, pop, view)).toEqual({ left: 100, top: 644, side: 'top' })
  })
  it('takes the side with more room when neither fits, inside the window', () => {
    // 26 px below, 46 px above: above, held at the margin.
    expect(placePopover({ left: 100, top: 60, width: 50, height: 700 }, pop, view)).toEqual({ left: 100, top: 8, side: 'top' })
    // 46 px below, 26 px above: below, held at the margin.
    expect(placePopover({ left: 100, top: 40, width: 50, height: 700 }, pop, view)).toEqual({ left: 100, top: 692, side: 'bottom' })
  })
  it('goes right, then left when the right has no room', () => {
    expect(placePopover({ left: 100, top: 100, width: 50, height: 20 }, pop, view, 'right')).toEqual({ left: 156, top: 100, side: 'right' })
    expect(placePopover({ left: 900, top: 100, width: 50, height: 20 }, pop, view, 'right')).toEqual({ left: 694, top: 100, side: 'left' })
  })
  it('aligns on the center and the end', () => {
    expect(placePopover({ left: 400, top: 100, width: 100, height: 20 }, pop, view, 'bottom', 'center').left).toBe(350)
    expect(placePopover({ left: 400, top: 100, width: 100, height: 20 }, pop, view, 'bottom', 'end').left).toBe(300)
  })
  it('keeps the margin from the window edges', () => {
    expect(placePopover({ left: 950, top: 100, width: 40, height: 20 }, pop, view).left).toBe(792)
    expect(placePopover({ left: 2, top: 100, width: 40, height: 20 }, pop, view, 'bottom', 'end').left).toBe(8)
  })
  it('starts at the margin when larger than the window', () => {
    expect(placePopover({ left: 10, top: 10, width: 10, height: 10 }, { width: 2000, height: 2000 }, view)).toMatchObject({ left: 8, top: 8 })
  })
})

describe('nextIndex', () => {
  it.each([
    ['ArrowRight', 0, 3, false, 1],
    ['ArrowRight', 2, 3, false, 0],
    ['ArrowLeft', 0, 3, false, 2],
    ['ArrowDown', 1, 3, true, 2],
    ['ArrowDown', 1, 3, false, -1],
    ['Home', 2, 3, false, 0],
    ['End', 0, 3, false, 2],
    ['a', 0, 3, false, -1],
    ['ArrowRight', 0, 0, false, -1],
  ])('%s from %i of %i (vertical %s) → %i', (key, i, n, vertical, want) => {
    expect(nextIndex(key, i, n, vertical)).toBe(want)
  })
})
