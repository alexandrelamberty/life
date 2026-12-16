import { describe, expect, it } from 'vitest'
import { languageName, pairFiles } from './names'

describe('languageName', () => {
  it.each([
    ['en_US', 'American English'],
    ['fr_FR', 'French (France)'],
    ['fr', 'French'],
    ['de_CH_frami', 'Swiss High German (de_CH_frami)'],
    ['xx_ZZ', 'xx_ZZ'],
  ])('%s → %s', (code, name) => expect(languageName(code, 'en')).toBe(name))
})

describe('pairFiles', () => {
  const f = (name: string) => ({ name })
  it('pairs one dictionary', () => {
    expect(pairFiles([f('fr_FR.dic'), f('fr_FR.aff')])).toEqual({ name: 'fr_FR', aff: f('fr_FR.aff'), dic: f('fr_FR.dic') })
  })
  it('refuses the rest', () => {
    expect(pairFiles([f('fr_FR.aff')])).toHaveProperty('error')
    expect(pairFiles([f('fr_FR.aff'), f('de_DE.dic')])).toHaveProperty('error')
    expect(pairFiles([f('a.aff'), f('a.dic'), f('b.aff')])).toHaveProperty('error')
  })
})
