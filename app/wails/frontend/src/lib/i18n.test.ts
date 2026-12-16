import { describe, expect, it } from 'vitest'
import { fill, match, translate } from './i18n.svelte'

describe('i18n', () => {
  it('matches a language the apps speak', () => {
    expect(match(['de-DE', 'fr-BE', 'en'])).toBe('fr')
    expect(match(['fr_BE.UTF-8'])).toBe('fr')
    expect(match(['de'])).toBe('en')
    expect(match([])).toBe('en')
  })
  it('fills placeholders and keeps unknown ones', () => {
    expect(fill('{a} and {b}', { a: 1 })).toBe('1 and {b}')
    expect(fill('{a}', undefined)).toBe('{a}')
  })
  it('translates, with English for a language it does not know', () => {
    expect(translate('fr', 'language.name')).toBe('Français')
    expect(translate('en', 'language.system', { name: 'Français' })).toBe('System (Français)')
    expect(translate('de', 'language.name')).toBe('English')
  })
})
