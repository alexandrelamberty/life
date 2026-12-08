// Helpers of Settings → Website (decision 0042): the section editor's
// checks, as site.toml's rules (core/site Config.Validate) say.
import type { SiteSection } from './api'

const sectionName = /^[a-z0-9][a-z0-9_-]{0,63}$/

/** sameSections reports whether the edited sections equal the saved ones. */
export function sameSections(a: SiteSection[], b: SiteSection[]): boolean {
  const norm = (s: SiteSection[]) =>
    JSON.stringify(
      s.map((x) => [x.name.trim(), (x.title ?? '').trim(), [...(x.notebooks ?? [])].sort(), !!x.include_archived]),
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
    if (!s.notebooks?.length) out.push(`${label}: choose at least one notebook`)
  })
  return out
}

/** usedElsewhere is the name of another section that has the notebook, or ''. */
export function usedElsewhere(secs: SiteSection[], index: number, slug: string): string {
  const other = secs.find((s, i) => i !== index && s.notebooks?.includes(slug))
  return other ? other.name || `section ${secs.indexOf(other) + 1}` : ''
}
