import { expect, it } from 'vitest'
import { sameSections, sectionProblems, usedElsewhere } from './website'

const sec = (name: string, notebooks: string[], title = '', include_archived = false) => ({ name, title, notebooks, include_archived })

it('sameSections ignores notebook order and spaces', () => {
  expect(sameSections([sec('a', ['x', 'y'])], [sec(' a ', ['y', 'x'])])).toBe(true)
  expect(sameSections([sec('a', ['x'])], [sec('a', ['x'], 'T')])).toBe(false)
  expect(sameSections([sec('a', ['x'], '', true)], [sec('a', ['x'])])).toBe(false)
  expect(sameSections([], [sec('a', ['x'])])).toBe(false)
  expect(sameSections([], [])).toBe(true)
})

it('sectionProblems follows site.toml rules', () => {
  const cases: [ReturnType<typeof sec>[], string[]][] = [
    [[sec('notes', ['a']), sec('ideas', ['b'])], []],
    [[sec('My Notes', ['a'])], ['“My Notes”: the path takes lower-case letters, digits, - and _']],
    [[sec('', ['a'])], ['Section 1: the path takes lower-case letters, digits, - and _']],
    [[sec('n', ['a']), sec('n', ['b'])], ['“n” is used twice']],
    [[sec('n', [])], ['“n”: choose at least one notebook']],
  ]
  for (const [secs, want] of cases) expect(sectionProblems(secs)).toEqual(want)
})

it('usedElsewhere names the section that already has the notebook', () => {
  const secs = [sec('notes', ['a']), sec('', ['b']), sec('ideas', [])]
  expect(usedElsewhere(secs, 2, 'a')).toBe('notes')
  expect(usedElsewhere(secs, 0, 'a')).toBe('')
  expect(usedElsewhere(secs, 0, 'b')).toBe('section 2')
  expect(usedElsewhere(secs, 0, 'c')).toBe('')
})
