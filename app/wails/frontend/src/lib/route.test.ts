import { describe, expect, it } from 'vitest'
import { href, itemEditHref, itemHref, parseRoute, routeFor } from './route'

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
