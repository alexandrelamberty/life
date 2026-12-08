import { expect, it } from 'vitest'
import { newSection, sameSections, sectionProblems, toggle } from './website'

const sec = (name: string, notebooks: string[], title = '', include_archived = false, types: string[] = []) => ({
  name,
  title,
  types,
  notebooks,
  include_archived,
})

it('sameSections ignores notebook order and spaces', () => {
  expect(sameSections([sec('a', ['x', 'y'])], [sec(' a ', ['y', 'x'])])).toBe(true)
  expect(sameSections([sec('a', ['x'])], [sec('a', ['x'], 'T')])).toBe(false)
  expect(sameSections([sec('a', ['x'], '', true)], [sec('a', ['x'])])).toBe(false)
  expect(sameSections([], [sec('a', ['x'])])).toBe(false)
  expect(sameSections([], [])).toBe(true)
  expect(sameSections([sec('a', [], '', false, ['note', 'idea'])], [sec('a', [], '', false, ['idea', 'note'])])).toBe(true)
  expect(sameSections([sec('a', [], '', false, ['note'])], [sec('a', [])])).toBe(false)
})

it('sectionProblems follows site.toml rules', () => {
  const cases: [ReturnType<typeof sec>[], string[]][] = [
    [[sec('notes', ['a']), sec('ideas', ['b'])], []],
    [[sec('My Notes', ['a'])], ['“My Notes”: the path takes lower-case letters, digits, - and _']],
    [[sec('', ['a'])], ['Section 1: the path takes lower-case letters, digits, - and _']],
    [[sec('n', ['a']), sec('n', ['b'])], ['“n” is used twice']],
    [[sec('n', [])], ['“n”: choose a type or a notebook']],
    [[sec('notes', [], '', false, ['note'])], []],
  ]
  for (const [secs, want] of cases) expect(sectionProblems(secs)).toEqual(want)
})

it('toggle adds and removes, also on null', () => {
  expect(toggle(null, 'a', true)).toEqual(['a'])
  expect(toggle(['a', 'b'], 'a', false)).toEqual(['b'])
  expect(toggle(['a'], 'a', true)).toEqual(['a'])
})

it('newSection takes the first type without a section', () => {
  expect(newSection([])).toEqual({ name: 'memos', title: 'Memos', types: ['memo'], notebooks: [], include_archived: false })
  expect(newSection([sec('m', [], '', false, ['memo']), sec('n', [], '', false, ['note'])]).name).toBe('projects')
  const all = ['memo', 'note', 'project', 'idea', 'article'].map((t) => sec(t, [], '', false, [t]))
  expect(newSection(all).name).toBe('section-6')
})
