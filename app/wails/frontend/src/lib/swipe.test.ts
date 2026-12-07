import { describe, expect, it } from 'vitest'
import { done, horizontal, offset } from './swipe'

describe('swipe', () => {
  it.each([
    [0, 0, false],
    [8, 0, false], // too short
    [20, 5, true],
    [20, 15, false], // more scroll than swipe
    [-30, 2, true],
  ])('horizontal(%d, %d) = %s', (dx, dy, want) => {
    expect(horizontal(dx, dy)).toBe(want)
  })
  it('follows right only, up to 60% of the row', () => {
    expect(offset(-40, 360)).toBe(0)
    expect(offset(100, 360)).toBe(100)
    expect(offset(300, 360)).toBe(216)
  })
  it.each([
    [119, 360, false],
    [120, 360, true], // a third would be 120 too
    [100, 300, true], // a third of a narrow row
    [99, 300, false],
    [120, 1000, true], // 120 px on a wide one
  ])('done(%d, width %d) = %s', (dx, width, want) => {
    expect(done(dx, width)).toBe(want)
  })
})
