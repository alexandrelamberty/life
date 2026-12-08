import { describe, expect, it } from 'vitest'
import { goFormat, isSet, joinCommand, languages, splitCommand, validLanguage } from './config'
import type { ConfigView } from './api'

const view = (p: Partial<ConfigView>): ConfigView => ({ set: [], languages: {}, default_languages: {}, ...p }) as ConfigView

describe('goFormat', () => {
  const d = new Date(2026, 11, 8, 14, 5, 9) // Tuesday 8 December 2026
  it.each([
    ['2006-01-02', '2026-12-08'],
    ['02.01.2006', '08.12.2026'],
    ['Jan 2, 2006', 'Dec 8, 2026'],
    ['Monday 2 January 06', 'Tuesday 8 December 26'],
    ['Mon _2/1', 'Tue  8/12'],
    ['15:04:05', '14:05:09'],
    ['3:04 PM', '2:05 PM'],
    ['day 002', 'day 342'],
    ['xyz', 'xyz'],
  ])('%s', (layout, want) => {
    expect(goFormat(layout, d)).toBe(want)
  })
})

describe('commands', () => {
  it.each([
    ['node -e', ['node', '-e']],
    ['  python3   -c ', ['python3', '-c']],
    ['"my prog" -c', ['my prog', '-c']],
    ["sh -c ''", ['sh', '-c', '']],
    ['', []],
  ])('splits %j', (s, want) => {
    expect(splitCommand(s)).toEqual(want)
  })
  it('joins and splits back', () => {
    for (const words of [['node', '-e'], ['my prog', '-c'], ['a"b', 'x'], ['', 'y']]) {
      expect(splitCommand(joinCommand(words))).toEqual(words)
    }
  })
})

describe('languages', () => {
  it('merges the built-in ones with the file’s', () => {
    const v = view({
      default_languages: { bash: ['bash', '-c'], sh: ['sh', '-c'], python: ['python3', '-c'] },
      languages: { sh: [], python: ['python3.12', '-c'], node: ['node', '-e'] },
    })
    expect(languages(v)).toEqual([
      { name: 'bash', command: ['bash', '-c'], source: 'default', off: false },
      { name: 'node', command: ['node', '-e'], source: 'added', off: false },
      { name: 'python', command: ['python3.12', '-c'], source: 'changed', off: false },
      { name: 'sh', command: [], source: 'changed', off: true },
    ])
  })
  it('handles no view', () => {
    expect(languages(null)).toEqual([])
  })
  it.each([
    ['bash', true],
    ['c++', true],
    ['Node', false],
    ['', false],
    ['a'.repeat(33), false],
  ])('validLanguage(%j)', (n, ok) => {
    expect(validLanguage(n)).toBe(ok)
  })
})

it('isSet', () => {
  const v = view({ set: ['week_start'] })
  expect(isSet(v, 'week_start')).toBe(true)
  expect(isSet(v, 'editor')).toBe(false)
  expect(isSet(undefined, 'editor')).toBe(false)
})
