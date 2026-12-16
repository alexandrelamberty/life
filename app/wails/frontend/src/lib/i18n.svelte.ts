// Translations (decision 0097). The catalogs are app/locales/<code>.json,
// shared with the Go services: a key names a text, the value is the text or,
// for a count, its plural forms ({"one": "{n} task", "other": "{n} tasks"}).
// t('key', { name: value }) gives the text in the current language; a key
// the language lacks comes in English. Keys are checked by TypeScript (Key)
// and by app/locales' tests (each one used, each language complete).
import en from '../../../../locales/en.json'
import fr from '../../../../locales/fr.json'

export type Key = keyof typeof en
type Message = string | Partial<Record<Intl.LDMLPluralRule, string>>
type Catalog = Record<string, Message>

const catalogs: Record<string, Catalog> = { en, fr }

/** The languages the apps speak, by code. */
export const languages = Object.keys(catalogs)

const current = $state({ lang: 'en' })

/** lang is the language the apps speak now. */
export function lang(): string {
  return current.lang
}

/** match picks the first of preferred the apps speak ("fr-BE" → "fr"); English when none. */
export function match(preferred: readonly string[]): string {
  for (const p of preferred) {
    const base = p.split(/[-_.@]/)[0].toLowerCase()
    if (base in catalogs) return base
  }
  return 'en'
}

const langKey = 'life.lang'

/** setLang changes the language; it is kept on the device so the next start shows it at once. */
export function setLang(code: string) {
  const l = match([code])
  current.lang = l
  document.documentElement.lang = l
  try {
    localStorage.setItem(langKey, l)
  } catch {
    /* no storage: the default next time */
  }
}

/** startLang sets the language before the services answer: the last one used, else the web view's. */
export function startLang() {
  let kept: string | null = null
  try {
    kept = localStorage.getItem(langKey)
  } catch {
    /* no storage */
  }
  setLang(kept ?? match(navigator.languages ?? [navigator.language]))
}

/**
 * locale is the tag for Intl's dates and numbers: the web view's own
 * ("fr-BE") when it speaks the apps' language, else that language ("fr").
 */
export function locale(): string {
  const l = current.lang
  const sys = typeof navigator === 'undefined' ? [] : (navigator.languages ?? [navigator.language])
  return sys.find((s) => match([s]) === l && s.toLowerCase().startsWith(l)) ?? l
}

const formats = new Map<string, Intl.NumberFormat>()
function numbers(l: string): Intl.NumberFormat {
  let f = formats.get(l)
  if (!f) formats.set(l, (f = new Intl.NumberFormat(l)))
  return f
}

const plurals = new Map<string, Intl.PluralRules>()
function pluralRule(l: string, n: number): Intl.LDMLPluralRule {
  let r = plurals.get(l)
  if (!r) plurals.set(l, (r = new Intl.PluralRules(l)))
  return r.select(n)
}

/** fill puts vars in the {name} placeholders of text; an unknown one stays. */
export function fill(text: string, vars?: Record<string, string | number>): string {
  if (!vars) return text
  return text.replace(/\{(\w+)\}/g, (all, name: string) => (name in vars ? String(vars[name]) : all))
}

/** translate is t for a given language (tests, and t itself). */
export function translate(l: string, key: Key, vars?: Record<string, string | number>): string {
  let m: Message | undefined = catalogs[l]?.[key]
  if (m === undefined) {
    l = 'en'
    m = (en as Catalog)[key]
  }
  if (m === undefined) return key
  if (typeof m !== 'string') {
    const n = Number(vars?.n)
    m = (Number.isFinite(n) ? m[pluralRule(l, n)] : undefined) ?? m.other ?? ''
  }
  // Numbers are written the language's way: 12,480 or 12 480.
  if (vars && Object.values(vars).some((v) => typeof v === 'number')) {
    const nf = numbers(l === current.lang ? locale() : l)
    vars = Object.fromEntries(Object.entries(vars).map(([k, v]) => [k, typeof v === 'number' ? nf.format(v) : v]))
  }
  return fill(m, vars)
}

/** t translates key into the current language, with vars in its placeholders. */
export function t(key: Key, vars?: Record<string, string | number>): string {
  return translate(current.lang, key, vars)
}

/** has says whether key is in the catalogs, for keys the code builds. */
export const has = (key: string): key is Key => key in en

/** tx translates a key the code builds (`status.${v}`); one not in the catalogs gives fallback. */
export function tx(key: string, vars?: Record<string, string | number>, fallback = key): string {
  return has(key) ? t(key, vars) : fallback
}

// i18n: type.*
// i18n: types.*
/** typeName is an item type's name ("Memo"); typesName its plural, as a list's title ("Memos"). */
export const typeName = (type: string) => tx(`type.${type}`, undefined, type)
export const typesName = (type: string) => tx(`types.${type}`, undefined, type)

/** esc makes a value safe to put in a translated text shown with {@html}. */
export function esc(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

/** upperFirst starts a heading with a capital: French dates are lower-case
 *  ("mercredi 16 décembre"). */
export function upperFirst(s: string): string {
  return s ? s[0].toLocaleUpperCase(locale()) + s.slice(1) : s
}
