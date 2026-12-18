import { describe, expect, it } from 'vitest'
import { faviconHost, looksLikeURL, sharedURL, siteLabel } from './bookmarks'

describe('faviconHost', () => {
  it.each([
    ['https://Go.dev/doc', 'go.dev'],
    ['http://localhost:8080/x', 'localhost:8080'],
    ['javascript:alert(1)', ''],
    ['file:///tmp/a.html', ''],
    ['not a url', ''],
  ])('%s', (u, want) => expect(faviconHost(u)).toBe(want))
})

describe('siteLabel', () => {
  it.each([
    ['https://www.go.dev/doc/', 'go.dev/doc'],
    ['https://go.dev/', 'go.dev'],
    ['https://go.dev/search?q=x', 'go.dev/search?q=x'],
    ['javascript:void(0)', 'javascript:void(0)'],
  ])('%s', (u, want) => expect(siteLabel(u)).toBe(want))
})

describe('looksLikeURL', () => {
  it.each([
    ['https://go.dev', true],
    ['go.dev/doc', true],
    [' https://go.dev/x ', true],
    ['hello world', false],
    ['1.2.3', false],
    ['word', false],
    ['http://localhost', false],
  ])('%s', (s, want) => expect(looksLikeURL(s)).toBe(want))
})

describe('sharedURL', () => {
  it.each([
    ['https://go.dev/doc', 'https://go.dev/doc'],
    ['The Go blog https://go.dev/blog/ via the app', 'https://go.dev/blog/'],
    ['Read this: https://example.com/a?b=1.', 'https://example.com/a?b=1'],
    ['(https://example.com/x)', 'https://example.com/x'],
    ['go.dev', 'go.dev'],
    ['just some words', ''],
  ])('%s', (s, want) => expect(sharedURL(s)).toBe(want))
})
