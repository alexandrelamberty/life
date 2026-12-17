import { describe, expect, it } from 'vitest'
import { collectionColor, collectionColors, defaultColor, paletteHex, paletteNames, paletteVar, typeColor } from './colors'

describe('typeColor', () => {
  it.each([
    ['memo', 'var(--c-purple)'],
    ['note', 'var(--c-blue)'],
    ['project', 'var(--c-green)'],
    ['idea', 'var(--c-orange)'],
    ['board', 'var(--c-pink)'],
    ['event', 'var(--c-blue)'],
    ['unknown', 'var(--fg-muted)'],
    ['', 'var(--fg-muted)'],
  ])('%s → %s', (type, want) => {
    expect(typeColor(type)).toBe(want)
  })
})

describe('defaultColor', () => {
  it('is a palette colour', () => {
    const all = paletteNames.map(paletteVar)
    for (const slug of ['inbox', 'work', 'homelab', 'reading', '', 'été']) expect(all).toContain(defaultColor(slug))
  })
  it('is the same for the same slug', () => {
    expect(defaultColor('homelab')).toBe(defaultColor('homelab'))
  })
  it('spreads slugs over the palette', () => {
    const slugs = ['inbox', 'work', 'homelab', 'reading', 'family', 'garden', 'admin', 'personal', 'travel', 'health']
    expect(new Set(slugs.map(defaultColor)).size).toBeGreaterThanOrEqual(4)
  })
})

describe('collectionColors', () => {
  const nb = (id: string, slug: string, color?: string) => ({ id, slug, color })
  const mine = [nb('01A', 'inbox'), nb('01B', 'work'), nb('01C', 'homelab'), nb('01D', 'reading')]

  it('gives the first eight different colours', () => {
    const eight = ['inbox', 'work', 'homelab', 'reading', 'personal', 'family', 'admin', 'garden'].map((s, i) => nb('01' + i, s))
    expect(new Set(collectionColors(eight).values()).size).toBe(8)
  })
  it('keeps the older collections’ colours when one is added', () => {
    const before = collectionColors(mine)
    const after = collectionColors([...mine, nb('01E', 'garden'), nb('01F', 'inbox-2')])
    for (const c of mine) expect(after.get(c.id)).toBe(before.get(c.id))
  })
  it('does not depend on the order it is given', () => {
    expect([...collectionColors([...mine].reverse())].sort()).toEqual([...collectionColors(mine)].sort())
  })
  it('keeps a collection’s own colour and leaves the palette to the others', () => {
    const m = collectionColors([nb('01A', 'inbox', '#c0392bff'), nb('01B', 'work')])
    expect(m.get('01A')).toBe('#c0392b')
    expect(m.get('01B')).toBe(defaultColor('work'))
  })
  it('starts the palette again after eight', () => {
    const nine = Array.from({ length: 9 }, (_, i) => nb('01' + i, 'nb' + i))
    expect(collectionColors(nine).size).toBe(9)
  })
})

describe('collectionColor', () => {
  it.each([
    [{ slug: 'work', color: '#4a72b0' }, '#4a72b0'],
    [{ slug: 'work', color: '#4A72B0FF' }, '#4A72B0'],
    [{ slug: 'work', color: '#abc' }, '#abc'],
    [{ slug: 'work', color: ' #4a72b0 ' }, '#4a72b0'],
    [{ slug: 'work', color: '' }, defaultColor('work')],
    [{ slug: 'work' }, defaultColor('work')],
    [{ slug: 'work', color: 'blue' }, defaultColor('work')],
    [{ slug: 'work', color: '#12345' }, defaultColor('work')],
  ])('%j → %s', (c, want) => {
    expect(collectionColor(c)).toBe(want)
  })
})

describe('paletteHex', () => {
  it('matches the light palette in app.css', async () => {
    // Vitest blanks CSS imports, so read the file; the frontend has no Node
    // types, hence the computed specifier and the local type.
    const fs = (await import(/* @vite-ignore */ ['node', 'fs'].join(':'))) as { readFileSync(p: URL, enc: 'utf8'): string }
    const css = fs.readFileSync(new URL('../app.css', import.meta.url), 'utf8')
    for (const name of paletteNames) {
      const m = css.match(new RegExp(`--c-${name}:\\s*(#[0-9a-f]{6})`, 'i'))
      expect(m?.[1].toLowerCase(), name).toBe(paletteHex[name])
    }
  })
})
