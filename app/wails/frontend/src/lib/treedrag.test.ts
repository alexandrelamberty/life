import { describe, expect, it } from 'vitest'
import { draggedOver, folderMove, movedPath, startDrag } from './treedrag'

/** event is a drag event with a store of its own. */
function event(data: Record<string, string> = {}) {
  return {
    dataTransfer: {
      get types() {
        return Object.keys(data)
      },
      setData: (k: string, v: string) => void (data[k] = v),
      effectAllowed: 'all',
    },
  } as unknown as DragEvent
}

describe('folderMove', () => {
  it.each([
    ['onto another', 'Tech / Go', 'News', 'News / Go'],
    ['to the top', 'Tech / Go', '', 'Go'],
    ['onto its own', 'Tech / Go', 'tech', null],
    ['onto itself', 'Tech', 'Tech', null],
    ['below itself', 'Tech', 'Tech / Go', null],
    ['onto one whose name starts the same', 'Tech', 'Technology', 'Technology / Tech'],
  ])('%s', (_, from, onto, to) =>
    expect(folderMove({ kind: 'feed', ids: [], folder: from }, onto)).toEqual(to === null ? null : { from, to }),
  )
  it('items are no folder', () => expect(folderMove({ kind: 'feed', ids: ['a'] }, 'News')).toBeNull())
})

describe('draggedOver', () => {
  it('knows a drag startDrag began, and no other', () => {
    const e = event()
    const d = { kind: 'feed', ids: ['a'] }
    expect(draggedOver(e)).toBeNull()
    startDrag(e, d)
    expect(draggedOver(e)).toEqual(d)
    expect(draggedOver(event({ 'text/plain': 'x' }))).toBeNull()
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
