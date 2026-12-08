import { describe, expect, it } from 'vitest'
import { cameraOf, defaultColor, modelColor, modelSize, triangleCount } from './model'

describe('cameraOf', () => {
  it.each([
    ['top', [0, 0, 1]],
    [' Front ', [0, -1, 0]],
    ['side', [1, 0, 0]],
    ['iso', [1, -1, 0.8]],
    [undefined, [1, -1, 0.8]],
    ['sideways', [1, -1, 0.8]],
  ])('%s', (v, dir) => {
    expect(cameraOf(v as string | undefined).dir).toEqual(dir)
  })
  it('looks down from the top with Y up', () => {
    expect(cameraOf('top').up).toEqual([0, 1, 0])
  })
})

describe('modelColor', () => {
  it.each([
    ['#E0A040', '#e0a040'],
    ['#abc', '#abc'],
    ['red', defaultColor],
    ['#12345', defaultColor],
    ['#e0a040;background:url(x)', defaultColor],
    [undefined, defaultColor],
  ])('%s', (v, want) => {
    expect(modelColor(v as string | undefined)).toBe(want)
  })
})

describe('modelSize', () => {
  it('rounds to whole mm from 10 up, to tenths below', () => {
    expect(modelSize(62.4, 40.06, 18)).toBe('62 × 40 × 18 mm')
    expect(modelSize(5.04, 0.25, 9.96)).toBe('5 × 0.3 × 10 mm')
  })
})

describe('triangleCount', () => {
  it.each([
    [1, '1 triangle'],
    [12, '12 triangles'],
    [12480, '12,480 triangles'],
  ])('%s', (n, want) => {
    expect(triangleCount(n)).toBe(want)
  })
})
