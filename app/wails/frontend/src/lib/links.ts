// Helpers for the links panel.
import { t } from './i18n.svelte'

/**
 * linkQuery turns what the user typed in "Add a link" into a search query:
 * the last word becomes a prefix (`gard` finds "Garden"). "" for nothing typed.
 */
export function linkQuery(text: string): string {
  const t = text.trim()
  if (!t) return ''
  return /[\p{L}\p{N}]$/u.test(t) ? t + '*' : t
}

/** viaLabel says how a link was made, for the panel ('' for the links field). */
export function viaLabel(via: string): string {
  switch (via) {
    case 'wikilink':
      return t('links.via.wikilink')
  }
  return ''
}
