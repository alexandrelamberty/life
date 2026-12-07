import { describe, expect, it } from 'vitest'
import { apply, type Action } from './mdtoolbar'

// | marks the selection: "a|b|c" selects b; "ab|c" is a cursor after b.
function sel(s: string): [string, number, number] {
  const a = s.indexOf('|')
  const b = s.indexOf('|', a + 1)
  if (b < 0) return [s.replace('|', ''), a, a]
  return [s.slice(0, a) + s.slice(a + 1, b) + s.slice(b + 1), a, b - 1]
}
function show(t: string, start: number, end: number): string {
  return start === end ? t.slice(0, start) + '|' + t.slice(start) : t.slice(0, start) + '|' + t.slice(start, end) + '|' + t.slice(end)
}

describe('apply', () => {
  it.each<[Action, string, string]>([
    ['bold', 'say |hi| now', 'say **|hi|** now'],
    ['bold', 'say **|hi|** now', 'say |hi| now'],
    ['bold', 'say |**hi**| now', 'say |hi| now'],
    ['bold', 'x|', 'x**|**'],
    ['italic', '|word|', '_|word|_'],
    ['code', 'run |ls|', 'run `|ls|`'],
    ['heading', 'Ti|tle', '## Ti|tle'],
    ['heading', '## Ti|tle', '### Ti|tle'],
    ['heading', '###### Ti|tle', 'Ti|tle'],
    ['list', 'a\n|b\nc|\nd', 'a\n|- b\n- c|\nd'],
    ['list', '- b|', 'b|'],
    ['list', '- [ ] b|', '- b|'],
    ['task', 'buy |milk', '- [ ] buy |milk'],
    ['task', '- buy |milk', '- [ ] buy |milk'],
    ['task', '- [x] buy |milk', 'buy |milk'],
    ['task', '|a\nb|', '|- [ ] a\n- [ ] b|'],
    ['link', 'see |docs|', 'see [docs](|url|)'],
    ['link', 'see |', 'see [|](url)'],
    ['wikilink', 'see |', 'see [[|'],
    ['wikilink', 'see |Gar|', 'see [[Gar|'],
  ])('%s: %s → %s', (action, input, want) => {
    const [t, s, e] = sel(input)
    const out = apply(action, t, s, e)
    expect(show(out.text, out.start, out.end)).toBe(want)
  })

  it('accepts a selection made backwards', () => {
    expect(apply('bold', 'ab', 2, 0).text).toBe('**ab**')
  })
})
