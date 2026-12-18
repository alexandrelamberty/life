// Life bookmark sync, the background script (decision 0115). It syncs when
// the browser starts, a few seconds after the bookmarks change, every five
// minutes (for changes made in Life), and when the popup asks. Each sync
// starts Life's host, sends it every bookmark, does the changes it sends
// back page by page, and keeps how it went for the popup.
/* global LifeSync */
'use strict'

if (typeof LifeSync === 'undefined') importScripts('sync.js') // Chromium's service worker

const api = globalThis.browser ?? globalThis.chrome
const ALARM = 'life-sync'
const QUIET_MS = 3000 // after the last bookmark change

let running = null // the sync in progress
let applying = false // our own changes: their events start no sync
let again = false // a change came during a sync
let timer = null

async function targetID() {
  const { target } = await api.storage.local.get('target')
  if (target) return target
  const id = crypto.randomUUID()
  await api.storage.local.set({ target: id })
  return id
}

async function identity() {
  const info = { userAgent: navigator.userAgent, brands: navigator.userAgentData?.brands, brave: !!navigator.brave }
  let label = ''
  if (api.runtime.getBrowserInfo) {
    const b = await api.runtime.getBrowserInfo()
    info.firefox = true
    label = `${b.name} ${b.version}`
  }
  const browser = LifeSync.browserName(info)
  if (!label) {
    const v = (navigator.userAgentData?.brands || []).find((b) => !/Not.?A.?Brand|Chromium/.test(b.brand))
    label = v ? `${v.brand} ${v.version}` : browser
  }
  return { browser, label }
}

/** setStatus keeps how a sync went, with when, for the popup. */
async function setStatus(s) {
  const status = { ...s, at: new Date().toISOString() }
  await api.storage.local.set({ status })
  return status
}

/** sync runs one sync; a call during one waits for it and runs another. */
function sync(reason) {
  if (running) {
    again = true
    return running
  }
  running = runSync(reason).finally(() => {
    running = null
    if (again) {
      again = false
      schedule()
    }
  })
  return running
}

async function runSync(reason) {
  const tree = await api.bookmarks.getTree()
  const { roots, nodes } = LifeSync.flatten(tree)
  const pathOf = new Map(nodes.map((n) => [n.id, n.path]))
  const [target, who] = await Promise.all([targetID(), identity()])
  const req = {
    type: 'sync',
    target,
    browser: who.browser,
    label: who.label,
    version: api.runtime.getManifest().version,
    roots: Object.keys(roots),
    nodes,
  }
  return new Promise((resolve) => {
    let port
    try {
      port = api.runtime.connectNative(LifeSync.HOST)
    } catch (e) {
      finish({ error: String(e.message || e) })
      return
    }
    const folders = new Map() // path key -> folder ID, made or found in this sync
    const emptied = new Set() // folders our moves and removals left
    let settled = false

    function finish(status) {
      if (settled) return
      settled = true
      try {
        port?.disconnect()
      } catch {}
      const s = { ...status, reason }
      if (status.error && LifeSync.hostMissing(status.error)) s.hostMissing = true
      setStatus(s).then(resolve)
    }

    port.onDisconnect.addListener(() => {
      const err = api.runtime.lastError?.message || port.error?.message
      finish({ error: err || 'Life closed the connection' })
    })
    port.onMessage.addListener(async (msg) => {
      try {
        if (msg.type === 'ops') {
          // One message per page: the host answers each with the next page.
          port.postMessage({ type: 'applied', results: await applyAll(msg.ops, roots, pathOf, folders, emptied) })
        } else if (msg.type === 'done') {
          await prune(emptied, roots)
          finish({ ok: !msg.error, stats: msg.stats, error: msg.error, held: msg.held, paused: msg.paused })
        } else if (msg.type === 'error') {
          finish({ error: msg.error })
        }
      } catch (e) {
        finish({ error: String(e.message || e) })
      }
    })
    port.postMessage(req)
  })
}

/** applyAll does a page of changes, one by one, and says how each went. */
async function applyAll(ops, roots, pathOf, folders, emptied) {
  applying = true
  const out = []
  try {
    for (const op of ops) {
      try {
        out.push({ n: op.n, ok: true, node: await apply(op, roots, pathOf, folders, emptied) })
      } catch (e) {
        out.push({ n: op.n, ok: false, error: String(e.message || e) })
      }
    }
  } finally {
    // Our changes' events arrive after the calls return.
    setTimeout(() => (applying = false), 500)
  }
  return out
}

async function apply(op, roots, pathOf, folders, emptied) {
  switch (op.do) {
    case 'create': {
      const parentId = await folder(op.path, roots, folders)
      const b = await api.bookmarks.create({ parentId, title: op.title || '', url: op.url })
      pathOf.set(b.id, op.path)
      return { id: b.id, title: b.title, url: b.url, path: op.path }
    }
    case 'update': {
      const [old] = await api.bookmarks.get(op.id)
      const change = {}
      if (op.title !== undefined && op.title !== old.title) change.title = op.title
      if (op.url !== undefined && op.url !== old.url) change.url = op.url
      let b = old
      if (Object.keys(change).length) b = await api.bookmarks.update(op.id, change)
      let path = pathOf.get(op.id)
      if (op.path) {
        const parentId = await folder(op.path, roots, folders)
        if (parentId !== old.parentId) {
          emptied.add(old.parentId)
          await api.bookmarks.move(op.id, { parentId })
        }
        path = op.path
        pathOf.set(op.id, path)
      }
      return { id: b.id, title: b.title, url: b.url, path }
    }
    case 'remove': {
      let old
      try {
        ;[old] = await api.bookmarks.get(op.id)
      } catch {
        return null // gone already
      }
      emptied.add(old.parentId)
      await api.bookmarks.remove(op.id)
      return null
    }
  }
  throw new Error(`unknown change ${op.do}`)
}

/** folder finds the folder of a path, making the folders it lacks. */
async function folder(path, roots, folders) {
  let id = roots[path[0]]
  if (!id) throw new Error(`no root folder ${path[0]}`)
  for (let i = 1; i < path.length; i++) {
    const key = LifeSync.pathKey(path.slice(0, i + 1))
    let next = folders.get(key)
    if (!next) {
      const children = await api.bookmarks.getChildren(id)
      const found = children.find((c) => c.url === undefined && c.type !== 'separator' && c.title === path[i])
      next = found ? found.id : (await api.bookmarks.create({ parentId: id, title: path[i] })).id
      folders.set(key, next)
    }
    id = next
  }
  return id
}

/** prune removes the folders our changes left empty, and the folders
 *  above them that became empty in turn; never a root, never a folder that
 *  still holds anything. */
async function prune(emptied, roots) {
  const keep = new Set(Object.values(roots))
  applying = true
  try {
    let todo = [...emptied]
    while (todo.length) {
      const next = []
      for (const id of todo) {
        if (!id || keep.has(id)) continue
        try {
          const [f] = await api.bookmarks.get(id)
          if ((await api.bookmarks.getChildren(id)).length) continue
          await api.bookmarks.remove(id)
          next.push(f.parentId)
        } catch {}
      }
      todo = next
    }
  } finally {
    setTimeout(() => (applying = false), 500)
  }
}

function schedule() {
  clearTimeout(timer)
  timer = setTimeout(() => sync('change'), QUIET_MS)
}

function changed() {
  if (!applying) schedule()
}

api.bookmarks.onCreated.addListener(changed)
api.bookmarks.onChanged.addListener(changed)
api.bookmarks.onMoved.addListener(changed)
api.bookmarks.onRemoved.addListener(changed)
api.bookmarks.onImportEnded?.addListener(changed)

api.alarms.onAlarm.addListener((a) => {
  if (a.name === ALARM) sync('timer')
})
api.runtime.onStartup.addListener(() => sync('start'))
api.runtime.onInstalled.addListener(() => {
  api.alarms.create(ALARM, { periodInMinutes: 5 })
  sync('install')
})
api.alarms.get(ALARM).then((a) => a || api.alarms.create(ALARM, { periodInMinutes: 5 }))

api.runtime.onMessage.addListener((msg, _sender, reply) => {
  if (msg?.type === 'sync-now') {
    sync('popup').then(reply)
    return true // the reply comes later
  }
  return false
})
