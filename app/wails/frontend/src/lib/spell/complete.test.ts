import { describe, expect, it } from 'vitest'
import { matchCase, textWords, wordBefore } from './complete'
import { completeFrom, stemsOf } from './stems'

describe('stems', () => {
  const dic = '9\nhello/S\nHelsinki/M\nhelp/SDG\nhelpful\nhelium\t po:noun\nhe\n3rd\na\nhelp/X\n'
  const s = stemsOf(dic)
  it('reads the words before their flags, once, without numbers', () => {
    expect(s.words).toEqual(['he', 'helium', 'hello', 'help', 'helpful', 'Helsinki'])
  })
  it('completes a prefix, case ignored, shortest first', () => {
    expect(completeFrom(s, 'hel', 10)).toEqual(['help', 'hello', 'helium', 'helpful', 'Helsinki'])
    expect(completeFrom(s, 'HELP', 10)).toEqual(['helpful'])
    expect(completeFrom(s, 'hel', 2)).toEqual(['help', 'hello'])
    expect(completeFrom(s, 'zz', 10)).toEqual([])
    expect(completeFrom(s, '', 10)).toEqual([])
  })
})

describe('word completion', () => {
  it('finds the word before the cursor', () => {
    expect(wordBefore('a quick brow', 12)).toEqual({ start: 8, word: 'brow' })
    expect(wordBefore("l'éte", 5)).toEqual({ start: 0, word: "l'éte" })
    expect(wordBefore('x -abc', 6)).toEqual({ start: 3, word: 'abc' })
    expect(wordBefore('end. ', 5)).toEqual({ start: 5, word: '' })
  })
  it('lists the text’s words, the most used first, not the one being typed', () => {
    const t = 'Kubernetes and kubectl; kubectl again. Kub'
    expect(textWords(t, 'Kub', t.length - 3)).toEqual(['kubectl', 'Kubernetes'])
  })
  it('matches the case of what was typed', () => {
    expect(matchCase('documentation', 'Doc')).toBe('Documentation')
    expect(matchCase('documentation', 'DOC')).toBe('DOCUMENTATION')
    expect(matchCase('documentation', 'doc')).toBe('documentation')
    expect(matchCase('Paris', 'pa')).toBe('Paris')
  })
})
