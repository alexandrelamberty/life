// Helpers of Settings → Website (decision 0042): the section editor's
// checks, as site.toml's rules (core/site Config.Validate) say.
import { t } from './i18n.svelte'
import type { SiteSection } from './api'
import { sectionTypes } from './route'

const sectionName = /^[a-z0-9][a-z0-9_-]{0,63}$/

/** sameSections reports whether the edited sections equal the saved ones. */
export function sameSections(a: SiteSection[], b: SiteSection[]): boolean {
  const norm = (s: SiteSection[]) =>
    JSON.stringify(
      s.map((x) => [
        x.name.trim(),
        (x.title ?? '').trim(),
        [...(x.types ?? [])].sort(),
        [...(x.notebooks ?? [])].sort(),
        !!x.include_archived,
        !!x.no_menu,
        isPage(x) ? 'page' : 'items',
        x.port || 0,
      ]),
    )
  return norm(a) === norm(b)
}

/** isPage: a page section takes no items; its content is what you write. */
export function isPage(s: SiteSection): boolean {
  return s.kind === 'page'
}

/**
 * isHome is true for the section that, with a site per section, is the
 * main domain's site: the page section home, always first (decision 0052).
 */
export function isHome(s: SiteSection, i: number, domains: boolean): boolean {
  return domains && i === 0 && s.name === 'home'
}

/** previewPort is section i's preview server port with layout domains. */
export function previewPort(secs: SiteSection[], i: number): number {
  return secs[i].port || 1313 + i
}

/** sectionProblems lists what Save would refuse, in words. domains: every
 * section is a site of its own, on its own preview port. */
export function sectionProblems(secs: SiteSection[], domains = false): string[] {
  const out: string[] = []
  const seen = new Set<string>()
  const ports = new Map<number, string>()
  secs.forEach((s, i) => {
    const name = s.name.trim()
    const label = name ? t('site.quoted', { name }) : t('site.section_n', { n: i + 1 })
    if (!sectionName.test(name)) out.push(t('site.bad_path', { label }))
    else if (seen.has(name)) out.push(t('site.twice', { label }))
    seen.add(name)
    if (!isPage(s) && !s.types?.length && !s.notebooks?.length) out.push(t('site.choose_type', { label }))
    const port = s.port || 0
    if (port < 0 || port > 65535 || !Number.isInteger(port)) out.push(t('site.bad_port', { label }))
    else if (domains) {
      const p = previewPort(secs, i)
      const other = ports.get(p)
      if (other !== undefined) out.push(t('site.port_taken', { label, port: String(p), other }))
      ports.set(p, name)
    }
  })
  return out
}

/** toggle adds or removes v in a list that may be null. */
export function toggle(list: string[] | null | undefined, v: string, on: boolean): string[] {
  const l = (list ?? []).filter((x) => x !== v)
  return on ? [...l, v] : l
}

/** newSection is a section for the first type no section names yet. */
export function newSection(secs: SiteSection[]): SiteSection {
  const t = sectionTypes.find((t) => !secs.some((s) => s.types?.includes(t)))
  if (!t) return { name: `section-${secs.length + 1}`, title: '', kind: 'items', port: 0, types: [], notebooks: [], include_archived: false, no_menu: false }
  const name = sectionPlural(t)
  return { name, title: name[0].toUpperCase() + name.slice(1), kind: 'items', port: 0, types: [t], notebooks: [], include_archived: false, no_menu: false }
}

/** sectionPlural is a new section's name for type t, as core/site names it: notes, news, work, galleries. */
export function sectionPlural(t: string): string {
  if (t === 'news' || t === 'work') return t
  if (t === 'gallery') return 'galleries'
  return `${t}s`
}

/**
 * canMove reports whether section i can move by d (-1 up, +1 down): the
 * first section matches first, so the order matters (decision 0042); with
 * a site per section home stays first (decision 0052).
 */
export function canMove(secs: SiteSection[], i: number, d: -1 | 1, domains: boolean): boolean {
  const j = i + d
  if (j < 0 || j >= secs.length) return false
  return !isHome(secs[i], i, domains) && !isHome(secs[j], j, domains)
}

/** moveSection returns the sections with section i moved by d, when it can move. */
export function moveSection(secs: SiteSection[], i: number, d: -1 | 1, domains: boolean): SiteSection[] {
  if (!canMove(secs, i, d, domains)) return secs
  const out = [...secs]
  ;[out[i], out[i + d]] = [out[i + d], out[i]]
  return out
}

/**
 * takes says in words what a section takes: its types and notebooks, by
 * the names given, "every type" or "every notebook" when one list is empty
 * (decision 0128: the sections table).
 */
export function takes(s: SiteSection, typeLabel: (t: string) => string, notebookLabel: (slug: string) => string): string {
  if (isPage(s)) return t('site.takes.pages')
  const types = (s.types ?? []).map(typeLabel).join(', ') || t('site.takes.every_type')
  const nbs = (s.notebooks ?? []).map(notebookLabel).join(', ') || t('site.takes.every_notebook')
  return `${types} · ${nbs}`
}

/** newPageSection is a page section with a free name. */
export function newPageSection(secs: SiteSection[]): SiteSection {
  const free = (n: string) => !secs.some((s) => s.name.trim() === n)
  const name = ['home', 'about', 'contact'].find(free) ?? `page-${secs.length + 1}`
  return { name, title: name[0].toUpperCase() + name.slice(1), kind: 'page', port: 0, types: [], notebooks: [], include_archived: false, no_menu: false }
}

/** A page section's file, as SiteService.PageFiles lists it. */
export type PageFileLike = { path: string; kind: string }

const pageNames = ['index.md', '_index.md']

/** isPageFile: a Markdown page of a page section (content/…/index.md, _index.md). */
export function isPageFile(path: string): boolean {
  return path.startsWith('content/') && pageNames.includes(path.split('/').pop() ?? '')
}

/**
 * pageURL is where a page of a page section is served, from the section's
 * site root: with a site per section content/_index.md is "/" and
 * content/cv/index.md "/cv/"; in one site under "/<section>/". null for
 * other files.
 */
export function pageURL(path: string, section: string, domains: boolean): string | null {
  if (!isPageFile(path)) return null
  const dir = path.split('/').slice(1, -1).join('/')
  const base = domains ? '/' : `/${section}/`
  return dir ? `${base}${dir}/` : base
}

/** pageFolders are the folders files can be added to: content/, each page's folder, data/. */
export function pageFolders(files: PageFileLike[]): string[] {
  const out = new Set<string>(['content'])
  for (const f of files) {
    if (isPageFile(f.path)) out.add(f.path.split('/').slice(0, -1).join('/'))
  }
  return [...[...out].sort(), 'data']
}

/**
 * shortcodeFor is what to write in a page to show a file of it: the
 * theme's shortcode for its kind, its src relative to the page that owns
 * the folder (the nearest folder with index.md or _index.md). Data files
 * named as favorites lists get the favorites shortcode. null: nothing to
 * show it with.
 */
export function shortcodeFor(f: PageFileLike, files: PageFileLike[]): string | null {
  if (f.path.startsWith('data/')) {
    const name = f.path.slice(5).replace(/\.(json|ya?ml|toml)$/, '')
    return ['books', 'games', 'movies', 'tv_shows'].includes(name) ? `{{< favorites type="${name}" >}}` : null
  }
  if (!f.kind) return null
  const pages = new Set(files.filter((x) => isPageFile(x.path)).map((x) => x.path.split('/').slice(0, -1).join('/')))
  const parts = f.path.split('/')
  let owner = 'content'
  for (let i = parts.length - 1; i > 0; i--) {
    const dir = parts.slice(0, i).join('/')
    if (pages.has(dir)) {
      owner = dir
      break
    }
  }
  const src = f.path.slice(owner.length + 1)
  const data = f.kind === 'sheet' && files.some((x) => x.path === `${f.path}.json`) ? ` data="${src}.json"` : ''
  return `{{< ${f.kind} src="${src}"${data} >}}`
}
