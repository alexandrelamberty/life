import { describe, expect, it } from 'vitest'
import { grabOffset } from './dragimage'

describe('grabOffset', () => {
  const box = { left: 100, top: 50, width: 200, height: 60 }
  it.each([
    [{ x: 150, y: 70 }, { x: 50, y: 20 }],
    [{ x: 100, y: 50 }, { x: 0, y: 0 }],
    [{ x: 90, y: 40 }, { x: 0, y: 0 }],
    [{ x: 400, y: 200 }, { x: 200, y: 60 }],
    [{ x: 150.6, y: 70.4 }, { x: 51, y: 20 }],
  ])('pointer %o → %o', (p, want) => expect(grabOffset(p, box)).toEqual(want))
})
