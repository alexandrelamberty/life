import { describe, expect, it } from 'vitest'
import { attachable, baseName, treeKey, countText, crumbs, fileEmbed, filesHref, filesPlace, joinPath, parentPath, quickShareFile, validFileName } from './files'
import { parseRoute } from './route'

describe('files', () => {
  it('reads a route', () => {
    const r = parseRoute(filesHref('nas', 'my photos/2026', 'a b.jpg'))
    expect(r.name).toBe('files')
    expect(filesPlace(r.params, r.query)).toEqual({ share: 'nas', path: 'my photos/2026', file: 'a b.jpg' })
    expect(filesHref('nas')).toBe('#/files/nas')
    expect(filesHref('')).toBe('#/files')
    expect(filesPlace([], {})).toEqual({ share: '', path: '', file: '' })
    const q = parseRoute('#/quick-sharefile/nas/a%2Fb/c%23.txt')
    expect(quickShareFile(q.params)).toEqual({ share: 'nas', path: 'a/b/c#.txt' })
  })

  it('paths', () => {
    expect(joinPath('', 'a')).toBe('a')
    expect(joinPath('a', 'b')).toBe('a/b')
    expect(parentPath('a/b/c')).toBe('a/b')
    expect(parentPath('a')).toBe('')
    expect(baseName('a/b/c.txt')).toBe('c.txt')
    expect(baseName('c.txt')).toBe('c.txt')
    expect(crumbs('nas', 'a/b')).toEqual([
      { label: 'nas', path: '' },
      { label: 'a', path: 'a' },
      { label: 'b', path: 'a/b' },
    ])
    expect(crumbs('nas', '')).toEqual([{ label: 'nas', path: '' }])
  })

  it.each([
    ['report.pdf', true],
    ['  ', false],
    ['..', false],
    ['a/b', false],
    ['a\\b', false],
  ])('validFileName %s', (n, want) => expect(validFileName(n)).toBe(want))

  it('counts', () => {
    expect(countText([])).toBe('Empty')
    expect(countText([{ dir: true }, { dir: false }])).toBe('1 folder, 1 file')
    expect(countText([{ dir: true }, { dir: true }, { dir: false }, { dir: false }])).toBe('2 folders, 2 files')
  })

  it('embeds a file', () => {
    const e = fileEmbed('nas', { name: 'a.png', path: 'p/a.png', mime: 'image/png', size: 3, viewer: 'image', url: '/sharefile/nas/p/a.png' })
    expect(e).toEqual({
      kind: 'image',
      id: '',
      mime: 'image/png',
      args: {},
      name: 'a.png',
      size: 3,
      src: '/sharefile/nas/p/a.png',
      share: { share: 'nas', path: 'p/a.png' },
    })
  })

  it('keys tree folders by share and path', () => {
    expect(treeKey('nas', 'a/b')).not.toBe(treeKey('nas-a', 'b'))
    expect(treeKey('nas', '')).toBe('nas\0')
  })

  it('attaches to items only', () => {
    expect(attachable('note')).toBe(true)
    expect(attachable('event')).toBe(false)
  })
})
