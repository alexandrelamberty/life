import { describe, expect, it } from 'vitest'
import { droppedFolder, folderType, movedPath, overFolder, startFolder } from './folderdrag'

/** drag is a drag event with a store of its own. */
function drag(data: Record<string, string> = {}) {
  let prevented = false
  const e = {
    dataTransfer: {
      get types() {
        return Object.keys(data)
      },
      getData: (k: string) => data[k] ?? '',
      setData: (k: string, v: string) => void (data[k] = v),
      dropEffect: 'none',
      effectAllowed: 'all',
    },
    preventDefault: () => (prevented = true),
  }
  return { e: e as unknown as DragEvent, taken: () => prevented }
}

describe('a folder dragged', () => {
  it.each([
    ['onto another', 'Tech / Go', 'News', 'News / Go'],
    ['to the top', 'Tech / Go', '', 'Go'],
    ['onto its own', 'Tech / Go', 'tech', null],
    ['onto itself', 'Tech', 'Tech', null],
    ['below itself', 'Tech', 'Tech / Go', null],
    ['onto one whose name starts the same', 'Tech', 'Technology', 'Technology / Tech'],
  ])('%s', (_, from, onto, to) => {
    const { e, taken } = drag()
    startFolder(e, 'feed', from)
    expect(overFolder(e, 'feed', onto)).toBe(to !== null)
    expect(taken()).toBe(to !== null)
    expect(droppedFolder(e, 'feed', onto)).toEqual(to === null ? null : { from, to })
  })

  it('is taken by its own kind only', () => {
    const { e, taken } = drag()
    startFolder(e, 'feed', 'Tech')
    expect(overFolder(e, 'bookmark', 'News')).toBe(false)
    expect(droppedFolder(e, 'bookmark', 'News')).toBeNull()
    expect(taken()).toBe(false)
    expect(folderType('feed')).not.toBe(folderType('bookmark'))
  })
})

describe('movedPath', () => {
  it.each([
    ['Tech', 'News / Tech'],
    ['tech / Go', 'News / Tech / Go'],
    ['Technology', 'Technology'],
    ['', ''],
  ])('%s → %s', (path, want) => expect(movedPath(path, 'Tech', 'News / Tech')).toBe(want))
})
