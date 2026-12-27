import { describe, expect, it } from 'vitest'
import { canPopOut, canPrint, changedSpan, fileBase64, humanSize, inFileWindow, MAX_ATTACHMENT, placeRefs, toBase64, tooLarge } from './attach'

describe('placeRefs', () => {
  const r = '![a.png](attachment:01A)'
  it.each([
    ['empty doc', '', 0, [r], { from: 0, insert: r, cursor: r.length }],
    ['end of a line', 'text', 4, [r], { from: 4, insert: '\n' + r, cursor: 5 + r.length }],
    ['start of a line', 'text', 0, [r], { from: 0, insert: r + '\n', cursor: r.length }],
    ['mid line', 'ab', 1, [r], { from: 1, insert: '\n' + r + '\n', cursor: 2 + r.length }],
    ['empty line', 'a\n\nb', 2, [r], { from: 2, insert: r, cursor: 2 + r.length }],
    ['two refs', '', 0, [r, 'x'], { from: 0, insert: r + '\nx', cursor: r.length + 2 }],
  ])('%s', (_, doc, pos, refs, want) => {
    expect(placeRefs(doc, pos, refs)).toEqual(want)
  })
})

describe('changedSpan', () => {
  it.each([
    ['a removed line', 'a\n\nref\n\nb', 'a\n\nb', { from: 3, to: 8, insert: '' }],
    ['a replaced word', 'see [x](y) now', 'see x now', { from: 4, to: 10, insert: 'x' }],
    ['a repeated end', 'aaa', 'aa', { from: 2, to: 3, insert: '' }],
    ['all of it', 'ref', '', { from: 0, to: 3, insert: '' }],
    ['nothing', 'a', 'a', { from: 1, to: 1, insert: '' }],
  ])('%s', (_, a, b, want) => {
    const s = changedSpan(a, b)
    expect(s).toEqual(want)
    expect(a.slice(0, s.from) + s.insert + a.slice(s.to)).toBe(b)
  })
})

describe('toBase64', () => {
  it('encodes bytes', () => {
    expect(toBase64(new Uint8Array([0x89, 0x50, 0x4e, 0x47]))).toBe('iVBORw==')
    expect(toBase64(new Uint8Array())).toBe('')
  })
  it('handles more than one chunk', () => {
    const b = new Uint8Array(0x8000 * 2 + 3).map((_, i) => i % 256)
    expect(atob(toBase64(b)).length).toBe(b.length)
  })
})

describe('humanSize', () => {
  it.each([
    [0, '0 B'],
    [1023, '1,023 B'],
    [1536, '1.5 KB'],
    [5 << 20, '5 MB'],
    [2.5 * 2 ** 30, '2.5 GB'],
    [1.9 * 2 ** 40, '1.9 TB'],
  ])('%i', (n, want) => {
    expect(humanSize(n)).toBe(want)
  })
})

describe('tooLarge', () => {
  it('names files over the limit', () => {
    const files = [
      { name: 'ok', size: MAX_ATTACHMENT },
      { name: 'big', size: MAX_ATTACHMENT + 1 },
    ]
    expect(tooLarge(files)).toEqual(['big'])
  })
})

describe('canPopOut', () => {
  const base = { mobile: false, route: 'items', mime: 'application/pdf', name: 'plan.pdf' }
  const cases: [string, Partial<typeof base>, boolean][] = [
    ['a PDF on the desktop', {}, true],
    ['an image', { mime: 'image/png', name: 'a.png' }, true],
    ['a sheet by its extension', { mime: 'application/octet-stream', name: 'budget.xls' }, true],
    ['a text file', { mime: 'text/plain', name: 'notes.txt' }, true],
    ['not on the phone', { mobile: true }, false],
    ['not in the popped-out window', { route: 'quick-file' }, false],
    ['in the quick viewer', { route: 'quick-view' }, true],
    ['not an archive', { mime: 'application/zip', name: 'b.zip' }, false],
    ['not a file the app cannot show', { mime: 'application/octet-stream', name: 'disk.img' }, false],
  ]
  for (const [name, over, want] of cases) it(name, () => expect(canPopOut({ ...base, ...over })).toBe(want))
})

describe('file windows', () => {
  it('inFileWindow', () => {
    expect(inFileWindow('quick-file')).toBe(true)
    expect(inFileWindow('quick-sharefile')).toBe(true)
    expect(inFileWindow('quick-view')).toBe(false)
    expect(inFileWindow('items')).toBe(false)
  })
  it.each([
    ['pdf', true],
    ['image', true],
    ['sheet', true],
    ['doc', true],
    ['text', true],
    ['render', true],
    ['audio', false],
    ['video', false],
    ['model', false],
    ['file', false],
    ['', false],
  ])('canPrint(%s)', (kind, want) => expect(canPrint(kind)).toBe(want))
})

describe('fileBase64', () => {
  it('encodes a file as toBase64 does', async () => {
    const bytes = new Uint8Array(70000).map((_, i) => i % 251)
    expect(await fileBase64(new Blob([bytes]))).toBe(toBase64(bytes))
    expect(await fileBase64(new Blob([]))).toBe('')
  })
})
