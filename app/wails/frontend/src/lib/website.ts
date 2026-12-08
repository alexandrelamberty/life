// Helpers of Settings → Website (decision 0042): the section editor's
// checks, as site.toml's rules (core/site Config.Validate) say.
import type { SiteSection } from './api'
import { itemTypes } from './route'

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
      ]),
    )
  return norm(a) === norm(b)
}

/** sectionProblems lists what Save would refuse, in words. */
export function sectionProblems(secs: SiteSection[]): string[] {
  const out: string[] = []
  const seen = new Set<string>()
  secs.forEach((s, i) => {
    const name = s.name.trim()
    const label = name ? `“${name}”` : `Section ${i + 1}`
    if (!sectionName.test(name)) out.push(`${label}: the path takes lower-case letters, digits, - and _`)
    else if (seen.has(name)) out.push(`${label} is used twice`)
    seen.add(name)
    if (!s.types?.length && !s.notebooks?.length) out.push(`${label}: choose a type or a notebook`)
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
  const t = itemTypes.find((t) => !secs.some((s) => s.types?.includes(t)))
  if (!t) return { name: `section-${secs.length + 1}`, title: '', types: [], notebooks: [], include_archived: false }
  const name = `${t}s`
  return { name, title: name[0].toUpperCase() + name.slice(1), types: [t], notebooks: [], include_archived: false }
}
