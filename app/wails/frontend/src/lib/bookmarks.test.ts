import { beforeEach, describe, expect, it } from 'vitest'
import {
  bookmarksHref,
  bookmarksPane,
  bookmarksPlace,
  bookmarksRedirect,
  countSorted,
  crumbPaths,
  dayKey,
  faviconHost,
  folderCrumbs,
  folderPath,
  folderRows,
  isLiftedRoot,
  isRoot,
  liftRoots,
  looksLikeURL,
  origin,
  readLayout,
  readSwitch,
  writeSwitch,
  rootOf,
  select,
  shownFolders,
  sharedURL,
  siteLabel,
  topFolder,
  sortedToday,
  triageHref,
  undoExprs,
  writeLayout,
} from './bookmarks'
import { setLibraryView } from './libraryview.svelte'

describe('faviconHost', () => {
  it.each([
    ['https://Go.dev/doc', 'go.dev'],
    ['http://localhost:8080/x', 'localhost:8080'],
    ['javascript:alert(1)', ''],
    ['file:///tmp/a.html', ''],
    ['not a url', ''],
  ])('%s', (u, want) => expect(faviconHost(u)).toBe(want))
})

describe('siteLabel', () => {
  it.each([
    ['https://www.go.dev/doc/', 'go.dev/doc'],
    ['https://go.dev/', 'go.dev'],
    ['https://go.dev/search?q=x', 'go.dev/search?q=x'],
    ['javascript:void(0)', 'javascript:void(0)'],
  ])('%s', (u, want) => expect(siteLabel(u)).toBe(want))
})

describe('looksLikeURL', () => {
  it.each([
    ['https://go.dev', true],
    ['go.dev/doc', true],
    [' https://go.dev/x ', true],
    ['hello world', false],
    ['1.2.3', false],
    ['word', false],
    ['http://localhost', false],
  ])('%s', (s, want) => expect(looksLikeURL(s)).toBe(want))
})

describe('sharedURL', () => {
  it.each([
    ['https://go.dev/doc', 'https://go.dev/doc'],
    ['The Go blog https://go.dev/blog/ via the app', 'https://go.dev/blog/'],
    ['Read this: https://example.com/a?b=1.', 'https://example.com/a?b=1'],
    ['(https://example.com/x)', 'https://example.com/x'],
    ['go.dev', 'go.dev'],
    ['just some words', ''],
  ])('%s', (s, want) => expect(sharedURL(s)).toBe(want))
})

describe('bookmarksPlace and bookmarksHref', () => {
  const place = (qs: string) => bookmarksPlace(Object.fromEntries(new URLSearchParams(qs)))
  it('defaults', () => {
    expect(place('')).toEqual({
      view: 'all', folder: '', exact: false, tag: '', site: '', status: '', added: '', q: '', sort: 'folder', desc: false, open: '', notebook: '',
    })
  })
  it.each([
    ['view=broken', { view: 'broken', sort: 'folder' }],
    ['view=week', { view: 'week', sort: 'added', desc: true }],
    ['view=unsorted', { view: 'unsorted', sort: 'added', desc: false }],
    ['view=nope', { view: 'all' }],
    ['folder=Toolbar / AI&view=later', { view: 'all', folder: 'Toolbar / AI', exact: false }],
    ['folder=Toolbar&sub=0', { folder: 'Toolbar', exact: true }],
    ['sub=0', { exact: false }],
    ['status=archived', { view: 'archived', status: '' }],
    ['status=reading&added=month&sort=link&desc=1', { status: 'reading', added: 'month', sort: 'link', desc: true }],
    ['status=bogus&added=decade&sort=bogus', { status: '', added: '', sort: 'folder' }],
    ['view=week&desc=0', { desc: false }],
  ])('%s', (qs, want) => expect(place(qs)).toMatchObject(want))

  it.each([
    [{}, '#/bookmarks'],
    [{ view: 'all' as const }, '#/bookmarks'],
    [{ view: 'broken' as const }, '#/bookmarks?view=broken'],
    [{ view: 'archived' as const, status: 'read' }, '#/bookmarks?status=archived'],
    [{ folder: 'Toolbar / AI', view: 'later' as const, exact: true }, '#/bookmarks?folder=Toolbar+%2F+AI&sub=0'],
    [{ view: 'week' as const, sort: 'added' as const, desc: true }, '#/bookmarks?view=week'],
    [{ view: 'week' as const, sort: 'added' as const, desc: false }, '#/bookmarks?view=week&desc=0'],
    [{ sort: 'folder' as const, desc: false }, '#/bookmarks'],
    [{ sort: 'title' as const, desc: true, tag: 'ai', site: 'go.dev', q: 'x y', open: 'ID' }, '#/bookmarks?tag=ai&site=go.dev&q=x+y&sort=title&desc=1&open=ID'],
  ])('href %j', (p, want) => expect(bookmarksHref(p)).toBe(want))

  it('round trips', () => {
    for (const qs of ['view=week&q=go', 'folder=A+%2F+B&sub=0&tag=x&sort=site&desc=1', 'status=archived&sort=title', 'status=later&added=year&open=X&notebook=work']) {
      const p = place(qs)
      expect(place(bookmarksHref(p).split('?')[1] ?? '')).toEqual(p)
    }
  })
})

describe('triageHref', () => {
  it.each([
    [{}, '#/bookmarks/triage'],
    [{ id: 'X' }, '#/bookmarks/triage?id=X'],
    [{ mode: 'batch' as const, id: 'X' }, '#/bookmarks/triage?mode=batch'],
  ])('%j', (p, want) => expect(triageHref(p)).toBe(want))
})

describe('bookmarksRedirect', () => {
  const r = (params: string[], query: Record<string, string> = {}) => ({ name: 'items', params, query })
  it.each([
    [r(['bookmark']), '#/bookmarks'],
    [r(['bookmark'], { add: 'https://go.dev' }), '#/bookmarks?add=https%3A%2F%2Fgo.dev'],
    [r(['bookmark'], { add: '' }), '#/bookmarks?add='],
    [r(['bookmark'], { notebook: 'work', tag: 'x' }), '#/bookmarks?notebook=work'],
    [r(['bookmark'], { id: 'X' }), null],
    [r(['bookmark'], { edit: 'D' }), null],
    [r(['note']), null],
    [{ name: 'feeds', params: [], query: {} }, null],
  ])('%j', (route, want) => expect(bookmarksRedirect(route)).toBe(want))
})

describe('bookmarksPane', () => {
  it.each([
    [[], {}, 'side'],
    [[], { add: 'x' }, 'side'],
    [[], { view: 'later' }, 'list'],
    [[], { folder: 'A' }, 'list'],
    [['triage'], {}, 'triage'],
  ])('%j %j', (params, q, want) => expect(bookmarksPane(params, q)).toBe(want))
})

describe('layout', () => {
  it('reads and writes', () => {
    const m = new Map<string, string>()
    const store = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) }
    expect(readLayout(store)).toBe('list')
    writeLayout('cards', store)
    expect(readLayout(store)).toBe('cards')
    m.set('life.bookmarks.layout', 'bogus')
    expect(readLayout(store)).toBe('list')
    expect(readLayout(null)).toBe('list')
  })
})

describe('select', () => {
  const order = ['a', 'b', 'c', 'd', 'e']
  it.each([
    [[], '', 'b', 'one', ['b']],
    [['b'], 'b', 'b', 'one', []],
    [['a', 'b'], 'a', 'b', 'one', ['b']],
    [['a'], 'a', 'c', 'toggle', ['a', 'c']],
    [['a', 'c'], 'a', 'c', 'toggle', ['a']],
    [['b'], 'b', 'd', 'range', ['b', 'c', 'd']],
    [['d'], 'd', 'b', 'range', ['d', 'b', 'c']],
    [['a'], 'gone', 'c', 'range', ['a', 'c']],
  ] as [string[], string, string, 'one' | 'toggle' | 'range', string[]][])('%j anchor %s click %s %s', (sel, anchor, id, how, want) =>
    expect(select(order, sel, anchor, id, how)).toEqual(want),
  )
})

// The defaults: every root shown is lifted, Mobile is hidden.
const view = (root_folders = false, hidden = ['Mobile']) => setLibraryView({ root_folders, hidden })
beforeEach(() => view())

describe('rootOf', () => {
  it.each([
    ['Toolbar / AI', 'Toolbar'],
    ['menu', 'Menu'],
    ['Mobile / x', 'Mobile'],
    ['Recipes', ''],
    ['', ''],
  ])('%s', (c, want) => expect(rootOf(c)).toBe(want))
})

describe('folderCrumbs', () => {
  it.each([
    ['Toolbar / AI / Agents', ['AI', 'Agents']],
    ['toolbar / AI', ['AI']],
    ['Toolbar', ['Toolbar']],
    ['Menu / Home', ['Home']],
    ['', []],
    ['Other', ['Other']],
    ['Recipes / Cakes', ['Recipes', 'Cakes']],
  ])('%s', (c, want) => expect(folderCrumbs(c)).toEqual(want))
  it('keeps the roots shown as folders', () => {
    view(true, [])
    expect(folderCrumbs('Toolbar / AI')).toEqual(['Toolbar', 'AI'])
    expect(isLiftedRoot('Toolbar')).toBe(false)
  })
})

describe('a folder dragged', () => {
  it.each([
    ['Toolbar', true, 'Toolbar'],
    ['menu', true, 'Menu'],
    ['Toolbar / AI', false, 'Toolbar'],
    ['Recipes', false, ''],
    ['Recipes / Cakes', false, ''],
  ])('%s: a root %s, top level %s', (c, root, top) => {
    expect(isRoot(c)).toBe(root)
    expect(topFolder(c)).toBe(top)
  })
  it('has the real top level when the roots show as folders', () => {
    view(true, [])
    expect(topFolder('Toolbar / AI')).toBe('')
  })
})

describe('folderRows', () => {
  type Node = { name: string; path: string; total: number; children: Node[] | null }
  const tree: Node[] = [{ name: 'AI', path: 'Toolbar / AI', total: 3, children: [{ name: 'Agents', path: 'Toolbar / AI / Agents', total: 1, children: null }] }, { name: 'Dev', path: 'Dev', total: 2, children: [] }]
  const show = (folded: boolean) => folderRows(tree, () => folded).map((r) => [r.key, r.depth, r.parent, r.open, r.total])
  it('open', () => expect(show(false)).toEqual([['c:toolbar / ai', 0, true, true, 3], ['c:toolbar / ai / agents', 1, false, false, 1], ['c:dev', 0, false, false, 2]]))
  it('folded', () => expect(show(true)).toEqual([['c:toolbar / ai', 0, true, false, 3], ['c:dev', 0, false, false, 2]]))
})

describe('crumbPaths', () => {
  it('links each level shown to its full category', () => {
    expect(crumbPaths('Toolbar / AI / Agents')).toEqual([
      { name: 'AI', path: 'Toolbar / AI' },
      { name: 'Agents', path: 'Toolbar / AI / Agents' },
    ])
    expect(crumbPaths('Menu / Home')).toEqual([{ name: 'Home', path: 'Menu / Home' }])
  })
})

describe('folderPath', () => {
  const known = ['Toolbar', 'Toolbar / AI', 'Toolbar / AI / Agents', 'Menu', 'Menu / Home', 'Recipes', 'Mobile / Read']
  it.each([
    ['AI / Agents', 'Toolbar / AI / Agents'],
    ['ai', 'Toolbar / AI'],
    ['Home', 'Menu / Home'],
    ['Menu / Home', 'Menu / Home'],
    ['Recipes', 'Recipes'],
    ['Toolbar', 'Toolbar'],
    ['Toolbar / AI', 'Toolbar / AI'],
    ['New / Place', 'Toolbar / New / Place'],
    ['Read', 'Toolbar / Read'],
    ['  ', ''],
  ])('%s', (typed, want) => expect(folderPath(typed, known)).toBe(want))
  it('keeps a new folder as typed without a lifted root', () => {
    expect(folderPath('New', ['Recipes'])).toBe('New')
    view(true, [])
    expect(folderPath('New', known)).toBe('New')
    expect(folderPath('AI', known)).toBe('AI')
  })
  it('puts a new folder under the first lifted root there is', () => {
    expect(folderPath('New', ['Menu / Home'])).toBe('Menu / New')
  })
  it('lists the folders as shown, each once, without the hidden roots', () => {
    expect(shownFolders(known)).toEqual(['Toolbar', 'AI', 'AI / Agents', 'Menu', 'Home', 'Recipes'])
  })
})

describe('liftRoots', () => {
  type Node = { name: string; path: string; count: number; total: number; children: Node[] }
  const node = (path: string, count: number, children: Node[] = []): Node => ({
    name: path.split(' / ').pop() ?? '',
    path,
    count,
    total: count + children.reduce((n, c) => n + c.total, 0),
    children,
  })
  const paths = (t: { path: string }[]) => t.map((n) => n.path)
  it('puts the roots subfolders at the top and leaves Mobile out', () => {
    const tree = [
      node('Menu', 0, [node('Menu / Home', 1)]),
      node('Mobile', 0, [node('Mobile / Read', 1)]),
      node('Recipes', 2),
      node('Toolbar', 0, [node('Toolbar / Dev', 2), node('Toolbar / AI', 3)]),
    ]
    expect(paths(liftRoots(tree))).toEqual(['Toolbar / AI', 'Toolbar / Dev', 'Menu / Home', 'Recipes'])
  })
  it('keeps a root for its own bookmarks, after the folders', () => {
    const tree = [node('Other', 1), node('Toolbar', 4, [node('Toolbar / Dev', 2)])]
    expect(liftRoots(tree).map((n) => [n.path, n.total, n.children?.length])).toEqual([
      ['Toolbar / Dev', 2, 0],
      ['Toolbar', 4, 0],
      ['Other', 1, 0],
    ])
  })
  it('tells apart two folders of one name', () => {
    const tree = [node('Menu', 0, [node('Menu / Dev', 1)]), node('Toolbar', 0, [node('Toolbar / Dev', 2), node('Toolbar / AI', 1)])]
    expect(liftRoots(tree).map((n) => [n.path, n.from])).toEqual([
      ['Toolbar / AI', undefined],
      ['Menu / Dev', 'Menu'],
      ['Toolbar / Dev', 'Toolbar'],
    ])
  })
  it('shows the roots as folders when asked, without the hidden ones', () => {
    view(true, ['Menu'])
    const tree = [node('Menu', 1), node('Mobile', 1), node('Toolbar', 0, [node('Toolbar / Dev', 2)])]
    expect(paths(liftRoots(tree))).toEqual(['Mobile', 'Toolbar'])
  })
  it('leaves a tree without roots alone', () => {
    const tree = [node('Recipes', 1)]
    expect(liftRoots(tree)).toBe(tree)
  })
})

describe('undoExprs', () => {
  const before = { id: 'X', category: 'Other', read_status: '', archived: false, tags: ['ai'] }
  it('restores the folder, read state and archived flag', () =>
    expect(undoExprs(before)).toEqual(['category=Other', 'read_status=', 'archived=false']))
  it('takes off only the tags the action added', () =>
    expect(undoExprs(before, ['ai', 'models', 'datasets'])).toEqual(['category=Other', 'read_status=', 'archived=false', 'tags-=models,datasets']))
})

describe('sorted today', () => {
  it('counts per local day', () => {
    const m = new Map<string, string>()
    const store = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) }
    const d1 = new Date(2026, 11, 18, 9)
    const d2 = new Date(2026, 11, 19, 9)
    expect(dayKey(d1)).toBe('2026-12-18')
    expect(sortedToday(d1, store)).toBe(0)
    expect(countSorted(d1, 3, store)).toBe(3)
    expect(countSorted(d1, -1, store)).toBe(2)
    expect(countSorted(d1, -5, store)).toBe(0)
    countSorted(d1, 4, store)
    expect(sortedToday(d1, store)).toBe(4)
    expect(sortedToday(d2, store)).toBe(0)
    expect(sortedToday(d1, null)).toBe(0)
  })
})

describe('origin', () => {
  it.each([
    ['import:firefox', { kind: 'import', browser: 'Firefox' }],
    ['import:brave', { kind: 'import', browser: 'Brave' }],
    ['import:netscape', { kind: 'import', browser: 'netscape' }],
    ['import:file', { kind: 'file', browser: '' }],
    ['share', { kind: 'share', browser: '' }],
    ['browser', { kind: 'browser', browser: '' }],
    ['feed', { kind: 'feed', browser: '' }],
    ['', { kind: '', browser: '' }],
    ['weird', { kind: '', browser: '' }],
  ])('%s', (via, want) => expect(origin(via)).toEqual(want))
})

describe('readSwitch', () => {
  const store = () => {
    const m = new Map<string, string>()
    return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) }
  }
  it('is on until turned off', () => {
    const s = store()
    expect(readSwitch('live', s)).toBe(true)
    writeSwitch('live', false, s)
    expect(readSwitch('live', s)).toBe(false)
    writeSwitch('live', true, s)
    expect(readSwitch('live', s)).toBe(true)
  })
  it('is on without storage', () => expect(readSwitch('live', null)).toBe(true))
})
