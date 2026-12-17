// The PDF viewer's frame (decision 0037). pdf.js runs inside an iframe with
// sandbox="allow-scripts" and no allow-same-origin: an opaque origin with no
// access to the app, its bindings or its storage. pdf.js once had a flaw
// that ran script from a crafted PDF (CVE-2024-4367); here such script could
// reach nothing. The frame cannot load files from the app either, so the
// parent posts it pdf.js, its worker and the PDF's bytes; the frame imports
// them from blob URLs it makes itself.
//
// Android's WebView refuses to start a worker in this frame ("Refused to
// cross-origin redirects of the top-level worker script"). The frame waits
// for the worker's first message; when the worker fails instead, it imports
// the worker's code itself and pdf.js parses in the frame, still sandboxed.
//
// The sandbox refuses print(). To print (decision 0085) the parent posts
// { print: true }; the frame draws each page again, printWidth pixels
// across, and answers { printPages: Blob[] } (PNG), which the parent prints
// as images. A PDF that could not be read answers { printPages: [] }.
//
// Files' preview (decision 0105) drives the same frame: it posts
// { goto: n } to show page n, { zoom: z } to draw the pages z times the
// frame's width (1 = fit), and { thumbs: w } for each page drawn w pixels
// across, answered as { thumbs: Blob[] } (PNG, at most maxThumbs). The
// frame answers { page: n } when another page comes into view. The first
// message may carry bg, the page's background (a CSS colour).
import { t } from '../i18n.svelte'

/** maxPages is how many pages the frame draws. */
export const maxPages = 200

/** printWidth is how many pixels across a page is drawn for printing: about 240 dpi on A4. */
export const printWidth = 2000

/** maxThumbs is how many pages get a thumbnail. */
export const maxThumbs = 50

/** pdfFrame is the frame's document (srcdoc), with its texts in the apps' language. */
export const pdfFrame = () => `<!doctype html>
<html><head><meta charset="utf-8"><style>
html,body{margin:0;background:#525659}
canvas{display:block;width:calc((100% - 16px) * var(--zoom, 1));height:auto;margin:8px auto;box-shadow:0 1px 3px #0008;background:#fff}
p{color:#eee;font:14px system-ui,sans-serif;padding:0.5rem 1rem;margin:0}
</style></head><body><p id="s">Loading…</p><script type="module">
let started = false
let doc = null
let drawn = null
const say = (m) => parent.postMessage(m, '*')
addEventListener('message', async (ev) => {
  if (ev.source !== parent || !ev.data || !ev.data.print) return
  const pages = []
  try {
    await drawn
    const n = doc ? Math.min(doc.numPages, ${maxPages}) : 0
    for (let i = 1; i <= n; i++) {
      const p = await doc.getPage(i)
      const vp = p.getViewport({ scale: ${printWidth} / p.getViewport({ scale: 1 }).width })
      const c = document.createElement('canvas')
      c.width = Math.floor(vp.width)
      c.height = Math.floor(vp.height)
      await p.render({ canvasContext: c.getContext('2d'), viewport: vp }).promise
      pages.push(await new Promise((resolve) => c.toBlob(resolve, 'image/png')))
      c.width = c.height = 0
    }
  } catch {}
  say({ printPages: pages.filter(Boolean) })
})
addEventListener('message', async (ev) => {
  if (ev.source !== parent || !ev.data) return
  const m = ev.data
  if (typeof m.goto === 'number') {
    await drawn
    const c = document.querySelectorAll('canvas')[m.goto - 1]
    if (c) c.scrollIntoView({ block: 'start' })
  } else if (typeof m.zoom === 'number' && m.zoom >= 0.25 && m.zoom <= 4) {
    const at = current()
    document.body.style.setProperty('--zoom', String(m.zoom))
    const c = document.querySelectorAll('canvas')[at - 1]
    if (c) c.scrollIntoView({ block: 'start' })
  } else if (typeof m.thumbs === 'number') {
    const out = []
    try {
      await drawn
      const n = doc ? Math.min(doc.numPages, ${maxThumbs}) : 0
      for (let i = 1; i <= n; i++) {
        const p = await doc.getPage(i)
        const vp = p.getViewport({ scale: Math.min(400, Math.max(40, m.thumbs)) / p.getViewport({ scale: 1 }).width })
        const c = document.createElement('canvas')
        c.width = Math.floor(vp.width)
        c.height = Math.floor(vp.height)
        await p.render({ canvasContext: c.getContext('2d'), viewport: vp }).promise
        out.push(await new Promise((resolve) => c.toBlob(resolve, 'image/png')))
        c.width = c.height = 0
      }
    } catch {}
    say({ thumbs: out.filter(Boolean) })
  }
})
// The page at the top of the view: the last one whose top is above the middle.
function current() {
  let at = 1
  document.querySelectorAll('canvas').forEach((c, i) => {
    if (c.getBoundingClientRect().top < innerHeight / 2) at = i + 1
  })
  return at
}
let shown = 1
addEventListener('scroll', () => {
  const at = current()
  if (at !== shown) say({ page: (shown = at) })
}, { passive: true })
addEventListener('message', (ev) => {
  if (started || ev.source !== parent || !ev.data || !ev.data.lib) return
  if (typeof ev.data.bg === 'string' && /^(#[0-9a-fA-F]{3,8}|rgba?\\([0-9., ]+\\))$/.test(ev.data.bg)) document.body.style.background = ev.data.bg
  drawn = draw(ev.data)
})
async function draw(msg) {
  started = true
  const { lib, worker, data, page } = msg
  const s = document.getElementById('s')
  try {
    const url = (src) => URL.createObjectURL(new Blob([src], { type: 'text/javascript' }))
    const pdfjs = await import(url(lib))
    const workerURL = url(worker)
    const port = await new Promise((resolve) => {
      let w
      try {
        w = new Worker(workerURL, { type: 'module' })
      } catch {
        return resolve(null)
      }
      const fail = () => (w.terminate(), resolve(null))
      const timer = setTimeout(fail, 5000)
      w.addEventListener('message', () => (clearTimeout(timer), resolve(w)), { once: true }) // pdf.js's "ready"
      w.addEventListener('error', () => (clearTimeout(timer), fail()), { once: true })
    })
    if (port) pdfjs.GlobalWorkerOptions.workerPort = port
    else await import(workerURL) // sets globalThis.pdfjsWorker: pdf.js then runs here, without a worker
    doc = await pdfjs.getDocument({ data, isEvalSupported: false }).promise
    say({ pages: doc.numPages })
    s.remove()
    const n = Math.min(doc.numPages, ${maxPages})
    // CSS fits each page to the frame's width, whatever it is now or later;
    // the width measured here only sets how sharp the pages are drawn (a
    // frame not laid out yet measures 0), up to 2400 pixels across.
    const across = Math.min(2400, Math.max(800, document.documentElement.clientWidth - 16) * devicePixelRatio)
    for (let i = 1; i <= n; i++) {
      const p = await doc.getPage(i)
      const vp = p.getViewport({ scale: across / p.getViewport({ scale: 1 }).width })
      const c = document.createElement('canvas')
      c.width = Math.floor(vp.width)
      c.height = Math.floor(vp.height)
      document.body.append(c)
      await p.render({ canvasContext: c.getContext('2d'), viewport: vp }).promise
      if (i === page) c.scrollIntoView()
    }
    if (doc.numPages > n) {
      const more = document.createElement('p')
      more.textContent = ${JSON.stringify(t('embed.pdf.more'))}.replace('{n}', n).replace('{total}', doc.numPages)
      document.body.append(more)
    }
  } catch (e) {
    s.textContent = ${JSON.stringify(t('embed.pdf.failed'))}.replace('{error}', (e && e.message) || e)
    doc = null
    say({ error: String((e && e.message) || e) })
  }
}
say({ ready: true })
</script></body></html>`
