import { describe, expect, it } from 'vitest'
import { attachable, baseName, canMoveInto, movedTo, moveNotice, treeKey, countText, crumbs, fileEmbed, filesHref, filesPlace, joinPath, parentPath, quickShareFile, validFileName } from './files'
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

describe('moving files (decision 0086)', () => {
  it.each([
    ['a file into a folder', ['a.txt'], 'docs', true],
    ['up to the root', ['docs/a.txt'], '', true],
    ['a folder into a sibling', ['photos'], 'docs', true],
    ['a folder onto itself', ['docs'], 'docs', false],
    ['a folder below itself', ['docs'], 'docs/old', false],
    ['a name that starts the same is not below', ['doc'], 'docs', true],
    ['all there already', ['docs/a.txt', 'docs/b.txt'], 'docs', false],
    ['some there already', ['docs/a.txt', 'b.txt'], 'docs', true],
    ['the root', [''], 'docs', false],
    ['nothing', [], 'docs', false],
  ])('%s', (_, paths, to, want) => expect(canMoveInto(paths as string[], to as string)).toBe(want))

  it.each([
    ['moved', { moved: 3, there: 0, exists: [], failed: [] }, 'Moved 3 items to docs', false],
    ['one', { moved: 1, there: 1, exists: null, failed: null }, 'Moved 1 item to docs; 1 already there', false],
    ['there', { moved: 0, there: 2, exists: [], failed: [] }, 'Already in docs', false],
    ['exists', { moved: 0, there: 0, exists: ['b.txt'], failed: [] }, 'docs already has b.txt: not moved', true],
    ['failed', { moved: 1, there: 0, exists: [], failed: [{ path: 'x/c.txt', error: 'denied' }] }, 'Moved 1 item to docs; c.txt was not moved: denied', false],
    ['failed two', { moved: 0, there: 0, exists: [], failed: [{ path: 'a', error: 'e' }, { path: 'b', error: 'f' }] }, '2 were not moved: e', true],
  ])('notice: %s', (_, r, text, error) => expect(moveNotice(r, 'docs')).toEqual({ text, error }))
})

describe('movedTo: the folder shown after a move', () => {
  const moved = [{ path: 'new/a' }]
  it.each([
    ['the folder itself', 'old/a', 'new/a'],
    ['one below it', 'old/a/b', 'new/a/b'],
    ['another', 'old/ab', 'old/ab'],
    ['the root', '', ''],
  ])('%s', (_, path, want) => expect(movedTo(path, ['old/a'], 'new', moved)).toBe(want))
  it('stays when nothing moved', () => expect(movedTo('old/a', ['old/a'], 'new', [])).toBe('old/a'))
})
