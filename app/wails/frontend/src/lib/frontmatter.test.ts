import { describe, expect, it } from 'vitest'
import { join, scalar, setTitle, split, titleOf } from './frontmatter'

const meta = '---\nid: X\ntype: note\ntitle: Hello\ntags: []\n---\n'

describe('split', () => {
  it.each([
    ['item', meta + '# Body\n', meta, '# Body\n'],
    ['empty body', meta, meta, ''],
    ['empty body, no final newline', '---\ntitle: a\n---', '---\ntitle: a\n---', ''],
    ['--- in the body', meta + 'a\n\n---\n\nb\n', meta, 'a\n\n---\n\nb\n'],
    ['CRLF', '---\r\ntitle: a\r\n---\r\nbody\r\n', '---\r\ntitle: a\r\n---\r\n', 'body\r\n'],
    ['no frontmatter', '# Just text\n', '', '# Just text\n'],
    ['not closed (half typed)', '---\ntitle: a\nbody\n', '', '---\ntitle: a\nbody\n'],
    ['--- not at the start', 'x\n---\ntitle: a\n---\n', '', 'x\n---\ntitle: a\n---\n'],
    ['---- is not a fence', '----\ntitle: a\n---\nb', '', '----\ntitle: a\n---\nb'],
    ['empty', '', '', ''],
  ])('%s', (_, text, wantMeta, wantBody) => {
    const p = split(text)
    expect(p).toEqual({ meta: wantMeta, body: wantBody })
    expect(join(p)).toBe(text)
  })
})

describe('titleOf', () => {
  it.each([
    ['plain', 'title: Hello world', 'Hello world'],
    ['single-quoted', "title: 'Ann: B'", 'Ann: B'],
    ['single-quoted with quote', "title: 'it''s'", "it's"],
    ['double-quoted', 'title: "a \\"b\\" #c"', 'a "b" #c'],
    ['empty string', 'title: ""', ''],
    ['null', 'title: null', ''],
    ['tilde', 'title: ~', ''],
    ['missing', 'type: note', ''],
    ['nested key is not the title', 'extra:\n  title: no', ''],
    ['CRLF', 'title: a\r\ntype: note', 'a'],
  ])('%s', (_, body, want) => {
    expect(titleOf('---\n' + body + '\n---\n')).toBe(want)
  })
})

describe('scalar', () => {
  it.each([
    ['Hello world', 'Hello world'],
    ['', '""'],
    ['yes', '"yes"'],
    ['No', '"No"'],
    ['null', '"null"'],
    ['12', '"12"'],
    ['1.5e3', '"1.5e3"'],
    ['0x1F', '"0x1F"'],
    ['2026 plans', '2026 plans'],
    ['Ann: B', '"Ann: B"'],
    ['a #b', '"a #b"'],
    ['- item', '"- item"'],
    ['[x]', '"[x]"'],
    ['"q"', '"\\"q\\""'],
    [' lead', '" lead"'],
    ['trail ', '"trail "'],
    ['ends:', '"ends:"'],
    ['été à Paris', 'été à Paris'],
    ['C#', 'C#'],
  ])('%j', (s, want) => {
    expect(scalar(s)).toBe(want)
  })
})

describe('setTitle', () => {
  it('changes only the title line', () => {
    expect(setTitle(meta, 'New: one')).toBe('---\nid: X\ntype: note\ntitle: "New: one"\ntags: []\n---\n')
  })
  it('keeps CRLF', () => {
    expect(setTitle('---\r\ntitle: a\r\ntype: note\r\n---\r\n', 'b')).toBe('---\r\ntitle: b\r\ntype: note\r\n---\r\n')
  })
  it('adds a missing title after the opening line', () => {
    expect(setTitle('---\ntype: note\n---\n', 'b')).toBe('---\ntitle: b\ntype: note\n---\n')
  })
  it('leaves a text without frontmatter alone', () => {
    expect(setTitle('', 'b')).toBe('')
  })
  it.each(['Hello', '', 'yes', 'Ann: B', "it's", ' spaced ', 'a "b" #c', '42', 'été'])('round-trips %j', (t) => {
    expect(titleOf(setTitle(meta, t))).toBe(t)
  })
})
