import { describe, expect, it } from 'vitest'
import { external, linkAction } from './guard'

describe('external', () => {
  it.each([
    ['https://example.org', true],
    ['HTTP://example.org', true],
    ['mailto:a@b.c', true],
    ['tel:+3212', true],
    ['#/items/note', false],
    ['/attachment/01A', false],
    ['javascript:alert(1)', false],
    ['file:///etc/passwd', false],
  ])('%s', (href, want) => expect(external(href)).toBe(want))
})

describe('linkAction', () => {
  it.each([
    ['external, left', 'https://x.org', 0, false, 'open'],
    ['external, middle', 'https://x.org', 1, false, 'open'],
    ['external, ctrl+left', 'https://x.org', 0, true, 'open'],
    ['external, right', 'https://x.org', 2, false, 'block'],
    ['route, left', '#/tasks', 0, false, 'none'],
    ['route, middle', '#/tasks', 1, false, 'block'],
    ['route, ctrl+left', '#/tasks', 0, true, 'block'],
    ['file link, left', 'file:///tmp/a', 0, false, 'block'],
    ['relative path, left', 'other.html', 0, false, 'block'],
    ['file link, middle', 'file:///tmp/a', 1, false, 'block'],
  ] as const)('%s', (_, href, button, nw, want) => expect(linkAction(href, button, nw)).toBe(want))
})
