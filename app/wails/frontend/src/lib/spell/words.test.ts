import { describe, expect, it } from 'vitest'
import { checkable, skipRanges, wordsIn } from './words'

const words = (text: string) => wordsIn(text, skipRanges(text)).map((w) => w.word)

describe('wordsIn', () => {
  it('finds the words of prose, with apostrophes inside', () => {
    expect(words("The quick fox don't jump; l'été arrive — c’est ça.")).toEqual([
      'The',
      'quick',
      'fox',
      "don't",
      'jump',
      "l'été",
      'arrive',
      'c’est',
      'ça',
    ])
  })

  it('gives the positions', () => {
    const t = 'one two'
    expect(wordsIn(t, skipRanges(t))).toEqual([
      { from: 0, to: 3, word: 'one' },
      { from: 4, to: 7, word: 'two' },
    ])
  })

  it('leaves out frontmatter, code, math and links', () => {
    const t = [
      '---',
      'title: Speling in teh title',
      '---',
      'Real wurds here.',
      '```go',
      'func mian() { retrun }',
      '```',
      'Use `fmtt.Println` and $\\alphaa + b$ or $$\\betta$$.',
      'See [[01JABCDEF]] and [the docs](https://exmaple.com/pth) or <https://foo.bar/baz>.',
      '{{< attachment "01JX" >}}',
      'Mail me@exmaple.org, visit www.exmaple.com, tagged #projetc and <span class="kls">ok</span>.',
      '[ref]: https://exmaple.com',
    ].join('\n')
    expect(words(t)).toEqual([
      'Real',
      'wurds',
      'here',
      'Use',
      'and',
      'or',
      'See',
      'and',
      'the',
      'docs',
      'or',
      'Mail',
      'visit',
      'tagged',
      'and',
      'ok',
    ])
  })

  it('reads a frontmatter only at the start, and an unclosed fence to the end', () => {
    expect(words('Text\n---\nwurd\n---\n')).toEqual(['Text', 'wurd'])
    expect(words('Before\n~~~\nnot cheked')).toEqual(['Before'])
  })

  it('leaves out names that look like code or files', () => {
    expect(words('Open main.go or config.toml, call parseJSON, use snake_case and v2 or 3rd; NASA and HTTP.')).toEqual([
      'Open',
      'or',
      'call',
      'use',
      'and',
      'or',
      'and',
    ])
  })

  it('returns the words of a part, from the start of a cut word', () => {
    const t = 'alpha beta gamma delta'
    expect(wordsIn(t, [], 8, 13).map((w) => w.word)).toEqual(['beta', 'gamma'])
  })
})

describe('checkable', () => {
  it.each([
    ['a', false],
    ['an', true],
    ['NASA', false],
    ['iPhone', false],
    ['Paris', true],
    ['x2', false],
    ["O'Neil", true],
  ])('%s → %s', (w, ok) => expect(checkable(w)).toBe(ok))
})
