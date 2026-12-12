import { describe, expect, it } from 'vitest'
import { closedAfter, placeLink, wikiTrigger } from './wikilink'

describe('placeLink', () => {
  const l = '[[01A]]'
  it.each([
    ['empty doc', '', 0, { from: 0, insert: l, cursor: l.length }],
    ['after a word', 'see', 3, { from: 3, insert: ' ' + l, cursor: 4 + l.length }],
    ['after a space', 'see ', 4, { from: 4, insert: l, cursor: 4 + l.length }],
    ['before a word', 'word', 0, { from: 0, insert: l + ' ', cursor: l.length }],
    ['mid word', 'ab', 1, { from: 1, insert: ' ' + l + ' ', cursor: 2 + l.length }],
    ['end of a line', 'a\nb', 1, { from: 1, insert: ' ' + l, cursor: 2 + l.length }],
    ['start of a line', 'a\nb', 2, { from: 2, insert: l + ' ', cursor: 2 + l.length }],
  ])('%s', (_, doc, pos, want) => {
    expect(placeLink(doc, pos, l)).toEqual(want)
  })
})

describe('wikiTrigger', () => {
  it.each([
    ['See [[go ti', { from: 4, query: 'go ti' }],
    ['[[', { from: 0, query: '' }],
    ['a [[x]] and [[y', { from: 12, query: 'y' }],
  ])('%s', (text, want) => {
    expect(wikiTrigger(text)).toEqual(want)
  })

  it.each([
    'no link here',
    'closed [[x]] ',
    'label [[01ARZ3NDEKTSV4RRFFQ69G5FAV|lab',
    'in code `[[x',
    'single [x',
  ])('none: %s', (text) => {
    expect(wikiTrigger(text)).toBeNull()
  })

  it('adds the line offset', () => {
    expect(wikiTrigger('x [[a', 100)).toEqual({ from: 102, query: 'a' })
  })

  it('allows a link after a closed code span', () => {
    expect(wikiTrigger('`code` [[q')).toEqual({ from: 7, query: 'q' })
  })
})

describe('closedAfter', () => {
  it.each([
    [']]', ']]', 2], // [[ typed: the editor added ]]
    [']] and more', ']]', 2],
    ['', ']]', 0],
    [' ]]', ']]', 0], // not right after the cursor
    [']', ']]', 0],
    ['}}', '}}', 2], // {{< typed: the editor added }}
  ])('%j %j', (after, close, want) => {
    expect(closedAfter(after, close)).toBe(want)
  })
})
