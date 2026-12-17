import { describe, expect, it } from 'vitest'
import { canPreview, cardSVG, fileLink, fitPreview, itemLink, kindLabel, linkedFile, linkedItem, placement, shorten } from './boardcard'

const id = '01M9XQV6GXK7RP92GFC63G1DAY'

describe('board files (decision 0089)', () => {
  it('links an element to its attachment and reads it back', () => {
    expect(fileLink(id)).toBe('attachment:' + id)
    expect(linkedFile(fileLink(id))).toBe(id)
    for (const other of [null, undefined, '', 'https://example.com', 'attachment:nope', 'attachment:' + id + 'x']) {
      expect(linkedFile(other)).toBeNull()
    }
  })

  it('links an element to an item and reads it back (decision 0108)', () => {
    expect(itemLink(id)).toBe('item:' + id)
    expect(linkedItem(itemLink(id))).toBe(id)
    for (const other of [null, '', fileLink(id), 'item:nope', 'https://example.com']) {
      expect(linkedItem(other)).toBeNull()
    }
    expect(linkedFile(itemLink(id))).toBeNull()
  })

  it.each([
    ['image/png', 'a.png', true],
    ['image/jpeg', 'a.jpg', true],
    ['image/svg+xml', 'drawing.svg', true],
    ['image/svg+xml', 'board.svg', false],
    ['application/pdf', 'plan.pdf', false],
    ['image/heic', 'a.heic', false],
  ])('canPreview(%s, %s)', (mime, name, want) => {
    expect(canPreview({ mime, name })).toBe(want)
    expect(placement({ mime, name })).toBe(want ? 'preview' : 'card')
  })

  it('sizes a preview by its picture', () => {
    expect(fitPreview(1600, 1200)).toEqual({ width: 320, height: 240 })
    expect(fitPreview(500, 1000)).toEqual({ width: 320, height: 640 })
    expect(fitPreview(0, 0)).toEqual({ width: 320, height: 320 })
  })

  it('shortens a long name, keeping its extension', () => {
    expect(shorten('plan.pdf')).toBe('plan.pdf')
    expect(shorten('a very long name for a file of the shed plan.pdf')).toBe('a very long name for a ….pdf')
    expect([...shorten('a very long name for a file of the shed plan.pdf')].length).toBe(28)
    expect(shorten('x'.repeat(40) + '.verylongext')).toBe('x'.repeat(27) + '…')
  })

  it('labels the kind', () => {
    expect(kindLabel('plan.pdf', 'application/pdf')).toBe('PDF')
    expect(kindLabel('README', 'text/plain')).toBe('PLAIN')
  })

  it('draws a card with the name escaped', () => {
    const svg = cardSVG({ id, name: 'a<b>&"c".pdf', size: 30720, mime: 'application/pdf' })
    expect(svg).toContain('a&lt;b&gt;&amp;&quot;c&quot;.pdf')
    expect(svg).toContain('PDF · 30 KB')
    expect(svg).toMatch(/^<svg xmlns="http:\/\/www.w3.org\/2000\/svg" width="260" height="72"/)
  })
})
