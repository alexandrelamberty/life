import { describe, expect, it } from 'vitest'
import { bang } from './vim'

describe('bang', () => {
  it.each([
    [{ input: 'q', argString: '' }, false],
    [{ input: 'q!', argString: '' }, true],
    [{ input: 'quit!', argString: '' }, true],
    [{ input: 'q', argString: '!' }, true],
    [{ input: 'q file!' }, false],
  ])('%o → %s', (p, want) => expect(bang(p)).toBe(want))
})
