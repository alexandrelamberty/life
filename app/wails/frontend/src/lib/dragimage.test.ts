import { describe, expect, it } from 'vitest'
import { seeThrough } from './dragimage'

describe('seeThrough', () => {
  it.each([
    ['rgba(0, 0, 0, 0)', true],
    ['transparent', true],
    ['', true],
    ['rgb(0, 0, 0)', false],
    ['rgba(0, 0, 0, 0.5)', false],
    ['rgb(10, 20, 0)', false],
    ['color(srgb 0.1 0.2 0.3 / 0.5)', false],
  ])('%s: %s', (c, want) => expect(seeThrough(c)).toBe(want))
})
