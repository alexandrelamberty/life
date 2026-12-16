// Names for Settings → Editor (decision 0094).
import { t } from '../i18n.svelte'

/** languageName names a dictionary for people: "fr_FR" → "French (France)"; the code when unknown. */
export function languageName(code: string, locale?: string): string {
  const tag = code.split(/[_-]/).slice(0, 2).join('-')
  try {
    const names = new Intl.DisplayNames(locale ? [locale] : undefined, { type: 'language', fallback: 'none' })
    const n = names.of(tag)
    const primary = tag.split('-')[0]
    if (n && names.of(primary) !== undefined && names.of(primary) !== primary) return code.split(/[_-]/).length > 2 ? `${n} (${code})` : n
  } catch {
    // not a language tag
  }
  return code
}

/**
 * pairFiles finds the .aff and .dic among files picked together and the
 * dictionary's name from them ("fr_FR.aff" → "fr_FR"); an error says what is
 * missing.
 */
export function pairFiles<F extends { name: string }>(files: F[]): { name: string; aff: F; dic: F } | { error: string } {
  const aff = files.filter((f) => f.name.toLowerCase().endsWith('.aff'))
  const dic = files.filter((f) => f.name.toLowerCase().endsWith('.dic'))
  if (aff.length !== 1 || dic.length !== 1) {
    return { error: t('spell.pick_two') }
  }
  const base = (f: F) => f.name.slice(0, -4)
  if (base(aff[0]) !== base(dic[0])) {
    return { error: t('spell.not_pair', { aff: aff[0].name, dic: dic[0].name }) }
  }
  return { name: base(aff[0]), aff: aff[0], dic: dic[0] }
}
