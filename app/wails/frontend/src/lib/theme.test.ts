import { expect, it } from 'vitest'
import { resolveTheme } from './theme'

it.each([
  ['light', true, 'light'],
  ['dark', false, 'dark'],
  ['system', true, 'dark'],
  ['system', false, 'light'],
  ['neon', false, 'light'],
] as const)('%s (system dark %s) is %s', (pref, dark, want) => {
  expect(resolveTheme(pref, dark)).toBe(want)
})
