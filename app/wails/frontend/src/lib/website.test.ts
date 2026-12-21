import { expect, it } from 'vitest'
import { canMove, isHome, moveSection, newPageSection, newSection, takes, pageFolders, pageURL, previewPort, sameSections, sectionPlural, sectionProblems, shortcodeFor, toggle } from './website'
import { sectionTypes } from './route'

const sec = (name: string, notebooks: string[], title = '', include_archived = false, types: string[] = [], kind = 'items', port = 0) => ({
  name,
  title,
  kind,
  port,
  types,
  notebooks,
  include_archived,
  no_menu: false,
})

it('sameSections ignores notebook order and spaces', () => {
  expect(sameSections([sec('a', ['x', 'y'])], [sec(' a ', ['y', 'x'])])).toBe(true)
  expect(sameSections([sec('a', ['x'])], [sec('a', ['x'], 'T')])).toBe(false)
  expect(sameSections([sec('a', ['x'], '', true)], [sec('a', ['x'])])).toBe(false)
  expect(sameSections([], [sec('a', ['x'])])).toBe(false)
  expect(sameSections([], [])).toBe(true)
  expect(sameSections([{ ...sec('a', ['x']), no_menu: true }], [sec('a', ['x'])])).toBe(false)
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
    [[sec('about', [], '', false, [], 'page')], []],
    [[sec('a', [], '', false, [], 'page', 70000)], ['“a”: the port is a number from 1 to 65535']],
  ]
  for (const [secs, want] of cases) expect(sectionProblems(secs)).toEqual(want)
  // Ports matter with layout domains only.
  const clash = [sec('a', [], '', false, [], 'page', 1314), sec('b', [], '', false, [], 'page')]
  expect(sectionProblems(clash)).toEqual([])
  expect(sectionProblems(clash, true)).toEqual(['“b”: port 1314 is “a”’s too'])
  expect(previewPort(clash, 0)).toBe(1314)
  expect(previewPort(clash, 1)).toBe(1314)
})

it('sameSections sees kind and port', () => {
  expect(sameSections([sec('a', [], '', false, [], 'page')], [sec('a', [])])).toBe(false)
  expect(sameSections([sec('a', [], '', false, [], 'items', 8000)], [sec('a', [])])).toBe(false)
})

it('newPageSection takes a free name', () => {
  expect(newPageSection([]).name).toBe('home')
  expect(newPageSection([sec('home', [], '', false, [], 'page')])).toEqual({
    name: 'about', title: 'About', kind: 'page', port: 0, types: [], notebooks: [], include_archived: false, no_menu: false,
  })
})

it('toggle adds and removes, also on null', () => {
  expect(toggle(null, 'a', true)).toEqual(['a'])
  expect(toggle(['a', 'b'], 'a', false)).toEqual(['b'])
  expect(toggle(['a'], 'a', true)).toEqual(['a'])
})

it('newSection takes the first type without a section', () => {
  expect(newSection([])).toEqual({ name: 'memos', title: 'Memos', kind: 'items', port: 0, types: ['memo'], notebooks: [], include_archived: false, no_menu: false })
  // Whiteboards come before notes (decision 0132).
  expect(newSection([sec('m', [], '', false, ['memo'])]).name).toBe('whiteboards')
  expect(newSection([sec('m', [], '', false, ['memo']), sec('w', [], '', false, ['whiteboard']), sec('n', [], '', false, ['note'])]).name).toBe('projects')
  expect(newSection(['memo', 'whiteboard', 'note', 'project', 'idea', 'article'].map((t) => sec(t, [], '', false, [t]))).name).toBe('news')
  const all = sectionTypes.map((t) => sec(t, [], '', false, [t]))
  expect(newSection(all).name).toBe(`section-${sectionTypes.length + 1}`)
  expect(sectionPlural('gallery')).toBe('galleries')
})

it('pageURL serves a page section and the pages under it', () => {
  expect(pageURL('content/_index.md', 'about', true)).toBe('/')
  expect(pageURL('content/cv/index.md', 'about', true)).toBe('/cv/')
  expect(pageURL('content/_index.md', 'about', false)).toBe('/about/')
  expect(pageURL('content/cv/index.md', 'about', false)).toBe('/about/cv/')
  expect(pageURL('content/cv/photo.jpg', 'about', true)).toBeNull()
  expect(pageURL('data/movies.json', 'about', true)).toBeNull()
})

it('pageFolders and shortcodeFor follow the page bundles', () => {
  const files = [
    { path: 'content/_index.md', kind: '' },
    { path: 'content/me.jpg', kind: 'image' },
    { path: 'content/cv/index.md', kind: '' },
    { path: 'content/cv/jobs.csv', kind: 'sheet' },
    { path: 'content/cv/jobs.csv.json', kind: '' },
    { path: 'content/cv/img/a.png', kind: 'image' },
    { path: 'content/cv/cv.pdf', kind: 'pdf' },
    { path: 'data/movies.json', kind: '' },
    { path: 'data/links.yaml', kind: '' },
  ]
  expect(pageFolders(files)).toEqual(['content', 'content/cv', 'data'])
  const sc = (p: string) => shortcodeFor(files.find((f) => f.path === p)!, files)
  expect(sc('content/me.jpg')).toBe('{{< image src="me.jpg" >}}')
  expect(sc('content/cv/jobs.csv')).toBe('{{< sheet src="jobs.csv" data="jobs.csv.json" >}}')
  expect(sc('content/cv/img/a.png')).toBe('{{< image src="img/a.png" >}}')
  expect(sc('content/cv/cv.pdf')).toBe('{{< pdf src="cv.pdf" >}}')
  expect(sc('content/cv/jobs.csv.json')).toBeNull()
  expect(sc('content/cv/index.md')).toBeNull()
  expect(sc('data/movies.json')).toBe('{{< favorites type="movies" >}}')
  expect(sc('data/links.yaml')).toBeNull()
})

it('isHome: the first page section home of a site per section', () => {
  const home = sec('home', [], 'Home', false, [], 'page')
  expect(isHome(home, 0, true)).toBe(true)
  expect(isHome(home, 0, false)).toBe(false) // one site: home is a section like any other
  expect(isHome(home, 1, true)).toBe(false)
  expect(isHome(sec('about', [], '', false, [], 'page'), 0, true)).toBe(false)
})

it('moves sections, home staying first with a site per section', () => {
  const secs = [sec('home', [], '', false, [], 'page'), sec('a', ['x']), sec('b', ['y'])]
  expect(moveSection(secs, 2, -1, true).map((s) => s.name)).toEqual(['home', 'b', 'a'])
  expect(canMove(secs, 1, -1, true)).toBe(false) // would pass home
  expect(canMove(secs, 0, 1, true)).toBe(false) // home itself
  expect(canMove(secs, 1, -1, false)).toBe(true) // one site: home is a name like any
  expect(canMove(secs, 2, 1, false)).toBe(false) // already last
  expect(moveSection(secs, 2, 1, false)).toBe(secs)
})

it('takes says what a section takes', () => {
  const up = (s: string) => s.toUpperCase()
  expect(takes(sec('n', ['garden'], '', false, ['note', 'idea']), up, up)).toBe('NOTE, IDEA · GARDEN')
  expect(takes(sec('n', [], '', false, ['note']), up, up)).toBe('NOTE · every notebook')
  expect(takes(sec('p', [], '', false, [], 'page'), up, up)).toBe('pages you write')
})
