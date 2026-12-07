import { describe, expect, it } from 'vitest'
import { linkQuery, viaLabel } from './links'

describe('linkQuery', () => {
  it.each([
    ['', ''],
    ['  ', ''],
    ['gard', 'gard*'],
    ['go tips', 'go tips*'],
    ['été', 'été*'],
    ['"exact phrase"', '"exact phrase"'],
    ['proj*', 'proj*'],
  ])('%j', (text, want) => {
    expect(linkQuery(text)).toBe(want)
  })
})

describe('viaLabel', () => {
  it.each([
    ['explicit', ''],
    ['wikilink', 'in the text'],
    ['project', 'task of the project'],
  ])('%s', (via, want) => {
    expect(viaLabel(via)).toBe(want)
  })
})
