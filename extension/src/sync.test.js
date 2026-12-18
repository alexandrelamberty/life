// node --test extension/src
const test = require('node:test')
const assert = require('node:assert')
const S = require('./sync.js')

test('flatten: Firefox tree', () => {
  const tree = [
    {
      id: 'root________',
      children: [
        { id: 'menu________', children: [{ id: 'm1', title: 'Recent', url: 'place:x', type: 'bookmark' }] },
        {
          id: 'toolbar_____',
          children: [
            { id: 'b1', title: 'Go', url: 'https://go.dev/', type: 'bookmark' },
            { id: 's1', type: 'separator', url: 'data:' },
            { id: 'f1', title: 'Dev', type: 'folder', children: [{ id: 'b2', title: '', url: 'https://svelte.dev/', type: 'bookmark' }] },
          ],
        },
        { id: 'unfiled_____', children: [] },
        { id: 'mobile______', children: [] },
        { id: 'tags________', children: [{ id: 't', title: 'go', children: [] }] },
      ],
    },
  ]
  const { roots, nodes } = S.flatten(tree)
  assert.deepStrictEqual(roots, { menu: 'menu________', toolbar: 'toolbar_____', other: 'unfiled_____', mobile: 'mobile______' })
  assert.deepStrictEqual(nodes, [
    { id: 'm1', title: 'Recent', url: 'place:x', path: ['menu'] },
    { id: 'b1', title: 'Go', url: 'https://go.dev/', path: ['toolbar'] },
    { id: 'b2', title: '', url: 'https://svelte.dev/', path: ['toolbar', 'Dev'] },
  ])
})

test('flatten: Chromium tree', () => {
  const tree = [
    {
      id: '0',
      children: [
        { id: '1', title: 'Bookmarks bar', folderType: 'bookmarks-bar', children: [{ id: '5', title: 'Dev', children: [{ id: '6', title: 'Go', url: 'https://go.dev/' }] }] },
        { id: '2', title: 'Other bookmarks', children: [] },
        { id: '3', title: 'Mobile bookmarks', children: [] },
      ],
    },
  ]
  const { roots, nodes } = S.flatten(tree)
  assert.deepStrictEqual(Object.keys(roots), ['toolbar', 'other', 'mobile'])
  assert.deepStrictEqual(nodes, [{ id: '6', title: 'Go', url: 'https://go.dev/', path: ['toolbar', 'Dev'] }])
})

test('browserName', () => {
  assert.strictEqual(S.browserName({ firefox: true }), 'firefox')
  assert.strictEqual(S.browserName({ brave: true, brands: [{ brand: 'Chromium' }] }), 'brave')
  assert.strictEqual(S.browserName({ brands: [{ brand: 'Microsoft Edge' }, { brand: 'Chromium' }] }), 'edge')
  assert.strictEqual(S.browserName({ brands: [{ brand: 'Google Chrome' }, { brand: 'Chromium' }] }), 'chrome')
  assert.strictEqual(S.browserName({ brands: [{ brand: 'Chromium' }], userAgent: 'Vivaldi/7' }), 'vivaldi')
  assert.strictEqual(S.browserName({ brands: [{ brand: 'Chromium' }] }), 'chromium')
})

test('hostMissing', () => {
  assert.ok(S.hostMissing('Specified native messaging host not found.'))
  assert.ok(S.hostMissing('No such native application org.lifesuite.bookmarks'))
  assert.ok(!S.hostMissing('database is locked'))
})
