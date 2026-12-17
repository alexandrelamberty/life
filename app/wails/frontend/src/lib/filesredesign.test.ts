import { describe, expect, it } from 'vitest'
import { badgeText, family, isPinned, isSystemName, kindText, matches, nextSort, readSort, sortEntries, sortText, storageLevel, togglePin, totalSize } from './files'

const e = (name: string, o: Partial<{ dir: boolean; size: number; modified: string; mime: string }> = {}) => ({ name, dir: false, size: 0, modified: '', mime: '', ...o })

describe('files redesign (decisions 0104, 0105)', () => {
  it.each([
    ['#recycle', true],
    ['@eaDir', true],
    ['._DAV', true],
    ['.git', true],
    ['$RECYCLE.BIN', true],
    ['System Volume Information', true],
    ['Thumbs.db', true],
    ['insurance', false],
    ['2024', false],
    ['a.#b', false],
  ])('system name %s', (n, want) => {
    expect(isSystemName(n)).toBe(want)
  })

  it.each([
    ['policy.pdf', '', 'pdf', 'PDF'],
    ['scan.jpeg', 'image/jpeg', 'image', 'JPG'],
    ['summary.docx', '', 'word', 'DOC'],
    ['letter.odt', '', 'writer', 'ODT'],
    ['premiums.xlsx', '', 'sheet', 'XLS'],
    ['song.flac', 'audio/flac', 'audio', 'FLAC'],
    ['README', '', 'file', ''],
    ['.hidden', '', 'file', ''],
  ])('family and badge of %s', (name, mime, fam, badge) => {
    expect(family({ name, mime })).toBe(fam)
    expect(badgeText(name)).toBe(badge)
  })

  it('kind texts', () => {
    expect(family({ name: 'x', dir: true })).toBe('folder')
    expect(kindText({ name: 'x', dir: true })).toBe('Folder')
    expect(kindText({ name: 'a.pdf' })).toBe('PDF')
    expect(kindText({ name: 'a.jpg', mime: 'image/jpeg' })).toBe('JPEG image')
    expect(kindText({ name: 'a.docx' })).toBe('Word')
    expect(kindText({ name: 'a.odt' })).toBe('Writer')
    expect(kindText({ name: 'a.xlsx' })).toBe('Spreadsheet')
    expect(kindText({ name: 'a.bin' })).toBe('BIN file')
    expect(kindText({ name: 'README' })).toBe('File')
  })

  it('sorts with folders first', () => {
    const list = [
      e('b.pdf', { size: 10, modified: '2026-01-12T09:41:00Z' }),
      e('claims', { dir: true, modified: '2025-06-18T00:00:00Z' }),
      e('a10.txt', { size: 30, modified: '' }),
      e('a2.txt', { size: 30, modified: '2026-03-03T00:00:00Z' }),
      e('2024', { dir: true, modified: '2025-02-02T00:00:00Z' }),
    ]
    const names = (s: Parameters<typeof sortEntries>[1]) => sortEntries(list, s).map((x) => x.name)
    expect(names({ key: 'name', desc: false })).toEqual(['2024', 'claims', 'a2.txt', 'a10.txt', 'b.pdf'])
    expect(names({ key: 'name', desc: true })).toEqual(['claims', '2024', 'b.pdf', 'a10.txt', 'a2.txt'])
    expect(names({ key: 'size', desc: true })).toEqual(['2024', 'claims', 'a2.txt', 'a10.txt', 'b.pdf'])
    expect(names({ key: 'modified', desc: true })).toEqual(['claims', '2024', 'a2.txt', 'b.pdf', 'a10.txt'])
    expect(names({ key: 'modified', desc: false })).toEqual(['2024', 'claims', 'b.pdf', 'a2.txt', 'a10.txt'])
    expect(names({ key: 'kind', desc: false })).toEqual(['2024', 'claims', 'b.pdf', 'a2.txt', 'a10.txt'])
  })

  it('sort clicks and kept sorts', () => {
    expect(nextSort({ key: 'name', desc: false }, 'name')).toEqual({ key: 'name', desc: true })
    expect(nextSort({ key: 'name', desc: false }, 'modified')).toEqual({ key: 'modified', desc: true })
    expect(nextSort({ key: 'size', desc: true }, 'kind')).toEqual({ key: 'kind', desc: false })
    expect(readSort(sortText({ key: 'size', desc: true }))).toEqual({ key: 'size', desc: true })
    expect(readSort('nonsense')).toEqual({ key: 'name', desc: false })
    expect(readSort(null)).toEqual({ key: 'name', desc: false })
  })

  it('finds by name and tag', () => {
    const f = { name: 'Home insurance policy 2026.pdf', tags: ['insurance', 'house'] }
    expect(matches(f, 'policy 2026')).toBe(true)
    expect(matches(f, '#house')).toBe(true)
    expect(matches(f, 'HOUSE')).toBe(true)
    expect(matches(f, 'car')).toBe(false)
    expect(matches({ name: 'x', tags: null }, '')).toBe(true)
  })

  it('storage levels and sizes', () => {
    expect(storageLevel(1.9, 4)).toBe('ok')
    expect(storageLevel(2.8, 4)).toBe('warn')
    expect(storageLevel(3.7, 4)).toBe('full')
    expect(storageLevel(1, 0)).toBe('ok')
    expect(totalSize([e('a', { size: 5 }), e('d', { dir: true, size: 4096 }), e('b', { size: 7 })])).toBe(12)
  })

  it('pins', () => {
    let pins = togglePin([], 'nas', 'admin/insurance')
    expect(pins).toEqual([{ share: 'nas', path: 'admin/insurance' }])
    expect(isPinned(pins, 'nas', 'admin/insurance')).toBe(true)
    expect(isPinned(pins, 'disk', 'admin/insurance')).toBe(false)
    pins = togglePin(pins, 'nas', '')
    expect(pins.length).toBe(2)
    expect(togglePin(pins, 'nas', 'admin/insurance')).toEqual([{ share: 'nas', path: '' }])
  })
})
