import { describe, expect, it } from 'vitest'
import { choices, fieldLabel, filterStatuses, setExpr, shortURL, tagList } from './fields'

describe('fields', () => {
  it('offers statuses by type', () => {
    expect(choices('project', 'status')).toContain('active')
    expect(choices('idea', 'status')).toContain('seed')
    expect(choices('note', 'status')).toBeNull()
    expect(choices('project', 'due')).toBeNull()
    // Bookmarks: the list filters by reading state; the property can be cleared (decision 0112).
    expect(choices('bookmark', 'status')).toEqual(['unread', 'reading', 'read'])
    expect(choices('bookmark', 'read_status')).toEqual(['', 'unread', 'reading', 'read'])
    expect(choices('feed', 'kind')).toEqual(['rss', 'atom', 'json', 'youtube'])
    expect(choices('feed', 'url')).toBeNull()
  })
  it('gives a website type a status, and its list a scheduled state (decision 0127)', () => {
    expect(choices('article', 'status')).toEqual(['draft', 'published'])
    expect(choices('article', 'read_status')).toBeNull()
    expect(filterStatuses('article')).toEqual(['draft', 'scheduled', 'published'])
    expect(filterStatuses('idea')).toEqual(choices('idea', 'status'))
    expect(filterStatuses('note')).toBeNull()
  })
  it('builds set expressions', () => {
    expect(setExpr('due', ' 2027-03-31 ')).toBe('due=2027-03-31')
    expect(setExpr('due', '')).toBe('due=')
  })
  it('splits tags', () => {
    expect(tagList('#go, rust  web,,')).toEqual(['go', 'rust', 'web'])
    expect(tagList('  ')).toEqual([])
  })
})

describe('shortURL', () => {
  const cases: [string, string][] = [
    ['https://github.com/me/life-suite', 'github.com/me/life-suite'],
    ['https://www.example.org/', 'example.org'],
    ['http://lan.box:3000/r?tab=1#top', 'lan.box:3000/r?tab=1#top'],
    ['not a url', 'not a url'],
  ]
  for (const [u, want] of cases) it(u, () => expect(shortURL(u)).toBe(want))
})

describe('fieldLabel', () => {
  it('capitalises a name without a translation', () => expect(fieldLabel('unknown_field')).toBe('Unknown_field'))
  it('writes url in capitals', () => expect(fieldLabel('url')).toBe('URL'))
})
