import { describe, expect, it } from 'vitest'
import { wikiTrigger } from './wikilink'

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
