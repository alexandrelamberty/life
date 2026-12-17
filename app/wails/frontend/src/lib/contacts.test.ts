import { describe, expect, it } from 'vitest'
import type { ContactSummary } from './api'
import {
  addressLines,
  birthday,
  byLetter,
  dial,
  filterContacts,
  initials,
  jumpLetter,
  letterOf,
  mapURL,
  markNotSame,
  notSame,
  pairKey,
  primaryIndex,
  setPrimary,
  sortContacts,
  splitTags,
  subtitle,
  typeKey,
  vcardName,
  websiteHref,
  websiteLabel,
} from './contacts'

const row = (id: string, name: string, more: Partial<ContactSummary> = {}): ContactSummary => ({ id, book: 'personal', name, ...more })

describe('initials and letters', () => {
  it('takes the first letters of the first two words', () => {
    expect(initials('Raphaël Dubois')).toBe('RD')
    expect(initials('Pharmacie du Centre')).toBe('PD')
    expect(initials('élodie')).toBe('É')
    expect(initials('  (Bob) Martin-Lee ')).toBe('BM')
    expect(initials('')).toBe('')
  })
  it('puts a name under its first letter without accent, or #', () => {
    expect(letterOf('Élodie')).toBe('E')
    expect(letterOf('  zoé')).toBe('Z')
    expect(letterOf('123 Taxi')).toBe('#')
    expect(letterOf('Øyvind')).toBe('#')
  })
})

describe('sortContacts and byLetter', () => {
  it('sorts by letter, # last, then by name, accents ignored', () => {
    const got = sortContacts([row('1', '3M'), row('2', 'Rémi'), row('3', 'Raphaël'), row('4', 'éva'), row('5', 'Rachid')])
    expect(got.map((c) => c.name)).toEqual(['éva', 'Rachid', 'Raphaël', 'Rémi', '3M'])
    expect(byLetter(got).map((g) => [g.letter, g.rows.length])).toEqual([
      ['E', 1],
      ['R', 3],
      ['#', 1],
    ])
  })
})

describe('jumpLetter', () => {
  it('goes to the letter, else the next one with contacts, else the last', () => {
    expect(jumpLetter('R', ['P', 'R', 'S'])).toBe('R')
    expect(jumpLetter('Q', ['P', 'R', 'S'])).toBe('R')
    expect(jumpLetter('X', ['P', 'R', 'S'])).toBe('S')
    expect(jumpLetter('#', ['A', '#'])).toBe('#')
    expect(jumpLetter('A', [])).toBe('')
  })
})

describe('filterContacts', () => {
  const list = [row('1', 'Ann', { starred: true }), row('2', 'Bob', { book: 'work' }), row('3', 'Cy')]
  it('shows all, the starred ones or one address book', () => {
    expect(filterContacts(list, { kind: 'all' })).toHaveLength(3)
    expect(filterContacts(list, { kind: 'starred' }).map((c) => c.id)).toEqual(['1'])
    expect(filterContacts(list, { kind: 'book', slug: 'work' }).map((c) => c.id)).toEqual(['2'])
  })
})

describe('subtitle', () => {
  it('is the company, else the phone, else the e-mail', () => {
    expect(subtitle({ org: 'Dubois Jardins', phone: '+32', email: 'a@b' })).toBe('Dubois Jardins')
    expect(subtitle({ phone: '+32 81', email: 'a@b' })).toBe('+32 81')
    expect(subtitle({ email: 'a@b' })).toBe('a@b')
    expect(subtitle({})).toBe('')
  })
})

describe('typed values', () => {
  it('names known types; an e-mail at home is personal', () => {
    expect(typeKey('CELL', 'phone')).toBe('contacts.type.cell')
    expect(typeKey('home', 'email')).toBe('contacts.type.personal')
    expect(typeKey('home', 'phone')).toBe('contacts.type.home')
    expect(typeKey('boat', 'phone')).toBe('')
  })
  it('finds and moves the preferred value', () => {
    const vs = [
      { value: 'a', type: '', pref: false },
      { value: 'b', type: 'work', pref: true },
    ]
    expect(primaryIndex(vs)).toBe(1)
    expect(primaryIndex([{ value: 'a', type: '', pref: false }])).toBe(0)
    expect(primaryIndex([])).toBe(-1)
    expect(setPrimary(vs, 0).map((v) => v.pref)).toEqual([true, false])
  })
  it('dials digits only', () => {
    expect(dial('+32 (470) 12-34-56')).toBe('+32470123456')
  })
})

describe('birthday', () => {
  const today = new Date(2026, 11, 17) // 17 Dec 2026
  it('counts down to the next one and gives the age then', () => {
    expect(birthday('1979-03-03', today)).toMatchObject({ month: 3, day: 3, year: 1979, days: 76, turns: 48 })
    expect(birthday('1979-03-03', today)?.next).toEqual(new Date(2027, 2, 3))
  })
  it('is today when it is today', () => {
    expect(birthday('2000-12-17', today)).toMatchObject({ days: 0, turns: 26 })
  })
  it('has no age without a year', () => {
    expect(birthday('--12-20', today)).toMatchObject({ days: 3, turns: 0, year: 0 })
  })
  it('puts 29 February on the 28th in other years', () => {
    expect(birthday('2004-02-29', today)?.next).toEqual(new Date(2027, 1, 28))
    expect(birthday('2004-02-29', new Date(2027, 11, 1))?.next).toEqual(new Date(2028, 1, 29))
  })
  it('reads nothing else', () => {
    expect(birthday('tomorrow', today)).toBeNull()
    expect(birthday('1979-13-03', today)).toBeNull()
  })
})

describe('addresses and links', () => {
  const a = { type: 'home', street: '12 Rue des Tilleuls', code: '5000', locality: 'Namur', country: 'Belgium' }
  it('prints an address on its lines', () => {
    expect(addressLines(a)).toEqual(['12 Rue des Tilleuls', '5000 Namur', 'Belgium'])
    expect(addressLines({ locality: 'Namur', region: 'Wallonia' })).toEqual(['Namur, Wallonia'])
  })
  it('opens the maps app on the phone, OpenStreetMap on the desktop', () => {
    expect(mapURL(a, true)).toBe('geo:0,0?q=12%20Rue%20des%20Tilleuls%2C%205000%20Namur%2C%20Belgium')
    expect(mapURL(a, false)).toMatch(/^https:\/\/www\.openstreetmap\.org\/search\?query=12%20Rue/)
  })
  it('links websites', () => {
    expect(websiteHref('dubois-jardins.example')).toBe('https://dubois-jardins.example')
    expect(websiteHref('http://x.example')).toBe('http://x.example')
    expect(websiteLabel('https://dubois-jardins.example/')).toBe('dubois-jardins.example')
  })
  it('names the vCard file', () => {
    expect(vcardName('Raphaël Dubois')).toBe('Raphaël Dubois.vcf')
    expect(vcardName('a/b: c')).toBe('a b c.vcf')
    expect(vcardName(' ')).toBe('contact.vcf')
  })
})

describe('not the same', () => {
  it('keeps sorted pairs on the device', () => {
    const m = new Map<string, string>()
    const store = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) }
    expect(notSame(store).size).toBe(0)
    markNotSame(store, 'b', 'a')
    expect(notSame(store).has(pairKey('a', 'b'))).toBe(true)
    expect(m.get('contacts.not-duplicates')).toBe('["a|b"]')
    m.set('contacts.not-duplicates', '{bad')
    expect(notSame(store).size).toBe(0)
  })
})

describe('splitTags', () => {
  it('reads tags separated by commas or spaces', () => {
    expect(splitTags('#garden, services  garden')).toEqual(['garden', 'services'])
    expect(splitTags('')).toEqual([])
  })
})
