// Life bookmark sync (decision 0115): the parts of the extension that do
// not call the browser, shared by the background script, the popup and the
// tests. The extension reads the bookmark tree, sends it to Life's native
// messaging host (`life`), does the changes the host sends back, and says
// what became of each.
'use strict'

const LifeSync = (() => {
  const HOST = 'org.lifesuite.bookmarks'

  // The root folders by their IDs: Firefox's GUIDs, Chromium's numbers.
  const ROOT_IDS = {
    toolbar_____: 'toolbar',
    menu________: 'menu',
    unfiled_____: 'other',
    mobile______: 'mobile',
    1: 'toolbar',
    2: 'other',
    3: 'mobile',
  }
  const FOLDER_TYPES = { 'bookmarks-bar': 'toolbar', other: 'other', mobile: 'mobile' }

  /** rootKey is a top folder's key (toolbar, menu, other, mobile), or ''. */
  function rootKey(node) {
    return FOLDER_TYPES[node.folderType] || ROOT_IDS[node.id] || ''
  }

  /** flatten turns the tree (getTree's result) into the roots it has and its
   *  bookmarks, each with its folder path from the root's key; separators
   *  and folders are left out. */
  function flatten(tree) {
    const roots = {}
    const nodes = []
    const top = (tree && tree[0] && tree[0].children) || []
    for (const r of top) {
      const key = rootKey(r)
      if (!key || roots[key]) continue
      roots[key] = r.id
      walk(r.children || [], [key], nodes)
    }
    return { roots, nodes }
  }

  function walk(children, path, out) {
    for (const c of children) {
      if (c.type === 'separator') continue
      if (c.url !== undefined && c.type !== 'folder') {
        out.push({ id: c.id, title: c.title || '', url: c.url, path })
      } else if (c.children) {
        walk(c.children, path.concat(c.title || ''), out)
      }
    }
  }

  /** pathKey names a folder path in a cache. */
  function pathKey(path) {
    return JSON.stringify(path)
  }

  /** browserName is which browser this is, from what it says of itself. */
  function browserName(info) {
    if (info.firefox) return 'firefox'
    const brands = (info.brands || []).map((b) => b.brand)
    if (info.brave) return 'brave'
    if (brands.some((b) => /Edge/.test(b))) return 'edge'
    if (/Vivaldi/.test(info.userAgent || '')) return 'vivaldi'
    if (brands.some((b) => b === 'Google Chrome')) return 'chrome'
    if (brands.some((b) => b === 'Chromium')) return 'chromium'
    return 'chrome'
  }

  /** hostMissing says whether an error means the host is not installed. */
  function hostMissing(message) {
    return /not found|no such native application|specified native messaging host/i.test(message || '')
  }

  return { HOST, rootKey, flatten, pathKey, browserName, hostMissing }
})()

if (typeof module !== 'undefined') module.exports = LifeSync
