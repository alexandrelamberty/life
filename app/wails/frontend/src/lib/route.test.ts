import { describe, expect, it } from 'vitest'
import { boardsRedirect, feedsRedirect, href, itemEditHref, itemHref, parseRoute, routeFor } from './route'

describe('parseRoute', () => {
  it.each([
    ['', { name: 'today', params: [], query: {} }],
    ['#/', { name: 'today', params: [], query: {} }],
    ['#/items/note?tag=go', { name: 'items', params: ['note'], query: { tag: 'go' } }],
    ['#/calendar/week/2026-12-07', { name: 'calendar', params: ['week', '2026-12-07'], query: {} }],
    ['#/item/01ARZ3NDEKTSV4RRFFQ69G5FAV', { name: 'item', params: ['01ARZ3NDEKTSV4RRFFQ69G5FAV'], query: {} }],
    ['#/edit/a%2Fb', { name: 'edit', params: ['a/b'], query: {} }],
  ])('%s', (hash, want) => {
    expect(parseRoute(hash)).toEqual(want)
  })
})

describe('href', () => {
  it('drops empty parts and encodes', () => {
    expect(href('items', undefined)).toBe('#/items')
    expect(href('calendar', 'week', '2026-12-07')).toBe('#/calendar/week/2026-12-07')
    expect(href('edit', 'a/b')).toBe('#/edit/a%2Fb')
    expect(parseRoute(href('edit', 'a/b')).params).toEqual(['a/b'])
  })
})

describe('routeFor', () => {
  it.each([
    ['note', 'X', '#/items/note?id=X'],
    ['memo', 'X', '#/items/memo?id=X'],
    ['event', 'E', '#/event/E'],
    ['task', 'T', '#/task/T'],
    ['journal', 'J', '#/entry/J'],
    ['contact', 'C', '#/contacts/C'],
    ['', 'X', null],
    ['note', '', null],
    ['nonsense', 'X', null],
  ])('%s %s', (kind, id, want) => {
    expect(routeFor(kind, id)).toBe(want)
  })
})

describe('itemHref', () => {
  it.each([
    ['no list', '', '#/items/note?id=X'],
    ['same type keeps filters', '#/items/note?tag=go&id=Y', '#/items/note?tag=go&id=X'],
    ['all items keeps filters', '#/items?notebook=work', '#/items?notebook=work&id=X'],
    ['other type', '#/items/memo?tag=go', '#/items/note?id=X'],
    ['other screen', '#/today', '#/items/note?id=X'],
    ['leaves an edit', '#/items/note?tag=go&id=X&edit=X', '#/items/note?tag=go&id=X'],
  ])('%s', (_, from, want) => {
    expect(itemHref('note', 'X', from)).toBe(want)
  })
})

describe('itemEditHref', () => {
  it.each([
    ['saved item, no list', false, '', '#/items/note?id=X&edit=X'],
    ['saved item keeps filters', false, '#/items/note?tag=go&id=Y', '#/items/note?tag=go&id=X&edit=X'],
    ['new item: nothing selected', true, '#/items/note?tag=go&id=Y', '#/items/note?tag=go&edit=X'],
    ['new item, no list', true, '#/today', '#/items/note?edit=X'],
    ['all items keeps the list', false, '#/items?notebook=work', '#/items?notebook=work&id=X&edit=X'],
    ['other type', false, '#/items/memo?tag=go', '#/items/note?id=X&edit=X'],
  ])('%s', (_, isNew, from, want) => {
    expect(itemEditHref('note', 'X', isNew, from)).toBe(want)
  })
})

describe('whiteboards (decision 0108)', () => {
  it('opens a board on its screen', () => {
    expect(itemHref('board', 'B')).toBe('#/boards/B')
  })
  const cases: [string, string, string | null][] = [
    ['the old list', '#/items/board', '#/boards'],
    ['a board in it', '#/items/board?id=B', '#/boards/B'],
    ['a saved filter stays', '#/items/board?tag=x', null],
    ['other lists', '#/items/note', null],
  ]
  it.each(cases)('%s', (_, hash, want) => expect(boardsRedirect(parseRoute(hash))).toBe(want))
})

describe('feeds (decision 0122)', () => {
  it('opens a feed in Manage feeds', () => {
    expect(itemHref('feed', 'F')).toBe('#/feeds/manage?feed=F')
    expect(routeFor('feed', 'F')).toBe('#/feeds/manage?feed=F')
  })
  const cases: [string, string, string | null][] = [
    ['the old list', '#/items/feed', '#/feeds/manage'],
    ['with filters', '#/items/feed?category=YouTube&view=tree', '#/feeds/manage'],
    ['a feed in it', '#/items/feed?category=YouTube&id=F', '#/feeds/manage?feed=F'],
    ['a feed edited', '#/items/feed?id=F&edit=F', '#/feeds/manage?feed=F'],
    ['other lists', '#/items/note?id=F', null],
    ['all items', '#/items?id=F', null],
  ]
  it.each(cases)('%s', (_, hash, want) => expect(feedsRedirect(parseRoute(hash))).toBe(want))
})
