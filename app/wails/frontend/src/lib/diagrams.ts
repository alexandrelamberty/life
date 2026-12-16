// Diagrams and math in rendered text (decision 0056). core/render frames
// ```mermaid and ```dot blocks in div.life-diagram[data-kind] around their
// highlighted source, and keeps TeX as text in .life-math; this module
// draws them, each library loaded the first time a body needs it.
//
// A diagram is drawn to SVG and shown as an <img> from a data: URL: an
// image cannot run script or reach the page, whatever the SVG holds, so a
// crafted diagram in a synced note can do no more than look wrong. Math is
// KaTeX's HTML, with trust off (no \href, \url, \htmlClass…).
import { t } from './i18n.svelte'

export type DiagramKind = 'mermaid' | 'dot'

/** LRU cache of drawn diagrams and typeset math, so the editor's preview does not redraw what did not change. */
class Cache<V> {
  private m = new Map<string, V>()
  constructor(private max: number) {}
  get(k: string): V | undefined {
    const v = this.m.get(k)
    if (v !== undefined) {
      this.m.delete(k)
      this.m.set(k, v)
    }
    return v
  }
  set(k: string, v: V) {
    this.m.delete(k)
    this.m.set(k, v)
    if (this.m.size > this.max) this.m.delete(this.m.keys().next().value as string)
  }
}

const drawn = new Cache<string>(64)
const typeset = new Cache<string>(512)

/**
 * sizeSVG gives the root <svg> explicit width and height from its viewBox
 * and drops its style (mermaid's max-width), so an <img> of it has the
 * diagram's own size; CSS keeps it within the text's width.
 */
export function sizeSVG(svg: string): string {
  const open = /<svg\b[^>]*>/i.exec(svg)
  if (!open) return svg
  const tag = open[0]
  const vb = /\sviewBox\s*=\s*["']([^"']*)["']/i.exec(tag)?.[1].trim().split(/[\s,]+/).map(Number) ?? []
  if (vb.length !== 4 || !(vb[2] > 0) || !(vb[3] > 0)) return svg
  const sized = tag
    .replace(/\s(width|height|style)\s*=\s*("[^"]*"|'[^']*')/gi, '')
    .replace(/^<svg\b/i, `<svg width="${Math.ceil(vb[2])}" height="${Math.ceil(vb[3])}"`)
  return svg.slice(0, open.index) + sized + svg.slice(open.index + tag.length)
}

/** svgURL is the SVG, sized, as a data: URL for an <img>. */
export function svgURL(svg: string): string {
  return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(sizeSVG(svg))
}

type Mermaid = (typeof import('mermaid'))['default']
let mermaidLib: Promise<Mermaid> | null = null
let mermaidTheme = ''
let seq = 0

async function drawMermaid(src: string, dark: boolean): Promise<string> {
  mermaidLib ??= import('mermaid').then((m) => m.default)
  const mermaid = await mermaidLib
  const theme = dark ? 'dark' : 'default'
  if (mermaidTheme !== theme) {
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: 'strict',
      theme,
      htmlLabels: false, // plain SVG text: an <img> shows no HTML labels
      flowchart: { htmlLabels: false },
      fontFamily: 'system-ui, sans-serif',
    })
    mermaidTheme = theme
  }
  const id = `life-mermaid-${++seq}`
  try {
    const { svg } = await mermaid.render(id, src)
    return svgURL(svg)
  } finally {
    document.getElementById(id)?.remove() // left behind when it fails
    document.getElementById('d' + id)?.remove()
  }
}

type Viz = Awaited<ReturnType<(typeof import('@viz-js/viz'))['instance']>>
let vizLib: Promise<Viz> | null = null

async function drawDot(src: string): Promise<string> {
  vizLib ??= import('@viz-js/viz').then((m) => m.instance())
  const viz = await vizLib
  const r = viz.render(src, { format: 'svg' })
  if (r.status !== 'success') throw new Error(r.errors.map((e) => e.message).join('\n') || t('err.diagram'))
  return svgURL(r.output)
}

/** draw returns a data: URL of the diagram's SVG; it throws the library's message when the source has an error. */
export async function draw(kind: DiagramKind, src: string, dark: boolean): Promise<string> {
  const key = `${kind}|${dark}|${src}`
  const hit = drawn.get(key)
  if (hit) return hit
  const url = kind === 'mermaid' ? await drawMermaid(src, dark) : await drawDot(src)
  drawn.set(key, url)
  return url
}

type Katex = (typeof import('katex'))['default']
let katexLib: Promise<Katex> | null = null

/** loadKatex loads KaTeX and its stylesheet (fonts included) once. */
function loadKatex(): Promise<Katex> {
  katexLib ??= Promise.all([import('katex'), import('katex/dist/katex.min.css')]).then(([k]) => k.default)
  return katexLib
}

/** typesetMath replaces the TeX of every .life-math under root with KaTeX's rendering; an error shows in red, in place. */
export async function typesetMath(root: HTMLElement): Promise<void> {
  const els = [...root.querySelectorAll<HTMLElement>('.life-math')]
  if (!els.length) return
  const katex = await loadKatex()
  for (const el of els) {
    if (!el.isConnected || el.dataset.tex !== undefined) continue
    const tex = el.textContent ?? ''
    const display = el.classList.contains('life-math-display')
    const key = `${display}|${tex}`
    let html = typeset.get(key)
    if (html === undefined) {
      html = katex.renderToString(tex, {
        displayMode: display,
        throwOnError: false,
        trust: false,
        strict: 'ignore',
        maxSize: 50,
        maxExpand: 1000,
      })
      typeset.set(key, html)
    }
    el.dataset.tex = tex
    el.title = tex
    el.innerHTML = html
  }
}
