import { describe, expect, it } from 'vitest'
import { cssLength, embedKey, fence, flag, languageOf, positive, readEmbed, seconds, shortcode, shortcodeTrigger } from './embed'

const ID = '01ARZ3NDEKTSV4RRFFQ69G5FA1'

function el(data: Record<string, string>, text = 'song.mp3') {
  return { dataset: data, textContent: text }
}

describe('readEmbed', () => {
  it('reads a placeholder', () => {
    expect(readEmbed(el({ kind: 'audio', id: ID, mime: 'audio/mpeg', args: 'loop=&start=1%3A30', size: '4200000' }))).toEqual({
      kind: 'audio',
      id: ID,
      mime: 'audio/mpeg',
      args: { loop: '', start: '1:30' },
      name: 'song.mp3',
      size: 4200000,
      src: '/attachment/' + ID,
    })
  })
  it('reads no size as 0', () => {
    expect(readEmbed(el({ kind: 'pdf', id: ID, size: '12px' }))?.size).toBe(0)
  })
  it.each([
    ['no kind', { id: ID }],
    ['bad kind', { kind: 'Audio"', id: ID }],
    ['no id', { kind: 'audio' }],
    ['bad id', { kind: 'audio', id: '../etc/passwd' }],
  ])('refuses %s', (_, data) => {
    expect(readEmbed(el(data))).toBeNull()
  })
  it('falls back to the ID for a name', () => {
    expect(readEmbed(el({ kind: 'pdf', id: ID }, '  '))?.name).toBe(ID)
  })
})

describe('embedKey', () => {
  it('differs by arguments and position', () => {
    const e = readEmbed(el({ kind: 'audio', id: ID, args: 'start=1' }))!
    expect(embedKey(e, 0)).not.toBe(embedKey({ ...e, args: { start: '2' } }, 0))
    expect(embedKey(e, 0)).not.toBe(embedKey(e, 1))
    expect(embedKey(e, 0)).toBe(embedKey({ ...e }, 0))
  })
})

describe('flag', () => {
  it.each([
    [{ loop: '' }, true],
    [{ loop: 'true' }, true],
    [{ loop: 'YES' }, true],
    [{ loop: '1' }, true],
    [{ loop: 'false' }, false],
    [{ loop: '0' }, false],
    [{}, false],
  ])('%j', (args, want) => {
    expect(flag(args, 'loop')).toBe(want)
  })
})

describe('cssLength', () => {
  it.each([
    ['60%', '60%'],
    ['400', '400px'],
    ['40rem', '40rem'],
    ['12.5em', '12.5em'],
    [' 50vh ', '50vh'],
    ['calc(100% - 1px)', undefined],
    ['10px;color:red', undefined],
    ['-5px', undefined],
    ['', undefined],
    [undefined, undefined],
  ])('%j', (v, want) => {
    expect(cssLength(v)).toBe(want)
  })
})

describe('seconds', () => {
  it.each([
    ['90', 90],
    ['1.5', 1.5],
    ['1:30', 90],
    ['1:02:03', 3723],
    ['1m30s', 90],
    ['2h', 7200],
    ['45s', 45],
    ['', undefined],
    ['abc', undefined],
    ['1:3:4:5', undefined],
    [undefined, undefined],
  ])('%j', (v, want) => {
    expect(seconds(v)).toBe(want)
  })
})

describe('positive', () => {
  it.each([
    ['3', 3],
    ['0', undefined],
    ['-1', undefined],
    ['2.5', undefined],
    ['99999999', undefined],
    [undefined, undefined],
  ])('%j', (v, want) => {
    expect(positive(v)).toBe(want)
  })
})

describe('fence', () => {
  it('fences text, longer than its backtick runs', () => {
    expect(fence('a\n', 'go')).toBe('```go\na\n```\n')
    expect(fence('x ```` y', '')).toBe('`````\nx ```` y\n`````\n')
  })
  it('keeps only safe language characters', () => {
    expect(fence('a', 'go\n<script>')).toBe('```goscript\na\n```\n')
  })
})

describe('languageOf', () => {
  it.each([
    ['main.go', 'go'],
    ['Script.PY', 'python'],
    ['Dockerfile', 'docker'],
    ['notes.txt', ''],
    ['README', ''],
  ])('%s', (name, want) => {
    expect(languageOf(name)).toBe(want)
  })
})

describe('shortcodeTrigger', () => {
  it.each([
    ['{{<', 10, { from: 10, query: '' }],
    ['{{< ', 0, { from: 0, query: '' }],
    ['{{< aud', 0, { from: 0, query: 'aud' }],
    ['   {{<song.mp', 5, { from: 8, query: 'song.mp' }],
    ['text {{<', 0, null],
    ['    {{<', 0, null],
    ['{{< audio 01', 0, null],
    ['{{', 0, null],
  ])('%j', (before, from, want) => {
    expect(shortcodeTrigger(before, from)).toEqual(want)
  })
  it('writes the shortcode', () => {
    expect(shortcode('X')).toBe('{{< attachment X >}}')
  })
})
