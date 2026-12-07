import { describe, expect, it } from 'vitest'
import { mediaProblem } from './media'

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
