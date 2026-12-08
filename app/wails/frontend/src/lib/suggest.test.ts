import { describe, expect, it } from 'vitest'
import { suggest } from './suggest'

describe('suggest', () => {
  const cats = ['Linux', 'Software', 'Software Engineering / Tools', 'Web Services', 'Tools']
  it('matches anywhere, those starting with the text first', () => {
    expect(suggest(cats, 'tool')).toEqual(['Tools', 'Software Engineering / Tools'])
  })
  it('leaves out an exact match and keeps at most max', () => {
    expect(suggest(cats, 'software')).toEqual(['Software Engineering / Tools'])
    expect(suggest(cats, '', 2)).toEqual(['Linux', 'Software'])
  })
})
