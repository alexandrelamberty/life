import { describe, expect, it } from 'vitest'
import { duration, mediaProblem } from './media'

describe('duration', () => {
  it.each([
    [42, '0:42'],
    [185.4, '3:05'],
    [3723, '1:02:03'],
    [Infinity, ''],
    [NaN, ''],
  ])('%s', (s, want) => {
    expect(duration(s)).toBe(want)
  })
})

describe('mediaProblem', () => {
  it.each([
    [2, 'the file could not be loaded'],
    [3, 'this file cannot be decoded here: open it'],
    [4, 'this format cannot be played here: open it'],
    [undefined, 'cannot play this file here: open it'],
  ])('%s', (code, want) => {
    expect(mediaProblem(code)).toBe(want)
  })
})
