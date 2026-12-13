// Written by life site build (decision 0056); rebuilds replace this file.
// Draws the ```mermaid and ```dot blocks of a page (div.life-diagram),
// as Life's app does: each to SVG, shown as an <img>, so a diagram cannot
// run script in the page. mermaid.min.js and viz-global.js, next to this
// file, are loaded the first time a page needs them; nothing is fetched
// from elsewhere. Without script the source stays, as code.
;(() => {
  const me = document.currentScript
  const base = me ? me.src.replace(/[^/]*$/, '') : '/life/'
  const loaded = {}
  const load = (name) =>
    (loaded[name] ??= new Promise((ok, fail) => {
      const s = document.createElement('script')
      s.src = base + name
      s.onload = ok
      s.onerror = () => fail(new Error('could not load ' + name))
      document.head.append(s)
    }))

  // The root <svg> sized from its viewBox, as a data: URL.
  const url = (svg) => {
    const m = /<svg\b[^>]*>/i.exec(svg)
    if (m) {
      const vb = (/\sviewBox\s*=\s*["']([^"']*)["']/i.exec(m[0])?.[1] ?? '').trim().split(/[\s,]+/).map(Number)
      if (vb.length === 4 && vb[2] > 0 && vb[3] > 0) {
        const tag = m[0]
          .replace(/\s(width|height|style)\s*=\s*("[^"]*"|'[^']*')/gi, '')
          .replace(/^<svg\b/i, `<svg width="${Math.ceil(vb[2])}" height="${Math.ceil(vb[3])}"`)
        svg = svg.slice(0, m.index) + tag + svg.slice(m.index + m[0].length)
      }
    }
    return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg)
  }

  let ready = false
  let seq = 0
  const draw = {
    async mermaid(src) {
      await load('mermaid.min.js')
      if (!ready) {
        window.mermaid.initialize({ startOnLoad: false, securityLevel: 'strict', htmlLabels: false, flowchart: { htmlLabels: false } })
        ready = true
      }
      const id = 'life-mermaid-' + ++seq
      try {
        return (await window.mermaid.render(id, src)).svg
      } finally {
        document.getElementById(id)?.remove()
        document.getElementById('d' + id)?.remove()
      }
    },
    async dot(src) {
      await load('viz-global.js')
      const viz = await window.Viz.instance()
      const r = viz.render(src, { format: 'svg' })
      if (r.status !== 'success') throw new Error(r.errors.map((e) => e.message).join('\n'))
      return r.output
    },
  }

  for (const box of document.querySelectorAll('div.life-diagram[data-kind]')) {
    const pre = box.querySelector('pre')
    const fn = draw[box.dataset.kind]
    if (!pre || !fn) continue
    fn(pre.textContent)
      .then((svg) => {
        const img = document.createElement('img')
        img.className = 'life-diagram-image'
        img.alt = box.dataset.kind + ' diagram'
        img.style.maxWidth = '100%'
        img.style.height = 'auto'
        img.src = url(svg)
        pre.hidden = true
        box.append(img)
      })
      .catch((err) => {
        const p = document.createElement('p')
        p.className = 'life-diagram-error'
        p.textContent = String(err?.message ?? err).split('\n').slice(0, 6).join('\n')
        box.append(p)
      })
  }
})()
